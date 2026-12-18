package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"useless-agent/internal/llm"
)

// Thinking about a task before acting: is it realistic, is it critical,
// what does the concept space say, and — when it says nothing — what may
// be asked from outside (and trusted only as far as it checks out).

// alreadySo reports whether the goal holds already: the thing to open is
// on screen, the thing to close is not. Nothing is done then.
func (r *Runner) alreadySo(ctx context.Context, res *Resolution, actOn string) bool {
	switch res.ActionID {
	case "act.open":
		// What must exist is the named thing (the menu), not what is acted
		// on to produce it (the button).
		thing := res.ConceptID
		if thing == "display" {
			return false
		}
		inst := r.recognize(ctx, thing)
		if inst == nil {
			return false
		}
		if r.s.graph.HasPartTo(thing, CWindow) && !r.s.graph.IsA(thing, CWindow) {
			// A program is open when its window is on screen, not when an
			// icon or a menu entry stands for it: the instance found must be
			// a window of it, or lie inside one (its title names it).
			if withPart := r.instanceWithPart(ctx, thing, Plan{Target: CWindow, Scope: CWindow}); withPart == nil {
				inside := false
				cx, cy := inst.Rect.Center()
				for _, w := range r.s.NewEvaluator(r.recogRef).Evaluate(ctx, CWindow, 12) {
					if w.Identified && w.Rect.Pad(4).ContainsPoint(cx, cy) && w.Rect.Area() > inst.Rect.Area()*3 {
						inside = true
						break
					}
				}
				if !inside {
					return false
				}
			}
		}
		r.event("judge", thing, "", fmt.Sprintf("%s is on screen already (p=%.2f)", res.ConceptName, inst.Posterior))
		return true
	case "act.close", "act.close-all", "act.minimize-all", "act.show-desktop":
		if res.ActionID == "act.close" && actOn != CWindow && actOn != CMenu {
			return false
		}
		if inst := r.recognize(ctx, actOn); inst == nil {
			r.event("judge", actOn, "", fmt.Sprintf("no %s on screen: nothing to %s", res.ConceptName, res.ActionName))
			return true
		}
	}
	return false
}

// realism judges whether the goal can be reached at all from the concept
// space itself: a thing that is extinct or fictional does not exist, so
// nothing on the desktop can show it; an impossible action is refused before
// anything is tried.
func (r *Runner) realism(res *Resolution) string {
	g := r.s.graph
	absent := g.Out(res.ConceptID, RelExcludes)
	for _, e := range absent {
		if e.To == CExist {
			if c, ok := g.Get(e.From); ok {
				return fmt.Sprintf("%s does not exist (it is %s), so it cannot be %s — nothing to do", c.Name, strings.ToLower(r.describeState(e.From)), res.ActionName)
			}
		}
	}
	for _, cid := range g.Ancestors(res.ConceptID) {
		for _, e := range g.Out(cid, RelExcludes) {
			if e.To == CExist {
				if c, ok := g.Get(res.ConceptID); ok {
					return fmt.Sprintf("%s is a kind of %s, which does not exist, so it cannot be %s", c.Name, strings.ToLower(shortName(cid)), res.ActionName)
				}
			}
		}
	}
	for _, id := range []string{"de-extinction", "act.format-disk"} {
		_ = id
	}
	if p := g.IsAProbability(res.ActionID, "act.format-disk", r.s.EdgeProb); p > 0.5 {
		return "formatting a disk is refused: it would destroy everything on it"
	}
	return ""
}

// describeState names why something is absent (extinct, fictional).
func (r *Runner) describeState(id string) string {
	for _, e := range r.s.graph.Out(id, RelIs) {
		if c, ok := r.s.graph.Get(e.To); ok && (e.To == "extinct" || e.To == "fictional" || e.To == "dead") {
			return c.Description
		}
	}
	return "absent"
}

