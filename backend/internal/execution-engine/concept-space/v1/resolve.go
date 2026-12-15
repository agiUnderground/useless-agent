package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"useless-agent/internal/llm"
)

var wordSplit = regexp.MustCompile(`[a-z0-9]+`)

// stopWords carry no object or goal meaning.
var stopWords = map[string]bool{
	"the": true, "a": true, "an": true, "please": true, "can": true, "you": true, "could": true, "would": true,
	"on": true, "of": true, "to": true, "in": true, "and": true, "it": true, "its": true, "that": true, "is": true,
	"for": true, "with": true, "at": true, "by": true, "this": true, "me": true, "i": true, "want": true, "need": true,
	"screen": true, "desktop": true, "now": true, "then": true, "up": true, "out": true,
}

// openVerbs ask for the concept's primary affordance rather than a specific action.
var openVerbs = map[string]bool{"open": true, "launch": true, "start": true, "show": true, "display": true, "run": true, "go": true}

// Tokenize splits a request into lower-case words without stop words.
func Tokenize(text string) []string {
	var out []string
	for _, w := range wordSplit.FindAllString(strings.ToLower(text), -1) {
		if !stopWords[w] {
			out = append(out, w)
		}
	}
	return out
}

// primaryAffordance returns the most probable action a concept affords
// (through its lineage).
func primaryAffordance(g *Graph, conceptID string) (string, string, bool) {
	best := (*Edge)(nil)
	for _, cid := range g.Lineage(conceptID) {
		for _, e := range g.Out(cid, RelAffords) {
			if best == nil || e.P > best.P {
				best = e
			}
		}
	}
	if best == nil {
		return "", "", false
	}
	c, _ := g.Get(best.To)
	if c != nil {
		return best.To, c.Name, true
	}
	return best.To, best.To, true
}

// ResolveLocal maps a request to a target concept and an action using only
// the concept space: aliases of taskable concepts name the object, action
// aliases (or open verbs) name the goal.
func ResolveLocal(g *Graph, text string) *Resolution {
	tokens := Tokenize(text)
	if len(tokens) == 0 {
		return nil
	}
	present := map[string]bool{}
	for _, t := range tokens {
		present[t] = true
	}

	// Object: the longest alias whose words all appear in the request.
	type match struct {
		c     *Concept
		alias string
		words int
	}
	var matches []match
	for _, c := range g.Concepts() {
		if !c.Taskable || len(c.Aliases) == 0 {
			continue
		}
		for _, alias := range c.Aliases {
			words := Tokenize(alias)
			if len(words) == 0 {
				continue
			}
			ok := true
			for _, w := range words {
				if !present[w] {
					ok = false
					break
				}
			}
			if ok {
				matches = append(matches, match{c: c, alias: alias, words: len(words)})
			}
		}
	}
	if len(matches) == 0 {
		return nil
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].words > matches[j].words })
	// Prefer the most specific concept among equal-length aliases.
	target := matches[0].c
	for _, m := range matches {
		if m.words == matches[0].words && g.IsA(m.c.ID, target.ID) && m.c.ID != target.ID {
			target = m.c
		}
	}

	// Goal: an explicit action alias, else the primary affordance.
	actionID, actionName := "", ""
	explicit := false
	for _, a := range g.Concepts() {
		if a.Kind != KindAction {
			continue
		}
		for _, alias := range a.Aliases {
			for _, w := range Tokenize(alias) {
				if present[w] {
					actionID, actionName, explicit = a.ID, a.Name, true
				}
			}
		}
	}
	conf := 0.9
	if !explicit {
		opens := false
		for v := range openVerbs {
			if present[v] {
				opens = true
			}
		}
		if id, name, ok := primaryAffordance(g, target.ID); ok && (opens || len(tokens) == len(Tokenize(matches[0].alias))) {
			actionID, actionName = id, name
			conf = 0.8
		}
	}
	if actionID == "" {
		if id, name, ok := primaryAffordance(g, target.ID); ok {
			actionID, actionName, conf = id, name, 0.6
		}
	}
	if actionID == "" {
		return nil
	}
	return &Resolution{ConceptID: target.ID, ConceptName: target.Name, ActionID: actionID, ActionName: actionName,
		Confidence: conf, Tokens: tokens, Reason: fmt.Sprintf("object %q via alias %q", target.Name, matches[0].alias)}
}

// ResolveWithLLM asks a model to pick the concept and action when the local
// tokenizer finds none. It is the engine's single, minimal LLM request.
func ResolveWithLLM(ctx context.Context, llmAccess interface {
	Client(provider, model string) (llm.Client, string, error)
}, provider, model, thinking string, g *Graph, text string) *Resolution {
	if llmAccess == nil {
		return nil
	}
	client, resolvedModel, err := llmAccess.Client(provider, model)
	if err != nil || client == nil {
		logf("llm resolver unavailable: %v", err)
		return nil
	}
	var options []string
	for _, c := range g.Concepts() {
		if c.Taskable {
			options = append(options, fmt.Sprintf("%q: %s (aliases: %s)", c.ID, c.Description, strings.Join(c.Aliases, ", ")))
		}
	}
	var actions []string
	for _, a := range g.Concepts() {
		if a.Kind == KindAction {
			actions = append(actions, a.ID)
		}
	}
	prompt := fmt.Sprintf("You map a desktop task to one target concept and one action.\nConcepts:\n%s\nActions: %s\nTask: %q\nReply with JSON only: {\"concept\":\"<concept id>\",\"action\":\"<action id>\"}. Use concept \"none\" when nothing fits.",
		strings.Join(options, "\n"), strings.Join(actions, ", "), text)
	req := &llm.ChatCompletionRequest{Model: resolvedModel, Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "You answer with JSON only."},
		{Role: llm.RoleUser, Content: prompt},
	}, JSONMode: true, MaxTokens: 200, ThinkingLevel: thinking}
	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil || resp == nil || len(resp.Choices) == 0 {
		logf("llm resolver failed: %v", err)
		return nil
	}
	var out struct {
		Concept string `json:"concept"`
		Action  string `json:"action"`
	}
	content := resp.Choices[0].Message.Content
	if i, j := strings.Index(content, "{"), strings.LastIndex(content, "}"); i >= 0 && j > i {
		content = content[i : j+1]
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return nil
	}
	c, ok := g.Get(out.Concept)
	if !ok || out.Concept == "none" {
		return nil
	}
	actionID := out.Action
	if a, ok := g.Get(actionID); !ok || a.Kind != KindAction {
		if id, _, ok := primaryAffordance(g, c.ID); ok {
			actionID = id
		} else {
			return nil
		}
	}
	a, _ := g.Get(actionID)
	return &Resolution{ConceptID: c.ID, ConceptName: c.Name, ActionID: actionID, ActionName: a.Name, Confidence: 0.6, Tokens: Tokenize(text), Reason: "chosen by llm"}
}
