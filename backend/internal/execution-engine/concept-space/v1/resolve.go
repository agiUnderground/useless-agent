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

// wordSplit keeps key combinations such as "ctrl+c" in one token.
var wordSplit = regexp.MustCompile(`[a-z0-9]+(?:\+[a-z0-9]+)*`)

var quoted = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)

// stopWords carry no object or goal meaning.
var stopWords = map[string]bool{
	"the": true, "a": true, "an": true, "please": true, "can": true, "you": true, "could": true, "would": true,
	"on": true, "of": true, "to": true, "in": true, "and": true, "it": true, "its": true, "that": true, "is": true,
	"for": true, "with": true, "at": true, "by": true, "this": true, "me": true, "i": true, "want": true, "need": true,
	"now": true, "then": true, "up": false, "out": true,
}

// keyNames maps request words to the key names the host understands.
var keyNames = map[string]string{
	"escape": "esc", "esc": "esc", "enter": "enter", "return": "enter", "tab": "tab", "space": "space",
	"backspace": "backspace", "delete": "delete", "del": "delete", "insert": "insert",
	"up": "up", "down": "down", "left": "left", "right": "right", "home": "home", "end": "end",
	"pageup": "pageup", "pagedown": "pagedown", "printscreen": "printscreen",
	"ctrl": "ctrl", "control": "ctrl", "alt": "alt", "shift": "shift", "super": "cmd", "win": "cmd", "cmd": "cmd", "meta": "cmd",
}

var modifierKeys = map[string]bool{"ctrl": true, "alt": true, "shift": true, "cmd": true}

func init() {
	for i := 1; i <= 12; i++ {
		keyNames[fmt.Sprintf("f%d", i)] = fmt.Sprintf("f%d", i)
	}
}

// normalizeKey turns a token into a key and its modifiers ("ctrl+c" → c with
// ctrl). Single letters and digits are keys themselves.
func normalizeKey(tok string) (key string, mods []string, ok bool) {
	parts := strings.Split(tok, "+")
	for i, p := range parts {
		k, found := keyNames[p]
		if !found && len(p) == 1 && (p[0] >= 'a' && p[0] <= 'z' || p[0] >= '0' && p[0] <= '9') {
			k, found = p, true
		}
		if !found {
			return "", nil, false
		}
		if i == len(parts)-1 {
			key = k
		} else {
			if !modifierKeys[k] {
				return "", nil, false
			}
			mods = append(mods, k)
		}
	}
	return key, mods, key != ""
}

// Tokenize splits a request into lower-case words without stop words.
func Tokenize(text string) []string {
	var words []string
	for _, w := range wordSplit.FindAllString(strings.ToLower(text), -1) {
		words = append(words, w)
	}
	// Two-word keys ("page up") become one token.
	var out []string
	for i := 0; i < len(words); i++ {
		if i+1 < len(words) && words[i] == "page" && (words[i+1] == "up" || words[i+1] == "down") {
			out = append(out, "page"+words[i+1])
			i++
			continue
		}
		if !stopWords[words[i]] {
			out = append(out, words[i])
		}
	}
	return out
}

// QuotedText returns the first quoted phrase of a request (the text to type).
func QuotedText(text string) string {
	if m := quoted.FindStringSubmatch(text); m != nil {
		if m[1] != "" {
			return m[1]
		}
		return m[2]
	}
	return ""
}

// containsPhrase reports whether the token sequence of phrase appears in
// tokens and where.
func containsPhrase(tokens, phrase []string) (int, bool) {
	if len(phrase) == 0 || len(phrase) > len(tokens) {
		return -1, false
	}
	for i := 0; i+len(phrase) <= len(tokens); i++ {
		match := true
		for j, w := range phrase {
			if tokens[i+j] != w {
				match = false
				break
			}
		}
		if match {
			return i, true
		}
	}
	return -1, false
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
	if c, ok := g.Get(best.To); ok {
		return best.To, c.Name, true
	}
	return best.To, best.To, true
}