// criticalityOf returns how much harm a mistake in the goal could do, from
// the action concept itself and from the ways that reach it.
func (r *Runner) criticality(res *Resolution) (string, string) {
	level, why := "", ""
	g := r.s.graph
	if a, ok := g.Get(res.ActionID); ok {
		if l, _ := a.Attributes["criticality"].(string); l != "" {
			level, why = l, fmt.Sprintf("%s is %s: %s", a.Name, l, a.Description)
		}
	}
	for _, p := range r.s.Plans(res.ActionID, res.ActOn) {
		if a, ok := g.Get(p.Primitive); ok {
			if l, _ := a.Attributes["criticality"].(string); l != "" && criticalRank(l) > criticalRank(level) {
				level, why = l, fmt.Sprintf("the way %s is %s", r.describePlan(p), l)
			}
		}
		if l, _ := p.Params["criticality"].(string); l != "" && criticalRank(l) > criticalRank(level) {
			level, why = l, fmt.Sprintf("the way %s is %s", r.describePlan(p), l)
		}
	}
	return level, why
}

func criticalRank(level string) int {
	switch level {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	}
	return 0
}

// confirmed reports whether the person explicitly asked for a critical
// action (asked twice, or said so in so many words).
func confirmed(request string) bool {
	t := strings.ToLower(request)
	for _, w := range []string{"yes", "confirm", "confirmed", "i am sure", "i'm sure", "really", "definitely", "please do", "do it", "force"} {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// closeAll closes every window and menu on screen (or, for one program, only
// its windows) through each thing's own way of being closed, confirming
// each is gone. "Everything" on a desktop means the windows, never the
// desktop itself.
func (r *Runner) closeAll(ctx context.Context, res *Resolution, minimize bool, others bool) error {
	return r.closeWindows(ctx, res, 0, minimize, others)
}

// closeWindows closes up to count windows (0 = all windows and menus) on
// screen, confirming each is gone. When a window's close button is not found
// visually, it focuses that specific window's header and sends Alt+F4.
// inScreenRegion reports whether rect r's center lies in the named screen
// region ("left", "right", "top", "bottom", "top-left", ...). Empty where
// matches the whole screen.
func inScreenRegion(r Rect, where string, screen Rect) bool {
	if where == "" || screen.W() <= 0 || screen.H() <= 0 {
		return true
	}
	cx, cy := r.Center()
	midX := screen.X0 + screen.W()/2
	midY := screen.Y0 + screen.H()/2
	switch where {
	case "left":
		return cx < midX
	case "right":
		return cx >= midX
	case "top":
		return cy < midY
	case "bottom":
		return cy >= midY
	case "top-left":
		return cx < midX && cy < midY
	case "top-right":
		return cx >= midX && cy < midY
	case "bottom-left":
		return cx < midX && cy >= midY
	case "bottom-right":
		return cx >= midX && cy >= midY
	case "center", "middle":
		return cx >= screen.X0+screen.W()/4 && cx <= screen.X0+screen.W()*3/4 &&
			cy >= screen.Y0+screen.H()/4 && cy <= screen.Y0+screen.H()*3/4
	}
	return true
}

func (r *Runner) closeWindows(ctx context.Context, res *Resolution, count int, minimize bool, others bool) error {
	var deadline time.Time
	if r.deps.MaxTime > 0 {
		deadline = time.Now().Add(r.deps.MaxTime)
	}
	timedOut := func() bool { return !deadline.IsZero() && time.Now().After(deadline) }
	screen := obsRectSize(r)
	where, _ := res.Params["where"].(string)
	var report []string
	closed := 0
	maxRounds := 6
	if count > 0 {
		maxRounds = max(6, count*2+2)
	}
	for round := 0; round < maxRounds && !timedOut(); round++ {
		if count > 0 && closed >= count {
			break
		}
		obs := r.observe(ctx, true)
		if obs == nil && ctx.Err() != nil {
			return r.cancel(ctx)
		}
		var targets []*Instance
		ev := r.s.NewEvaluator(obs)
		if res.ConceptID != "desktop" && res.ConceptID != "display" && r.s.graph.IsA(res.ConceptID, "program") {
			// Inside one program: only its windows.
			for _, inst := range r.s.NewEvaluator(obs).Evaluate(ctx, res.ActOn, 12) {
				if !inst.Identified {
					continue
				}
				for _, w := range r.s.NewEvaluator(obs).Evaluate(ctx, CWindow, 24) {
					if w.Identified && inst.Rect.Overlaps(w.Rect) {
						targets = append(targets, w)
					}
				}
			}
		} else {
			for _, w := range ev.Evaluate(ctx, CWindow, 24) {
				if w.Identified && !r.looksLikeMenu(ev, w.Rect) && !r.coveredByPanel(obs, w.Rect) && inScreenRegion(w.Rect, where, screen) {
					targets = append(targets, w)
				}
			}
			if count == 0 && where == "" {
				for _, cid := range []string{CMenu, "desktop.dialog"} {
					for _, m := range r.s.NewEvaluator(obs).Evaluate(ctx, cid, 24) {
						if m.Identified {
							targets = append(targets, m)
						}
					}
				}
			}
		}
		if len(targets) == 0 {
			break
		}
		// One thing once: a window seen as a window and as a dialog is one.
		var uniq []*Instance
		for _, t := range targets {
			dup := false
			for _, u := range uniq {
				if u.Rect.IoU(t.Rect) >= 0.5 || u.Rect.ContainsRect(t.Rect) || t.Rect.ContainsRect(u.Rect) {
					dup = true
					break
				}
			}
			if !dup {
				uniq = append(uniq, t)
			}
		}
		targets = uniq
		r.recogRef = obs // each thing's controls are looked for on the frame it was found on
		for _, t := range targets {
			if ctx.Err() != nil {
				return r.cancel(ctx)
			}
			if timedOut() || (count > 0 && closed >= count) {
				break
			}
			goal := "act.close"
			if minimize && t.ConceptID == CWindow {
				goal = "act.minimize"
			}
			ways := r.s.Plans(goal, t.ConceptID)
			done := false
			for _, way := range ways {
				// Keys go to whatever has focus: with several things open, a
				// key meant for one closes another — or, with nothing focused,
				// reaches the session itself (Alt+F4 on a bare desktop asks to
				// log out). Only each thing's own controls are used here first.
				if way.Primitive == "act.key" {
					continue
				}
				r.plan = way
				ok, att := r.actAndVerify(ctx, &Resolution{ConceptID: t.ConceptID, ConceptName: t.ConceptName, ActionID: goal, ActionName: shortName(goal), ActOn: t.ConceptID, Params: map[string]any{}}, way, t, 0)
				if ok {
					closed++
					report = append(report, fmt.Sprintf("%s at (%d,%d) %sd", t.ConceptName, t.Rect.X0, t.Rect.Y0, strings.TrimPrefix(goal, "act.")))
					done = true
					break
				}
				_ = att
			}
			// Fallback for a headerless/CSD window whose close button wasn't found:
			// click inside the window's top bar to focus it, then send Alt+F4.
			if !done && !minimize && t.ConceptID == CWindow && r.deps.Actuator != nil {
				fx := t.Rect.X0 + max(20, t.Rect.W()/3)
				fy := t.Rect.Y0 + min(14, max(4, t.Rect.H()/10))
				_ = r.deps.Actuator.Click(ctx, fx, fy)
				sleepCtx(ctx, 120*time.Millisecond)
				keyWay := Plan{Goal: goal, Primitive: "act.key", Params: map[string]any{"key": "alt+f4"}, P: 0.5, Scope: CWindow}
				r.plan = keyWay
				ok, _ := r.actAndVerify(ctx, &Resolution{ConceptID: t.ConceptID, ConceptName: t.ConceptName, ActionID: goal, ActionName: shortName(goal), ActOn: t.ConceptID, Params: map[string]any{}}, keyWay, t, 0)
				if ok {
					closed++
					report = append(report, fmt.Sprintf("%s at (%d,%d) closed via focus+Alt+F4", t.ConceptName, t.Rect.X0, t.Rect.Y0))
					done = true
				}
			}
			if !done {
				report = append(report, fmt.Sprintf("%s at (%d,%d) could not be closed", t.ConceptName, t.Rect.X0, t.Rect.Y0))
			} else if count == 0 || closed < count {
				// Re-observe fresh frame immediately after closing a window so
				// any stacked window uncovered underneath is detected at its
				// true position and controls.
				break
			}
		}
		_ = screen
	}
	if count > 0 {
		if closed >= count {
			return r.finish("completed", fmt.Sprintf("%s: closed %d window(s) (%s)", epRequest(r), closed, strings.Join(report, "; ")))
		}
		// Check if any windows still remain; if none remain, we closed every open window.
		if obs := r.observe(ctx, true); obs != nil {
			left := 0
			ev := r.s.NewEvaluator(obs)
			for _, w := range ev.Evaluate(ctx, CWindow, 24) {
				if w.Identified && !r.looksLikeMenu(ev, w.Rect) && !r.coveredByPanel(obs, w.Rect) && inScreenRegion(w.Rect, where, screen) {
					left++
				}
			}
			if left == 0 {
				if closed == 0 {
					return r.finish("completed", fmt.Sprintf("%s: no windows were open", epRequest(r)))
				}
				return r.finish("completed", fmt.Sprintf("%s: closed %d window(s) (no more windows were open)", epRequest(r), closed))
			}
			return r.fail(ctx, fmt.Sprintf("did not succeed: closed %d of %d requested window(s), %d still open (%s)", closed, count, left, strings.Join(report, "; ")))
		}
	}
	// Look once more: nothing identified as a window (in the requested region) should remain.
	if obs := r.observe(ctx, true); obs != nil {
		left := 0
		ev := r.s.NewEvaluator(obs)
		for _, w := range ev.Evaluate(ctx, CWindow, 24) {
			if w.Identified && !r.looksLikeMenu(ev, w.Rect) && !r.coveredByPanel(obs, w.Rect) && inScreenRegion(w.Rect, where, screen) {
				left++
			}
		}
		if left > 0 {
			notes := strings.Join(report, "; ")
			if notes == "" {
				notes = "nothing to close"
			}
			return r.fail(ctx, fmt.Sprintf("did not succeed: %d window(s) still open (%s)", left, notes))
		}
	}
	if len(report) == 0 {
		report = append(report, "nothing was open")
	}
	return r.finish("completed", fmt.Sprintf("%s: %s", epRequest(r), strings.Join(report, "; ")))
}

// coveredByPanel reports whether a "window" is really a panel strip (the
// panel runs the whole width at the top and is sometimes seen as a patch).
func (r *Runner) coveredByPanel(obs *Observation, rect Rect) bool {
	for _, pn := range obs.Evidence("desktop.panel") {
		if pn.Rect.Intersection(rect).Area()*10 >= rect.Area()*6 {
			return true
		}
	}
	return false
}

func epRequest(r *Runner) string {
	if r.ep != nil {
		return r.ep.Request
	}
	return "close"
}

// toolAvailable reports whether a command-line tool exists on this computer.
func toolAvailable(name string) bool {
	if name == "" {
		return false
	}
	cmd := exec.Command("sh", "-c", "command -v "+strings.Fields(name)[0]+" >/dev/null 2>&1")
	return cmd.Run() == nil
}

// pickTool returns the first of the candidate tools that is installed here
// (the knowledge says which tools can do the thing; the machine says which
// of them it has).
func pickTool(candidates []string) string {
	for _, c := range candidates {
		if toolAvailable(c) {
			return c
		}
	}
	return ""
}

// askOutside asks a language model for the parts the concept space lacks —
// concepts and ways — in a form the engine can read. What comes back is
// knowledge from outside: it is added marked as such (trust: llm), and
// whatever it proposes is verified like any other way; critical actions
// are never taken on its word.
func (r *Runner) askOutside(ctx context.Context, res *Resolution, actOn string) {
	if r.deps.LLM == nil || !r.s.LLMAllowed() {
		return
	}
	client, model, err := r.deps.LLM.Client(r.deps.Provider, r.deps.Model)
	if err != nil || client == nil {
		r.s.RecordLLMFailure(err)
		return
	}
	r.ep.LLMRequests++
	if r.deps.LLMRequests != nil {
		r.deps.LLMRequests(1)
	}
	g := r.s.graph
	var kinds []string
	for _, c := range g.Lineage(res.ConceptID) {
		kinds = append(kinds, c)
	}
	var prims []string
	for p := range primitives {
		prims = append(prims, p)
	}
	prompt := fmt.Sprintf(`You extend a concept graph that a desktop automation engine reasons with.
Goal: %q on %q (a %s). The graph has no way to reach it yet.
Primitives the engine can perform: %s.
Known ways look like: {"goal":"act.open","primitive":"act.click","params":{"target":"desktop.menu-entry"},"p":0.7}.
Reply with JSON only:
{"concepts":[{"id":"desktop.xyz","name":"xyz","aliases":["x"],"isA":"program","description":"what it is"}],
 "ways":[{"goal":"%s","primitive":"act.click|act.key|act.type|act.run|act.drag|act.move|act.scroll|act.double-click|act.right-click","params":{"target":"<optional concept id>","key":"<optional>","cmd":"<optional command>"},"p":0.0,"note":"why"}]}
Only ways made of the primitives; params only those shown; at most 4 ways; p is your estimate of how often it works on Linux.`,
		res.ActionName, res.ConceptName, strings.Join(kinds, "/"), strings.Join(prims, ", "), res.ActionID)
	req := &llm.ChatCompletionRequest{Model: model, Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "You answer with JSON only."},
		{Role: llm.RoleUser, Content: prompt},
	}, JSONMode: true, MaxTokens: 600, ThinkingLevel: r.deps.Thinking}
	llmCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	resp, err := client.CreateChatCompletion(llmCtx, req)
	if err != nil || resp == nil || len(resp.Choices) == 0 {
		r.s.RecordLLMFailure(err)
		r.event("ask", res.ConceptID, "llm", fmt.Sprintf("asking outside failed (continuing locally): %v", err))
		return
	}
	content := resp.Choices[0].Message.Content
	if i, j := strings.Index(content, "{"), strings.LastIndex(content, "}"); i >= 0 && j > i {
		content = content[i : j+1]
	}
	var out struct {
		Concepts []struct {
			ID, Name, IsA, Description string
			Aliases                    []string
		} `json:"concepts"`
		Ways []struct {
			Goal, Primitive, Note string
			Params                map[string]any
			P                     float64
		} `json:"ways"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		r.event("ask", res.ConceptID, "llm", "the answer was not readable as JSON")
		return
	}
	added := 0
	for _, c := range out.Concepts {
		if c.ID == "" || c.Name == "" {
			continue
		}
		if !strings.HasPrefix(c.ID, "desktop.") && !strings.HasPrefix(c.ID, "program.") && !strings.HasPrefix(c.ID, "app.") {
			c.ID = "desktop." + c.ID
		}
		nc := &Concept{ID: c.ID, Name: c.Name, Description: c.Description, Kind: KindDesktop, Aliases: append([]string{strings.ToLower(c.Name)}, c.Aliases...), Taskable: true}
		g.AddConcept(nc)
		if c.IsA != "" {
			if _, ok := g.Get(c.IsA); ok {
				g.AddEdge(c.ID, c.IsA, RelIsA, 0.6, map[string]any{"trust": "llm"})
			}
		}
		added++
	}
	for _, w := range out.Ways {
		if !primitives[w.Primitive] || w.Goal == "" {
			continue
		}
		if a, ok := g.Get(w.Primitive); ok && criticalRank(fmt.Sprint(a.Attributes["criticality"])) >= 3 {
			r.event("ask", res.ConceptID, "llm", fmt.Sprintf("refused a suggested %s: it is critical and comes from outside", a.Name))
			continue
		}
		if w.Primitive == "act.run" && !r.s.graph.IsA(res.ActOn, "program") && res.ActionID != "act.set" {
			continue // commands only where the graph already knows they belong
		}
		meta := map[string]any{"trust": "llm", "note": w.Note}
		for k, v := range w.Params {
			if k == "target" || k == "scope" || k == "requires" || k == "key" {
				meta[k] = v
			}
		}
		if cmd, ok := w.Params["cmd"].(string); ok && w.Primitive == "act.run" {
			meta["cmd"] = cmd
			meta["command"] = true
		}
		if s, ok := meta["scope"].(string); !ok || s == "" {
			meta["scope"] = "program"
		}
		g.AddEdge(w.Goal, w.Primitive, RelMeans, clamp(w.P, 0.05, 0.6), meta)
		added++
	}
	r.event("ask", res.ConceptID, "llm", fmt.Sprintf("asked outside about %s: %d concept(s) and way(s) added, to be verified", res.ActionName, added))
}

// expandPath resolves ~ and standard prefixes to an absolute path.
func expandPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			return h
		}
		return "/"
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil && h != "" {
			if p == "~" {
				return h
			}
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// findInstalledApp probes the local machine (PATH + standard XDG .desktop
// entries) for a program by name. Returns the executable command and true if
// installed; otherwise ("", false). Zero LLM calls.
func findInstalledApp(name string) (string, bool) {
	raw := strings.TrimSpace(name)
	if raw == "" {
		return "", false
	}
	low := strings.ToLower(raw)
	candidates := []string{raw, low, strings.ReplaceAll(low, " ", "-"), strings.ReplaceAll(low, " ", "")}
	for _, c := range uniqStrings(candidates) {
		if c == "" || strings.ContainsAny(c, "/ \t\n;&|$`") {
			continue
		}
		if _, err := exec.LookPath(c); err == nil {
			return c, true
		}
	}
	// Scan XDG desktop entry directories.
	dirs := []string{"/usr/share/applications", "/usr/local/share/applications"}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		dirs = append(dirs, filepath.Join(h, ".local/share/applications"))
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			base := strings.ToLower(strings.TrimSuffix(e.Name(), ".desktop"))
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			var entryName, execLine string
			inMain := false
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "[") {
					inMain = line == "[Desktop Entry]"
					continue
				}
				if !inMain {
					continue
				}
				if strings.HasPrefix(line, "Name=") && entryName == "" {
					entryName = strings.TrimSpace(strings.TrimPrefix(line, "Name="))
				} else if strings.HasPrefix(line, "Exec=") && execLine == "" {
					execLine = strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
				}
			}
			if execLine == "" {
				continue
			}
			if base == low || strings.ToLower(entryName) == low || strings.HasSuffix(base, "."+low) {
				// Strip %u/%f/%F field codes and verify binary exists.
				fields := strings.Fields(execLine)
				var clean []string
				for _, f := range fields {
					if strings.HasPrefix(f, "%") {
						continue
					}
					clean = append(clean, f)
				}
				if len(clean) == 0 {
					continue
				}
				bin := strings.Trim(clean[0], `"'`)
				if _, err := exec.LookPath(bin); err == nil {
					return strings.Join(clean, " "), true
				}
			}
		}
	}
	return "", false
}

