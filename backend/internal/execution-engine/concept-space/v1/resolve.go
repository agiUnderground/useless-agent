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

// vocabulary lists every word the concept space knows (concept names and
// aliases), cached per graph size so ResolveLocal stays <1ms even with 10k+
// concepts.
var vocabCache struct {
	count int
	vocab map[string]bool
}

func vocabulary(g *Graph) map[string]bool {
	n := g.ConceptCount()
	if vocabCache.vocab != nil && vocabCache.count == n {
		return vocabCache.vocab
	}
	vocab := make(map[string]bool, n)
	for _, c := range g.Concepts() {
		if c.Passive || c.Hidden {
			continue
		}
		for _, w := range Tokenize(c.Name) {
			vocab[w] = true
		}
		for _, a := range c.Aliases {
			for _, w := range Tokenize(a) {
				vocab[w] = true
			}
		}
	}
	vocabCache.count = n
	vocabCache.vocab = vocab
	return vocab
}

// irregularLemmas are English words whose lemma is not reached by rules.
var irregularLemmas = map[string]string{
	"mice": "mouse", "men": "man", "women": "woman", "children": "child", "feet": "foot",
	"were": "be", "is": "be", "are": "be", "was": "be", "has": "have", "have": "have", "had": "have",
	"does": "do", "did": "do", "done": "do", "made": "make", "went": "go", "got": "get", "put": "put",
}

// lemmatizeAll lemmatizes every word of a phrase, so an alias written in
// the plural ("applications button") matches the request's lemmatized words.
func lemmatizeAll(words []string, vocab map[string]bool) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = lemmatize(w, vocab)
	}
	return out
}

// lemmatize reduces a word to its dictionary form, guided by the vocabulary
// of the concept space: the first candidate form that is a known word wins
// ("files" → "file", "opening" → "open", "clicked" → "click", "typing" →
// "type", "directories" → "directory"). Unknown words are kept as they are,
// so names the engine does not know are never mangled into something else.
func lemmatize(w string, vocab map[string]bool) string {
	if vocab[w] {
		// A plural that is a word of some name ("Windows" in "Windows file
		// system") still folds onto its singular when that is a word too.
		if strings.HasSuffix(w, "s") && len(w) > 3 && vocab[w[:len(w)-1]] {
			return w[:len(w)-1]
		}
		// An inflected verb ("scrolling" in "smooth scrolling") still folds
		// onto its base action word ("scroll") so action recognition works.
		if strings.HasSuffix(w, "ing") && len(w) > 4 {
			stem := w[:len(w)-3]
			if actionWords_[stem] {
				return stem
			}
			if actionWords_[stem+"e"] {
				return stem + "e"
			}
			if n := len(stem); n >= 2 && stem[n-1] == stem[n-2] && actionWords_[stem[:n-1]] {
				return stem[:n-1]
			}
		}
		return w
	}
	if base, ok := irregularLemmas[w]; ok && vocab[base] {
		return base
	}
	if len(w) <= 3 {
		return w
	}
	var candidates []string
	add := func(c string) {
		if len(c) >= 2 && c != w {
			candidates = append(candidates, c)
		}
	}
	switch {
	case strings.HasSuffix(w, "ies"):
		add(w[:len(w)-3] + "y")
	case strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"), strings.HasSuffix(w, "xes"), strings.HasSuffix(w, "ses"), strings.HasSuffix(w, "zes"):
		add(w[:len(w)-2])
	case strings.HasSuffix(w, "ing"):
		stem := w[:len(w)-3]
		add(stem)
		add(stem + "e") // typing → type, closing → close
		if n := len(stem); n >= 2 && stem[n-1] == stem[n-2] && !strings.ContainsRune("aeiou", rune(stem[n-1])) {
			add(stem[:n-1]) // running → run, dragging → drag
		}
	case strings.HasSuffix(w, "ed"):
		stem := w[:len(w)-2]
		add(stem)
		add(stem + "e") // typed → type
		if n := len(stem); n >= 2 && stem[n-1] == stem[n-2] && !strings.ContainsRune("aeiou", rune(stem[n-1])) {
			add(stem[:n-1]) // stopped → stop
		}
	case strings.HasSuffix(w, "es"):
		add(w[:len(w)-2])
	case strings.HasSuffix(w, "s"):
		add(w[:len(w)-1])
	}
	// A verb with a third-person ending ("opens") is a plural-looking word.
	if strings.HasSuffix(w, "s") {
		if c := lemmatize(w[:len(w)-1], vocab); vocab[c] {
			candidates = append(candidates, c)
		}
	}
	for _, c := range candidates {
		if vocab[c] {
			return c
		}
	}
	return w
}