// ResolveLocal maps a request to a target concept (the object) and an action
// (the goal) using only the concept space: aliases name the object, action
// aliases and key names name the goal. Without an object the whole display is
// the target ("press escape").
func ResolveLocal(g *Graph, text string) *Resolution {
	tokens := Tokenize(text)
	if len(tokens) == 0 {
		return nil
	}

	// Object: the longest alias whose words appear as a phrase in the request.
	type match struct {
		c      *Concept
		phrase []string
		at     int
	}
	var matches []match
	for _, c := range g.Concepts() {
		if !c.Taskable {
			continue
		}
		for _, alias := range c.Aliases {
			phrase := Tokenize(alias)
			if len(phrase) == 0 {
				continue
			}
			if at, ok := containsPhrase(tokens, phrase); ok {
				matches = append(matches, match{c: c, phrase: phrase, at: at})
			}
		}
	}
	target := (*Concept)(nil)
	var objectPhrase []string
	objectAt := -1
	if len(matches) > 0 {
		sort.SliceStable(matches, func(i, j int) bool { return len(matches[i].phrase) > len(matches[j].phrase) })
		target = matches[0].c
		objectPhrase, objectAt = matches[0].phrase, matches[0].at
		for _, m := range matches {
			if len(m.phrase) == len(objectPhrase) && m.c.ID != target.ID && g.IsA(m.c.ID, target.ID) {
				target = m.c
				objectPhrase, objectAt = m.phrase, m.at
			}
		}
	}

	// Goal: the longest action alias phrase in the request.
	actionID, actionName := "", ""
	var actionPhrase []string
	actionAt := -1
	for _, a := range g.Concepts() {
		if a.Kind != KindAction {
			continue
		}
		for _, alias := range a.Aliases {
			phrase := Tokenize(alias)
			if len(phrase) == 0 {
				continue
			}
			at, ok := containsPhrase(tokens, phrase)
			if !ok {
				continue
			}
			// "click" inside "double click" is the same words: keep the longest alias.
			if len(phrase) > len(actionPhrase) {
				actionID, actionName, actionPhrase, actionAt = a.ID, a.Name, phrase, at
			}
		}
	}
	inAction := func(i int) bool { return actionAt >= 0 && i >= actionAt && i < actionAt+len(actionPhrase) }

	// Keys are named by the request only for key goals, for a bare key
	// ("press escape") or when "press" has no object to press.
	var key string
	var mods []string
	keyAt := -1
	keyWanted := actionID == "act.key" || actionID == ""
	if !keyWanted && target == nil && actionPhrase != nil && (actionPhrase[0] == "press" || actionPhrase[0] == "hit" || actionPhrase[0] == "push") {
		keyWanted = true
	}
	if keyWanted {
		for i, tok := range tokens {
			if target != nil && i >= objectAt && i < objectAt+len(objectPhrase) {
				continue
			}
			if actionID == "act.key" && inAction(i) {
				continue
			}
			if k, m, ok := normalizeKey(tok); ok {
				key, mods, keyAt = k, m, i
				break
			}
		}
	}
	if key != "" && actionID == "" {
		if c, ok := g.Get("act.key"); ok {
			actionID, actionName = c.ID, c.Name
		}
	} else if key != "" && actionID == "act.click" && target == nil {
		if c, ok := g.Get("act.key"); ok {
			actionID, actionName = c.ID, c.Name
		}
	}

	params := map[string]any{}
	if key != "" {
		params["key"] = key
		if len(mods) > 0 {
			params["mods"] = mods
		}
	}
	// Text to type: the quoted phrase, or the words that are neither object
	// nor action nor key.
	var leftovers []string
	for i, tok := range tokens {
		if target != nil && i >= objectAt && i < objectAt+len(objectPhrase) {
			continue
		}
		if inAction(i) || i == keyAt {
			continue
		}
		leftovers = append(leftovers, tok)
	}
	if actionID == "act.type" {
		if q := QuotedText(text); q != "" {
			params["text"] = q
		} else if len(leftovers) > 0 {
			params["text"] = strings.Join(leftovers, " ")
		}
	}

	// No object: the whole display is what the action is about. Typing into
	// nothing in particular without a quoted text is not a task.
	if target == nil {
		if actionID == "" && key == "" {
			return nil
		}
		if actionID == "act.type" {
			if _, quoted := params["text"]; !quoted || QuotedText(text) == "" {
				return nil
			}
		}
		if c, ok := g.Get("display"); ok {
			target = c
		} else {
			return nil
		}
	}

	conf := 0.9
	if actionID == "" {
		if id, name, ok := primaryAffordance(g, target.ID); ok {
			actionID, actionName, conf = id, name, 0.7
		} else {
			return nil
		}
	}
	if actionID == "act.type" {
		if _, ok := params["text"]; !ok {
			// Nothing to type: "enter" alone means pressing the Enter key.
			if k, ok := keyNames[actionPhrase[0]]; ok && actionPhrase[0] == "enter" {
				actionID, actionName = "act.key", "key"
				params["key"] = k
			}
		}
	}
	reason := "whole display"
	if target != nil && objectPhrase != nil {
		reason = fmt.Sprintf("object %q via alias %q", target.Name, strings.Join(objectPhrase, " "))
	}
	return &Resolution{ConceptID: target.ID, ConceptName: target.Name, ActionID: actionID, ActionName: actionName,
		Confidence: conf, Tokens: tokens, Reason: reason, Params: params}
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
	prompt := fmt.Sprintf("You map a desktop task to one target concept and one action (goal).\nConcepts:\n%s\nActions: %s\nTask: %q\nReply with JSON only: {\"concept\":\"<concept id>\",\"action\":\"<action id>\",\"key\":\"<optional key>\",\"text\":\"<optional text to type>\"}. Use concept \"none\" when nothing fits.",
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
		Key     string `json:"key"`
		Text    string `json:"text"`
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
	params := map[string]any{}
	if out.Key != "" {
		params["key"] = out.Key
	}
	if out.Text != "" {
		params["text"] = out.Text
	}
	return &Resolution{ConceptID: c.ID, ConceptName: c.Name, ActionID: actionID, ActionName: a.Name, Confidence: 0.6, Tokens: Tokenize(text), Reason: "chosen by llm", Params: params}
}