// handleUnknownProgram handles requests to launch/open a program that is not
// a known concept in the graph: probes locally whether it is installed,
// launches it if found, or fails immediately with a clear explanation if not.
func (r *Runner) handleUnknownProgram(ctx context.Context, res *Resolution) error {
	name, _ := res.Params["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	factKey := "installed:" + strings.ToLower(name)
	var cmd string
	var installed bool
	if f, ok := r.s.Memory().GetFact(factKey); ok {
		if s, ok := f.Value.(string); ok && s != "" {
			cmd, installed = s, true
		} else if b, ok := f.Value.(bool); ok && !b {
			installed = false
		}
	} else {
		cmd, installed = findInstalledApp(name)
		if installed {
			r.s.Memory().SetFact(factKey, "program", cmd, 1.0, "probe", 2*time.Minute)
		} else {
			r.s.Memory().SetFact(factKey, "program", false, 1.0, "probe", 2*time.Minute)
		}
	}
	if !installed {
		msg := fmt.Sprintf("%q is not installed on this computer (checked PATH and desktop applications)", name)
		r.event("judge", "program", "env.installed", msg)
		return r.fail(ctx, msg)
	}
	r.event("plan", "program", "env.installed", fmt.Sprintf("found %q installed (%s): launching", name, cmd))
	if r.deps.Actuator == nil {
		return r.fail(ctx, fmt.Sprintf("found %q (%s) but no actuator is available", name, cmd))
	}
	r.before = r.windowsBefore()
	r.s.Memory().RecordAction("program", name, "launch "+cmd)
	if err := r.deps.Actuator.Run(ctx, cmd); err != nil {
		return r.fail(ctx, fmt.Sprintf("could not launch %q (%s): %v", name, cmd, err))
	}
	// Confirm a new window appears (best-effort short wait).
	exp := &ExpectationState{ConceptID: CWindow, ConceptName: name + " window", MinMs: 250, MaxMs: 4000}
	r.ep.Expectations = []*ExpectationState{exp}
	if r.verify(ctx, res, []*ExpectationState{exp}, &Instance{ConceptID: "program", ConceptName: name}, time.Now()) {
		r.s.Memory().SetFact("last.opened", "program", name, 0.95, "action", 0)
		return r.finish("completed", fmt.Sprintf("launched %s (%s)", name, cmd))
	}
	return r.fail(ctx, fmt.Sprintf("started %s (%s), but no window appeared within 4s", name, cmd))
}

// anyCommandInstalled reports whether at least one candidate command for a
// known program concept exists on this computer (or matches a .desktop entry).
func (r *Runner) anyCommandInstalled(conceptID string) bool {
	cmds := r.commandsFor(&Resolution{ConceptID: conceptID, ActOn: conceptID, ActionID: "act.open"}, Plan{Command: true})
	for _, c := range cmds {
		fields := strings.Fields(c)
		if len(fields) > 0 && toolAvailable(fields[0]) {
			return true
		}
	}
	if c, ok := r.s.graph.Get(conceptID); ok {
		if _, found := findInstalledApp(c.Name); found {
			return true
		}
		for _, a := range c.Aliases {
			if _, found := findInstalledApp(a); found {
				return true
			}
		}
	}
	return false
}

// findInFilesystem performs a fast, bounded local filesystem search without
// invoking an LLM or hanging on virtual filesystems.
func (r *Runner) findInFilesystem(ctx context.Context, res *Resolution) error {
	query, _ := res.Params["query"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return r.fail(ctx, "no file or pattern name was given to search for")
	}
	rawPath, _ := res.Params["path"].(string)
	root := expandPath(rawPath)
	r.event("plan", res.ConceptID, "env.fs-find", fmt.Sprintf("searching for %q under %s", query, root))
	r.subtask(2, fmt.Sprintf("Search %s for %q", root, query), true, nil)

	searchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	t0 := time.Now()
	lowQuery := strings.ToLower(query)
	isGlob := strings.ContainsAny(query, "*?[")
	skipDirs := map[string]bool{
		"/proc": true, "/sys": true, "/dev": true, "/run": true, "/snap": true,
	}
	skipNames := map[string]bool{
		".git": true, "node_modules": true, ".cache": true, "__pycache__": true,
	}
	rootDepth := strings.Count(filepath.Clean(root), string(os.PathSeparator))
	maxDepth := 8
	if root == "/" {
		maxDepth = 6
	}
	const maxMatches = 20
	var matches []string

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if searchCtx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != root && (skipDirs[p] || skipNames[d.Name()]) {
				return fs.SkipDir
			}
			depth := strings.Count(filepath.Clean(p), string(os.PathSeparator)) - rootDepth
			if depth > maxDepth {
				return fs.SkipDir
			}
		}
		if p == root {
			return nil
		}
		name := d.Name()
		matched := false
		if isGlob {
			if ok, _ := filepath.Match(lowQuery, strings.ToLower(name)); ok {
				matched = true
			}
		} else if strings.Contains(strings.ToLower(name), lowQuery) {
			matched = true
		}
		if matched {
			matches = append(matches, p)
			if len(matches) >= maxMatches {
				return fs.SkipAll
			}
		}
		return nil
	})

	durMs := time.Since(t0).Milliseconds()
	r.s.Memory().SetFact("last.found.query", res.ConceptID, query, 1.0, "probe", 5*time.Minute)
	r.s.Memory().SetFact("last.found", res.ConceptID, matches, 1.0, "probe", 5*time.Minute)
	if len(matches) == 0 {
		msg := fmt.Sprintf("no files matching %q found in %s (%dms)", query, root, durMs)
		r.event("met", res.ConceptID, "env.fs-find", msg, 0, 5000, durMs)
		r.s.Memory().RecordEvent("goal-met", res.ConceptID, res.ConceptName, msg, durMs)
		return r.finish("completed", msg)
	}
	shown := matches
	more := ""
	if len(shown) > 5 {
		more = fmt.Sprintf(" (+%d more)", len(shown)-5)
		shown = shown[:5]
	}
	msg := fmt.Sprintf("found %d match(es) for %q in %s (%dms): %s%s", len(matches), query, root, durMs, strings.Join(shown, ", "), more)
	r.event("met", res.ConceptID, "env.fs-find", msg, 0, 5000, durMs)
	r.s.Memory().RecordEvent("goal-met", res.ConceptID, res.ConceptName, msg, durMs)
	return r.finish("completed", msg)
}