// clauseSplit separates a request into the tasks it names, in order:
// "open a menu and click settings" is two tasks, the second after the first.
var clauseSplit = regexp.MustCompile(`(?i)\s+(?:and\s+then|and|then|afterwards|after\s+that)\s+|\s*[;,]\s*`)

// debugResolve traces the request resolver.
var debugResolve = false

// Clauses splits a request into its tasks while preserving original case
// (important for filenames, paths, and text to type); conjunctions inside a
// name ("drag and drop") are not separations, so a clause must carry a goal
// of its own to count.
func Clauses(text string) []string {
	protected := []string{"drag and drop", "copy and paste", "cut and paste", "back and forth", "give and take", "find and replace"}
	// Replace protected phrases case-insensitively while preserving original text.
	work := text
	origSaved := make([]string, len(protected))
	for i, p := range protected {
		re := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(p))
		work = re.ReplaceAllStringFunc(work, func(m string) string {
			origSaved[i] = m
			return fmt.Sprintf("\x00%d\x00", i)
		})
	}
	parts := clauseSplit.Split(work, -1)
	for i := range parts {
		for j, p := range protected {
			repl := origSaved[j]
			if repl == "" {
				repl = p
			}
			parts[i] = strings.ReplaceAll(parts[i], fmt.Sprintf("\x00%d\x00", j), repl)
		}
		// A clause may still start with its conjunction ("then close it").
		parts[i] = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(parts[i]), " ,;"))
		lower := strings.ToLower(parts[i])
		for _, lead := range []string{"then ", "and ", "afterwards ", "after that ", "also ", "next "} {
			if strings.HasPrefix(lower, lead) {
				parts[i] = strings.TrimSpace(parts[i][len(lead):])
				lower = strings.ToLower(parts[i])
			}
		}
	}
	var out []string
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.TrimSpace(p))
		}
	}
	// A trailing clause without any action word is not a task of its own
	// ("open terminal and type ls" is; "open terminal and firefox" is one
	// task naming two things — the last clause then belongs to the first).
	if len(out) > 1 {
		last := Tokenize(out[len(out)-1])
		hasGoal := false
		for _, w := range last {
			if actionWords_[w] {
				hasGoal = true
				break
			}
		}
		if !hasGoal {
			merged := strings.Join(out[:len(out)-1], " and ") + " and " + out[len(out)-1]
			out = []string{merged}
		}
	}
	return out
}

// actionWords_ are the words that name a goal in any request.
var actionWords_ = map[string]bool{}