// showTime handles requests to show the current time or open the panel clock:
// clicks the recognized panel clock applet if present on screen (opening the
// desktop's clock/calendar popup) and always reports the current local time.
func (r *Runner) showTime(ctx context.Context, res *Resolution) error {
	now := time.Now()
	formatted := now.Format("15:04:05 MST (Mon, 02 Jan 2006)")
	r.s.Memory().SetFact("current.time", "de.panel-clock", formatted, 1.0, "probe", 15*time.Second)

	if obs := r.observe(ctx, true); obs != nil && r.deps.Actuator != nil {
		if clk := r.recognize(ctx, "de.panel-clock"); clk != nil {
			cx, cy := clk.Rect.Center()
			r.s.Memory().RecordAction("de.panel-clock", "clock", fmt.Sprintf("click panel clock at (%d,%d)", cx, cy))
			if err := r.deps.Actuator.Click(ctx, cx, cy); err == nil {
				r.event("act", "de.panel-clock", "pixel.panel-clock", fmt.Sprintf("clicked panel clock at (%d,%d)", cx, cy))
				r.s.Memory().RecordEvent("goal-met", "de.panel-clock", "clock", "time: "+formatted, 0)
				return r.finish("completed", fmt.Sprintf("current time: %s (opened panel clock at %d,%d)", formatted, cx, cy))
			}
		}
	}
	r.event("met", "de.panel-clock", "env.clock", "current time: "+formatted)
	r.s.Memory().RecordEvent("goal-met", "de.panel-clock", "clock", "time: "+formatted, 0)
	return r.finish("completed", fmt.Sprintf("current time: %s", formatted))
}