func init() {
	for _, c := range SeedGraph().Concepts() {
		if c.Kind != KindAction {
			continue
		}
		for _, w := range Tokenize(c.Name) {
			actionWords_[w] = true
		}
		for _, a := range c.Aliases {
			for _, w := range Tokenize(a) {
				actionWords_[w] = true
			}
		}
	}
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

// locationOf names the screen region an object is said to be in: a
// corner, a side, or the middle — only when the request is not a move to
// it (that is a destination, parsed elsewhere).
func locationOf(tokens []string) string {
	corners := map[string][]string{
		"top-left":     {"top left", "top-left", "upper left", "upper-left", "left top"},
		"top-right":    {"top right", "top-right", "upper right", "upper-right"},
		"bottom-left":  {"bottom left", "bottom-left", "lower left", "lower-left"},
		"bottom-right": {"bottom right", "bottom-right", "lower right", "lower-right"},
	}
	joined := strings.Join(tokens, " ")
	for corner, forms := range corners {
		for _, f := range forms {
			if strings.Contains(joined, f) {
				return corner
			}
		}
	}
	// A side word, but not as a destination ("to the left", "left by 200").
	for i, w := range tokens {
		if w == "left" || w == "right" || w == "top" || w == "bottom" || w == "middle" || w == "center" {
			if i > 0 && (tokens[i-1] == "to" || tokens[i-1] == "by" || tokens[i-1] == "towards" || tokens[i-1] == "move" || tokens[i-1] == "drag" || tokens[i-1] == "shift") {
				continue
			}
			if i+1 < len(tokens) && (tokens[i+1] == "by" || tokens[i+1] == "to") {
				continue
			}
			return w
		}
	}
	return ""
}

// destination parses where something is moved to: a corner of the screen
// ("top left", "bottom-right", "center"), a point ("to 500 300"), or a
// shift along a direction ("right by 200", "up 50 pixels", "down").
func destination(tokens []string) map[string]any {
	out := map[string]any{}
	for i := 0; i < len(tokens); i++ {
		w := tokens[i]
		switch w {
		case "top", "bottom":
			if i+1 < len(tokens) && (tokens[i+1] == "left" || tokens[i+1] == "right") {
				out["corner"] = w + "-" + tokens[i+1]
				return out
			}
			if i+1 < len(tokens) && (tokens[i+1] == "center" || tokens[i+1] == "side" || tokens[i+1] == "edge" || tokens[i+1] == "half" || tokens[i+1] == "screen") {
				out["corner"] = w + "-center"
				return out
			}
		case "left", "right":
			if i+1 < len(tokens) && (tokens[i+1] == "top" || tokens[i+1] == "bottom") {
				out["corner"] = tokens[i+1] + "-" + w
				return out
			}
			if i+1 < len(tokens) && (tokens[i+1] == "end" || tokens[i+1] == "side" || tokens[i+1] == "edge" || tokens[i+1] == "half" || tokens[i+1] == "screen" || tokens[i+1] == "part") {
				out["corner"] = w + "-center"
				return out
			}
		case "center", "middle":
			out["corner"] = "center"
			return out
		case "top-left", "top-right", "bottom-left", "bottom-right", "top-center", "bottom-center", "left-center", "right-center":
			out["corner"] = w
			return out
		}
		if n, ok := pixelCount(w); ok && i+1 < len(tokens) {
			if n2, ok2 := pixelCount(tokens[i+1]); ok2 {
				out["toX"], out["toY"] = n, n2
				return out
			}
		}
	}
	// A shift: a direction word (with an optional amount) or an amount
	// followed by a direction.
	dirs := map[string][2]int{"left": {-1, 0}, "right": {1, 0}, "up": {0, -1}, "down": {0, 1}}
	amount := 0
	for _, w := range tokens {
		if n, ok := pixelCount(w); ok {
			amount = n
		}
	}
	for _, w := range tokens {
		if d, ok := dirs[w]; ok {
			n := amount
			if n == 0 {
				n = 150
			}
			if d[0] != 0 {
				out["dx"] = d[0] * n
			}
			if d[1] != 0 {
				out["dy"] = d[1] * n
			}
			return out
		}
	}
	return out
}

// pixelCount reads a number of pixels ("200").
func pixelCount(w string) (int, bool) {
	if len(w) == 0 || len(w) > 5 {
		return 0, false
	}
	n := 0
	for _, c := range w {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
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
	// Strip quoted literals and explicit name values ("named photos",
	// "called terminal") before matching objects/actions so user-supplied
	// names never hijack the target concept or action.
	matchText := quoted.ReplaceAllString(text, " ")
	if loc := reNamedPhrase.FindStringIndex(matchText); loc != nil {
		// Keep any trailing path clause ("in /tmp") while hiding the literal name.
		tail := ""
		if pm := reExplicitPath.FindString(matchText[loc[0]:]); pm != "" {
			tail = " " + pm
		}
		matchText = matchText[:loc[0]] + tail
	}
	tokens := Tokenize(matchText)
	if len(tokens) == 0 {
		tokens = Tokenize(text)
	}
	if len(tokens) == 0 {
		return nil
	}

	vocab := vocabulary(g)
	for i, w := range tokens {
		tokens[i] = lemmatize(w, vocab)
	}

	// Goal first: the longest action alias phrase in the request. Knowing the
	// action span prevents single-word action verbs ("open", "find", "scroll")
	// from accidentally matching unrelated objects whose aliases collapse to
	// that verb.
	actionID, actionName := "", ""
	var actionPhrase []string
	actionAt := -1
	for _, a := range g.Concepts() {
		if a.Kind != KindAction {
			continue
		}
		for _, alias := range a.Aliases {
			phrase := lemmatizeAll(Tokenize(alias), vocab)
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

	// Directional scroll aliases ("scroll down", "scroll up") map to the
	// primitive act.scroll with a direction parameter so they execute directly.
	switch actionID {
	case "act.scroll-up", "act.scroll-down", "act.scroll-left", "act.scroll-right":
		dir := strings.TrimPrefix(actionID, "act.scroll-")
		if c, ok := g.Get("act.scroll"); ok {
			actionID, actionName = c.ID, c.Name
		}
		_ = dir
	}

	// Object: the longest alias whose words appear as a phrase in the
	// request. Any named concept may match; one that cannot be acted on by
	// itself is resolved to what provides it.
	type match struct {
		c      *Concept
		phrase []string
		at     int
	}
	var matches []match
	for _, c := range g.Concepts() {
		if !c.IsObject() {
			continue
		}
		for _, alias := range c.Aliases {
			phrase := lemmatizeAll(Tokenize(alias), vocab)
			if len(phrase) == 0 {
				continue
			}
			if at, ok := containsPhrase(tokens, phrase); ok {
				// A single-word object match that sits inside the action phrase
				// (e.g. "find" in "find config.json", "open" in "open blah") is
				// the verb, not the object.
				if len(phrase) == 1 && inAction(at) {
					continue
				}
				matches = append(matches, match{c: c, phrase: phrase, at: at})
			}
		}
	}
	target := (*Concept)(nil)
	var objectPhrase []string
	objectAt := -1
	if len(matches) > 0 {
		isBackdrop := func(id string) bool { return id == "display" || id == "desktop" || id == "screen" }
		sort.SliceStable(matches, func(i, j int) bool {
			if len(matches[i].phrase) != len(matches[j].phrase) {
				return len(matches[i].phrase) > len(matches[j].phrase)
			}
			// Of equally long names, the one that can be acted on wins
			// ("the window ... of the screen"); concrete UI objects always
			// outrank generic backdrop words ("screen", "display", "desktop");
			// then the later one is the thing itself, the earlier one its modifier.
			if matches[i].c.Taskable != matches[j].c.Taskable {
				return matches[i].c.Taskable
			}
			if isBackdrop(matches[i].c.ID) != isBackdrop(matches[j].c.ID) {
				return !isBackdrop(matches[i].c.ID)
			}
			return matches[i].at > matches[j].at
		})
		target = matches[0].c
		objectPhrase, objectAt = matches[0].phrase, matches[0].at
		for _, m := range matches {
			if len(m.phrase) == len(objectPhrase) && m.c.ID != target.ID && g.IsA(m.c.ID, target.ID) {
				target = m.c
				objectPhrase, objectAt = m.phrase, m.at
			}
		}
		// "select an icon of the folder": when an icon is explicitly named alongside
		// what it represents (folder/file/program), a click/select acts on the icon.
		if actionID == "act.select" || actionID == "act.click" || actionID == "act.right-click" || actionID == "act.double-click" {
			for _, m := range matches {
				if m.c.ID == CIcon && target.ID != CIcon && m.at < objectAt {
					target = m.c
					objectPhrase, objectAt = m.phrase, m.at
					break
				}
			}
		}
	}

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
	if actionID == "act.scroll" {
		for _, w := range tokens {
			if w == "up" || w == "down" || w == "left" || w == "right" {
				params["direction"] = w
				break
			}
		}
	}
	if key != "" {
		params["key"] = key
		if len(mods) > 0 {
			params["mods"] = mods
		}
	}
	// "make the background black" is setting, not creating: when the thing
	// cannot be made but can be set, the goal is set.
	if actionID == "act.create" && target != nil && !affords(g, target.ID, "act.create") && affords(g, target.ID, "act.set") {
		if c, ok := g.Get("act.set"); ok {
			actionID, actionName = c.ID, c.Name
		}
	}
	// A property request ("change the background to orange"): the value is
	// a property concept named in the request (a color, a state); the
	// property is its kind in the graph (color, state).
	if actionID == "act.set" {
		var valueID, property string
		for _, c := range g.Concepts() {
			if c.IsObject() || c.Kind == KindAction {
				continue
			}
			for _, alias := range c.Aliases {
				if phrase := lemmatizeAll(Tokenize(alias), vocab); len(phrase) > 0 {
					if _, ok := containsPhrase(tokens, phrase); ok && len(phrase) > len(Tokenize(valueID)) {
						valueID = c.ID
					}
				}
			}
		}
		if valueID != "" {
			property = strings.TrimPrefix(valueID, "color.")
			if i := strings.Index(valueID, "."); i >= 0 {
				property = valueID[:i]
			} else {
				property = "state"
			}
			params["property"] = property
			params["value"] = valueID
		}
	}

	// Where the thing to act on is ("the window at the top left corner",
	// "the menu on the left", "close all windows at the left side"): skip for
	// drag/move where "left side" names the destination, not which instance.
	if actionID != "act.drag" && actionID != "act.move" {
		if where := locationOf(tokens); where != "" {
			params["where"] = where
		}
	}

	// A destination for moving ("to the top-left corner", "to 500 300",
	// "right by 200", "up"): the window's corner goes there.
	if actionID == "act.drag" || actionID == "act.move" {
		for k, v := range destination(tokens) {
			params[k] = v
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
	if actionID == "act.create" {
		// The name of the thing to make: preserve original case and filename
		// characters (hyphens, underscores, dots) from the raw request.
		if name := extractCreateName(text); name != "" {
			params["name"] = name
		}
		if path := extractPath(text); path != "" {
			params["path"] = path
		}
		// "create a new folder" should not treat "new" as an unknown leftover.
		if target == nil && containsAnyToken(tokens, "folder", "dir", "directory", "mkdir") {
			if c, ok := g.Get("folder"); ok {
				target = c
			}
		}
	}
	// Count for actions that can apply to N instances ("close 3 windows",
	// "close two tabs", "minimize 2 windows").
	if actionID == "act.close" || actionID == "act.minimize" {
		if n := extractCount(tokens); n > 0 {
			params["count"] = n
		}
	}
	// Search / find requests ("find config.json in file system", "locate *.go in /tmp").
	if actionID == "act.find" || actionID == "act.search" {
		if q := extractSearchQuery(text); q != "" {
			params["query"] = q
		}
		if path := extractPath(text); path != "" {
			params["path"] = path
		}
	}
	// Launching/opening a program that is not in the concept graph yet
	// ("launch spotify", "open nonexistentapp", "start app foobar"): keep the
	// raw program name so the thinking loop can check if it is installed.
	if (actionID == "act.open" || actionID == "act.run") && (target == nil || target.ID == "program") {
		if prog := extractUnknownProgram(text, actionPhrase); prog != "" {
			params["name"] = prog
			params["unknownProgram"] = true
		}
	}

	// No object: the whole display is what the action is about. Typing into
	// nothing in particular without a quoted text is not a task.
	if target == nil && actionID == "act.set" {
		if c, ok := g.Get("desktop"); ok { // "make it orange": the desktop is what is on screen
			target = c
		}
	}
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
	actOn := target.ID
	// Something that cannot be acted on by itself is reached through what
	// provides it: its kind, or the program that shows it ("open my files"
	// → the file manager shows files).
	// Something that cannot be acted on by itself is reached through what
	// provides it ("open my files" → the file manager shows files) or, when
	// nothing provides it, through the nearest kind that can be acted on.
	// A named, actionable concept is kept as named even when no way for the
	// goal is known yet ("set the wallpaper to blue" stays the wallpaper).
	// A filesystem search ("find config.json in file system") or selecting an
	// icon/folder on screen stays on that target rather than opening a provider.
	isFindQuery := (actionID == "act.find" || actionID == "act.search") && params["query"] != nil
	if !isFindQuery && actionID != "act.select" && (!target.Taskable || (actionID != "" && actionID != "act.set" && !affords(g, target.ID, actionID) && providerOf(g, target, actionID) != nil)) {
		if provider := providerOf(g, target, actionID); provider != nil {
			reason = fmt.Sprintf("%s is provided by %s", target.Name, provider.Name)
			target = provider
		} else if !target.Taskable {
			for _, cid := range g.Ancestors(target.ID) {
				if c, ok := g.Get(cid); ok && c.Taskable {
					reason = fmt.Sprintf("%s is a kind of %s", target.Name, c.Name)
					target = c
					break
				}
			}
			// The kind itself may be shown by a program (a folder by the file
			// manager): the request is about that program.
			if provider := providerOf(g, target, actionID); provider != nil {
				reason += fmt.Sprintf(", which is shown by %s", provider.Name)
				target = provider
			}
		}
	}
	// The named concept may be what the action should produce rather than
	// what it is done to ("right click context menu"): the concept it is
	// expected from becomes what is acted on.
	if actionID != "" && (!IsPrimitive(actionID) || len(g.In(target.ID, RelExpect)) > 0) {
		var sources []string
		for _, m := range matches {
			if m.c.ID == target.ID {
				continue
			}
			if expectsAfter(g, m.c.ID, target.ID, actionID) {
				sources = append(sources, m.c.ID)
			}
		}
		// With no other distinct object named, the named concept is the
		// result the action should produce somewhere it is expected from.
		// Another object named elsewhere in the request makes the named
		// concept the object, not the result ("open the menu and click the
		// icon"); words inside its own name ("app" in "app menu") do not.
		distinct := 0
		for _, m := range matches {
			if m.c.ID == target.ID || g.IsA(m.c.ID, target.ID) || g.IsA(target.ID, m.c.ID) {
				continue
			}
			if m.at >= objectAt && m.at < objectAt+len(objectPhrase) {
				continue
			}
			// Only something a request can be about counts as another
			// object; notions met on the way ("context", "rights") do not.
			if !m.c.Taskable {
				continue
			}
			distinct++
		}
		if len(sources) == 0 && distinct == 0 {
			// Anything that expects a menu after an open produces "a menu":
			// the applications button expects the applications menu.
			for _, e := range g.Edges() {
				if e.Relation != RelExpect || e.From == target.ID || (e.To != target.ID && !g.IsA(e.To, target.ID)) {
					continue
				}
				for _, a := range e.MetaStrings("after") {
					if a == actionID && !containsString(sources, e.From) {
						sources = append(sources, e.From)
					}
				}
			}
		}
		if debugResolve {
			var ids []string
			for _, m := range matches {
				ids = append(ids, fmt.Sprintf("%s@%d[%s]", m.c.ID, m.at, m.c.Kind))
			}
			logf("inversion: target=%s action=%s distinct=%d sources=%v matches=%v objectAt=%d objectPhrase=%v", target.ID, actionID, distinct, sources, ids, objectAt, objectPhrase)
		}
		if len(sources) > 0 {
			actOn = sources[0]
			if c, ok := g.Get("desktop"); ok && containsString(sources, c.ID) {
				actOn = c.ID // nothing else was named: the desktop itself is where it is done
			}
			if c, ok := g.Get(actOn); ok {
				reason += fmt.Sprintf("; %s is what the %s should produce", target.Name, actionName)
				_ = c
			}
		}
	}
	if objectPhrase != nil && !strings.Contains(reason, "provided by") && !strings.Contains(reason, "kind of") {
		reason = fmt.Sprintf("object %q via alias %q", target.Name, strings.Join(objectPhrase, " "))
	}
	return &Resolution{ConceptID: target.ID, ConceptName: target.Name, ActionID: actionID, ActionName: actionName,
		Confidence: conf, Tokens: tokens, Reason: reason, Params: params, ActOn: actOn}
}

// providerOf returns the concept that shows the given one and affords the goal.
func providerOf(g *Graph, c *Concept, actionID string) *Concept {
	var best *Concept
	bestP := 0.0
	for _, e := range g.In(c.ID, RelShows) {
		p, ok := g.Get(e.From)
		if !ok || !p.Taskable {
			continue
		}
		clickFamily := actionID == "act.click" || actionID == "act.double-click" || actionID == "act.right-click"
		if actionID != "" && !g.IsA(p.ID, c.ID) && !affords(g, p.ID, actionID) && !hasMeans(g, actionID, p.ID) && !(clickFamily && (affords(g, p.ID, "act.click") || affords(g, p.ID, "act.open"))) {
			continue
		}
		if best == nil || e.P > bestP {
			best, bestP = p, e.P
		}
	}
	return best
}

func affords(g *Graph, conceptID, actionID string) bool {
	for _, cid := range g.Lineage(conceptID) {
		for _, e := range g.Out(cid, RelAffords) {
			if e.To == actionID {
				return true
			}
		}
	}
	return false
}

func hasMeans(g *Graph, goal, target string) bool {
	for _, e := range g.Out(goal, RelMeans) {
		if scope := e.MetaString("scope"); scope != "" && !g.IsA(target, scope) && !g.HasPartTo(target, scope) {
			continue
		}
		return true
	}
	return false
}

func expectsAfter(g *Graph, from, to, actionID string) bool {
	for _, e := range g.Out(from, RelExpect) {
		// What is expected may be a kind of the named thing: the button
		// expects the applications menu, which is a menu.
		if e.To != to && !g.IsA(e.To, to) {
			continue
		}
		for _, a := range e.MetaStrings("after") {
			if a == actionID {
				return true
			}
		}
	}
	return false
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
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

var (
	reNamedPhrase  = regexp.MustCompile(`(?i)\b(?:with\s+(?:the\s+)?name|named|called|name)\s+(.+)`)
	reTrailingPath = regexp.MustCompile(`(?i)\s+\b(?:in|inside|under|at|on)\s+(?:the\s+)?(?:file\s*system|filesystem|root|home|desktop|downloads|documents|pictures|music|videos|[~/\.][^\s]*).*$`)
	reDirectCreate = regexp.MustCompile(`(?i)\b(?:folder|directory|dir|mkdir|file|mkfile|touch)\s+(?:(?:called|named)\s+)?([A-Za-z0-9_.\-\/]+)`)
	reExplicitPath = regexp.MustCompile(`(?i)\b(?:in|inside|under|at|on)\s+(?:the\s+)?((?:~\/|\/|\.\.?\/)[^\s,;]+|file\s*system|filesystem|root|home(?:\s+folder|\s+dir(?:ectory)?)?|desktop|downloads|documents|pictures|music|videos)\b`)
	reFindPrefix   = regexp.MustCompile(`(?i)^.*?\b(?:find|search\s+for|search|locate|look\s+for|where\s+is)\s+`)
)

var numberWords = map[string]int{
	"one": 1, "two": 2, "couple": 2, "both": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

func containsAnyToken(tokens []string, words ...string) bool {
	for _, t := range tokens {
		for _, w := range words {
			if t == w {
				return true
			}
		}
	}
	return false
}

// extractCount parses a cardinal count from tokens ("close 3 windows" → 3,
// "close two windows" → 2). Returns 0 when no count is present.
func extractCount(tokens []string) int {
	for i, w := range tokens {
		if n, ok := numberWords[w]; ok {
			return n
		}
		if n, ok := pixelCount(w); ok && n > 0 && n <= 50 {
			// Skip numbers that look like coordinates ("to 500 300") or pixel shifts ("by 200").
			if i > 0 && (tokens[i-1] == "by" || tokens[i-1] == "x" || tokens[i-1] == "y") {
				continue
			}
			return n
		}
	}
	return 0
}

// extractCreateName extracts the raw, case-preserving name of a folder or file
// to create from the original request text.
func extractCreateName(text string) string {
	if q := QuotedText(text); q != "" {
		return strings.TrimSpace(q)
	}
	if m := reNamedPhrase.FindStringSubmatch(text); m != nil {
		raw := reTrailingPath.ReplaceAllString(m[1], "")
		raw = strings.TrimSpace(strings.Trim(raw, `"'.,;:`))
		if raw != "" {
			return raw
		}
	}
	if m := reDirectCreate.FindStringSubmatch(text); m != nil {
		cand := strings.TrimSpace(strings.Trim(m[1], `"'.,;:`))
		low := strings.ToLower(cand)
		skip := map[string]bool{
			"in": true, "inside": true, "on": true, "at": true, "under": true,
			"with": true, "named": true, "called": true, "name": true, "the": true,
			"a": true, "an": true, "new": true, "here": true, "please": true,
			"for": true, "to": true, "of": true, "and": true, "then": true,
		}
		if cand != "" && !skip[low] {
			return cand
		}
	}
	return ""
}

// extractPath extracts a filesystem path or standard directory mentioned after
// in/inside/under/at/on.
func extractPath(text string) string {
	m := reExplicitPath.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	raw := strings.TrimSpace(strings.TrimRight(m[1], ".,;:"))
	low := strings.ToLower(raw)
	switch {
	case low == "file system" || low == "filesystem" || low == "root":
		return "/"
	case strings.HasPrefix(low, "home"):
		return "~"
	case low == "desktop":
		return "~/Desktop"
	case low == "downloads":
		return "~/Downloads"
	case low == "documents":
		return "~/Documents"
	case low == "pictures":
		return "~/Pictures"
	case low == "music":
		return "~/Music"
	case low == "videos":
		return "~/Videos"
	default:
		return raw
	}
}

// extractSearchQuery extracts the filename or pattern to search for in a
// find/search request, preserving case and glob/filename characters.
func extractSearchQuery(text string) string {
	if q := QuotedText(text); q != "" {
		return strings.TrimSpace(q)
	}
	rest := reFindPrefix.ReplaceAllString(text, "")
	if rest == text {
		return ""
	}
	rest = reTrailingPath.ReplaceAllString(rest, "")
	rest = strings.TrimSpace(rest)
	// Strip leading filler words ("a file named", "the folder called", "something called").
	fillers := map[string]bool{
		"a": true, "an": true, "the": true, "for": true, "file": true, "files": true,
		"folder": true, "folders": true, "dir": true, "directory": true, "directories": true,
		"something": true, "anything": true, "named": true, "called": true, "with": true, "name": true, "my": true,
	}
	fields := strings.Fields(rest)
	start := 0
	for start < len(fields) && fillers[strings.ToLower(strings.Trim(fields[start], `"'.,;:`))] {
		start++
	}
	if start >= len(fields) {
		return ""
	}
	return strings.TrimSpace(strings.Trim(strings.Join(fields[start:], " "), `"'.,;:`))
}

// extractUnknownProgram extracts the raw name of an app/program when the user
// asks to launch/open something not yet in the concept graph.
func extractUnknownProgram(text string, actionPhrase []string) string {
	if q := QuotedText(text); q != "" {
		return strings.TrimSpace(q)
	}
	skip := map[string]bool{
		"the": true, "a": true, "an": true, "please": true, "can": true, "you": true,
		"app": true, "application": true, "program": true, "software": true, "tool": true,
		"named": true, "called": true, "me": true, "my": true, "up": true,
	}
	for _, w := range actionPhrase {
		skip[w] = true
	}
	for _, w := range []string{"open", "launch", "start", "run", "show", "opening", "launching", "starting", "running"} {
		skip[w] = true
	}
	var out []string
	for _, raw := range strings.Fields(text) {
		clean := strings.Trim(raw, `"'.,;:!?`)
		if clean == "" || skip[strings.ToLower(clean)] {
			continue
		}
		out = append(out, clean)
	}
	return strings.Join(out, " ")
}
