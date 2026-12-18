package conceptspace

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Reaching what is not on screen. Nothing here knows any concept: the
// runner asks the graph where a thing comes from (what expects it after
// which action), which commands do a thing (and how likely each is here),
// and how a window is carried — the graph holds the knowledge.

// windowsBefore lists the windows identified on the latest frame.
func (r *Runner) windowsBefore() []*Instance {
	obs := r.s.LatestFrame()
	if obs == nil {
		return nil
	}
	var out []*Instance
	for _, inst := range r.s.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 16) {
		if inst.Identified {
			out = append(out, inst)
		}
	}
	return out
}

// existedBefore reports whether a rect is one of the windows identified
// before the action.
func (r *Runner) existedBefore(rect Rect) bool {
	// The same thing: a menu that opened inside a window that was already
	// there is new, so only a real overlap of the two counts.
	for _, b := range r.before {
		if b.Rect.IoU(rect) >= 0.5 {
			return true
		}
	}
	return false
}

// available reports whether a concept can be acted on now: it is on
// screen, or it is the desktop or the display, which always are.
func (r *Runner) available(id string) bool {
	return id == "desktop" || id == "display" || r.onScreen(id)
}

// produce brings on screen what a way needs but cannot find. The graph
// says what expects that thing after which action on what: the
// applications button expects the applications menu after a click, the
// desktop expects its run dialog after a key. The expecting thing, when it
// is on screen, is acted on through its own way, and the expectation is
// verified like any other. It reports whether the thing now exists.
func (r *Runner) produce(ctx context.Context, res *Resolution, plan Plan) bool {
	need := plan.Target
	if need == "" || ctx.Err() != nil {
		return false
	}
	if r.identifiedNow(need) {
		return true // it is on screen already (a menu left open, a dialog)
	}
	r.produced[need] = true
	g := r.s.graph
	// What produces it: the thing itself, and what holds it directly as a
	// part (a menu holds its entries). An expectation of a *kind* of it (a
	// launcher expects "a window" after a click) does not produce this
	// particular thing and is not followed.
	sources := []string{need}
	for _, e := range g.In(need, RelHasPart) {
		sources = append(sources, e.From)
	}
	type source struct {
		from, action string
		edge         *Edge
	}
	var cands []source
	for _, cid := range uniqStrings(sources) {
		for _, e := range g.In(cid, RelExpect) {
			if !r.available(e.From) || e.From == need {
				continue
			}
			for _, a := range e.MetaStrings("after") {
				cands = append(cands, source{e.From, a, e})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return r.s.EdgeProb(cands[i].edge) > r.s.EdgeProb(cands[j].edge) })
	for _, c := range cands {
		if ctx.Err() != nil {
			return false
		}
		var way *Plan
		for _, p := range r.s.Plans(c.action, c.from) {
			if p.Primitive == "act.wait" || (p.Command && len(r.commandsFor(res, p)) == 0) {
				continue
			}
			way = &p
			break
		}
		if way == nil {
			continue
		}
		if key := c.edge.MetaString("key"); key != "" {
			if _, ok := way.Params["key"].(string); !ok {
				way.Params["key"] = key
			}
		}
		name := shortName(c.from)
		if concept, ok := g.Get(c.from); ok && concept.Name != "" {
			name = concept.Name
		}
		what := shortName(need)
		if concept, ok := g.Get(need); ok && concept.Name != "" {
			what = concept.Name
		}
		r.event("reach", need, "", fmt.Sprintf("%s is not on screen; the %s produces it: %s", what, name, r.describePlan(*way)))
		r.subtask(2, fmt.Sprintf("No %s on screen: %s to get it", what, r.describePlan(*way)), true, nil)
		inst := r.recognize(ctx, c.from)
		if inst == nil {
			r.event("reach", c.from, "", fmt.Sprintf("the %s is not on screen either", name))
			continue
		}
		syn := &Resolution{ConceptID: c.from, ConceptName: name, ActionID: c.action, ActionName: c.action, ActOn: c.from, By: "graph", Confidence: r.s.EdgeProb(c.edge), Reason: "to get " + what}
		ok, att := r.actAndVerify(ctx, syn, *way, inst, 0)
		if ok {
			r.event("reach", need, "", fmt.Sprintf("%s now on screen", what))
			return true
		}
		r.event("reach", c.from, "", fmt.Sprintf("did not get the %s: %s", what, att.Note))
	}
	return false
}

// identifiedNow reports whether any instance of a concept is identified on
// the latest frame.
func (r *Runner) identifiedNow(conceptID string) bool {
	obs := r.s.LatestFrame()
	if obs == nil {
		return false
	}
	for _, inst := range r.s.NewEvaluator(obs).Evaluate(context.Background(), conceptID, r.s.config.MaxAnchors) {
		if inst.Identified {
			return true
		}
	}
	return false
}

// closeAfter closes a menu or dialog a way opened and left open, through the
// graph's own way of closing it (a key), before the next way is tried.
func (r *Runner) closeAfter(ctx context.Context, plan Plan) {
	t := plan.Target
	if t == "" || ctx.Err() != nil {
		return
	}
	if !r.s.graph.IsA(t, CMenu) && !r.s.graph.IsA(t, "desktop.dialog") && t != CMenu {
		return
	}
	if !r.onScreen(t) {
		return
	}
	for _, p := range r.s.Plans("act.close", t) {
		if p.Primitive != "act.key" {
			continue
		}
		key, _ := p.Params["key"].(string)
		var mods []string
		if k, m, ok := normalizeKey(key); ok {
			key, mods = k, m
		}
		if key == "" {
			continue
		}
		r.event("act", t, "", fmt.Sprintf("close: %s", key))
		_ = r.deps.Actuator.TapKey(ctx, key, mods)
		sleepCtx(ctx, 400*time.Millisecond)
		r.failed = nil
		return
	}
}

// activeDE returns the detected desktop environment (from the graph, working
// memory, on-screen env prober, or standard XDG environment variables).
func (r *Runner) activeDE() string {
	if de := strings.ToLower(r.s.graph.DE()); de != "" {
		return de
	}
	if f, ok := r.s.Memory().GetFact("env.de"); ok {
		if s, ok := f.Value.(string); ok && s != "" {
			return strings.ToLower(s)
		}
	}
	for _, envVar := range []string{"XDG_CURRENT_DESKTOP", "DESKTOP_SESSION", "XDG_SESSION_DESKTOP"} {
		v := strings.ToLower(os.Getenv(envVar))
		switch {
		case strings.Contains(v, "kde") || strings.Contains(v, "plasma"):
			return "kde"
		case strings.Contains(v, "xfce"):
			return "xfce"
		case strings.Contains(v, "gnome"):
			return "gnome"
		case strings.Contains(v, "mate"):
			return "mate"
		case strings.Contains(v, "cinnamon"):
			return "cinnamon"
		}
	}
	return ""
}

// commandBinary extracts the primary executable name from a shell command line
// (skipping shell keywords like "for"/"if", variable assignments like
// "mon=$(...)", and env prefixes like "DEBIAN_FRONTEND=noninteractive").
func commandBinary(cmd string) string {
	keywords := map[string]bool{
		"for": true, "in": true, "do": true, "done": true, "if": true, "then": true,
		"else": true, "fi": true, "while": true, "case": true, "env": true, "sudo": true,
	}
	// Strip $(...) subshells so inner pipelines (e.g. mon=$(xrandr | awk ...))
	// don't hide the main executable (xfconf-query).
	var stripped strings.Builder
	depth := 0
	for i := 0; i < len(cmd); i++ {
		if i+1 < len(cmd) && cmd[i] == '$' && cmd[i+1] == '(' {
			depth++
			i++
			continue
		}
		if depth > 0 {
			if cmd[i] == '(' {
				depth++
			} else if cmd[i] == ')' {
				depth--
			}
			continue
		}
		stripped.WriteByte(cmd[i])
	}
	for _, stmt := range strings.FieldsFunc(stripped.String(), func(r rune) bool { return r == ';' || r == '&' || r == '|' }) {
		for _, f := range strings.Fields(stmt) {
			if strings.HasPrefix(f, "{") {
				return f
			}
			if strings.Contains(f, "=") || keywords[f] || strings.HasPrefix(f, "$") || strings.HasPrefix(f, "-") || len(f) == 1 {
				continue
			}
			return strings.Trim(f, `"'()`)
		}
	}
	return ""
}
// likely first: the target's (and action's) `done-by` edges, prioritized by
// whether the command's binary is actually installed on this machine and
// whether it matches the active desktop environment.
func (r *Runner) commandsFor(res *Resolution, plan Plan) []string {
	if !plan.Command {
		return nil
	}
	target := res.ActOn
	if res.ActionID == "act.set" {
		target = res.ConceptID
	}
	de := r.activeDE()
	type cand struct {
		cmd       string
		p         float64
		edge      *Edge
		installed bool
		deMatch   int // 2 = matches active DE, 1 = generic, 0 = other DE
		skip      bool
		why       string
	}
	var cands []cand
	seen := map[string]bool{}
	sources := append([]string{target}, r.s.graph.Lineage(target)...)
	if res.ActionID != "" {
		sources = append(sources, res.ActionID)
	}
	for _, cid := range sources {
		for _, e := range r.s.graph.Out(cid, RelDoneBy) {
			cmd := e.MetaString("cmd")
			if cmd == "" || seen[cmd] {
				continue
			}
			// If an edge is scoped to a specific action (e.g. act.update vs act.upgrade),
			// only use it for that action.
			if ea := e.MetaString("action"); ea != "" && res.ActionID != "" && ea != res.ActionID {
				continue
			}
			seen[cmd] = true
			c := cand{cmd: cmd, p: r.s.EdgeProb(e), edge: e, deMatch: 1}
			req := strings.ToLower(e.MetaString("requires"))
			if req != "" && req != "none" {
				if de != "" && req == de {
					c.deMatch = 2
				} else if r.onScreen(req) {
					c.deMatch = 2
				} else if de != "" && (req == "xfce" || req == "kde" || req == "gnome" || req == "mate" || req == "cinnamon") {
					c.deMatch = 0
					c.skip = true
					c.why = req
				} else {
					c.deMatch = 0
				}
			}
			// Check whether the command's primary executable is installed locally.
			first := commandBinary(cmd)
			if strings.HasPrefix(first, "{") {
				c.installed = true // template resolved later by fillCommand
			} else if first != "" {
				c.installed = toolAvailable(first)
			}
			cands = append(cands, c)
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].installed != cands[j].installed {
			return cands[i].installed
		}
		if cands[i].deMatch != cands[j].deMatch {
			return cands[i].deMatch > cands[j].deMatch
		}
		return cands[i].p > cands[j].p
	})
	// Check if at least one non-skipped command is installed locally; if so,
	// drop uninstalled commands so we never waste seconds on missing binaries.
	anyInstalled := false
	for _, c := range cands {
		if !c.skip && c.installed {
			anyInstalled = true
			break
		}
	}
	var out []string
	for _, c := range cands {
		if c.skip {
			if concept, ok := r.s.graph.Get(c.why); ok {
				r.event("plan", target, "", fmt.Sprintf("command %q skipped: for %s", c.cmd, concept.Name))
			}
			continue
		}
		if anyInstalled && !c.installed {
			continue
		}
		out = append(out, c.cmd)
	}
	return out
}

// fillCommand substitutes what the request names into a command line: the
// program's own name ({name}), the color ({color}) and a flat image of it
// ({image}).
func (r *Runner) fillCommand(res *Resolution, cmd string) (string, error) {
	// Tools are interchangeable: the knowledge says which tools can do a
	// thing, the machine says which of them it has — the first one present
	// is used, and the way is skipped when none is.
	if strings.Contains(cmd, "{downloader}") {
		tool := pickTool([]string{"curl", "wget", "aria2c"})
		if tool == "" {
			return "", fmt.Errorf("no download tool (curl, wget, aria2c) is installed")
		}
		cmd = strings.ReplaceAll(cmd, "{downloader}", tool)
	}
	if strings.Contains(cmd, "{installer}") {
		tool := pickTool([]string{"apt-get", "apt", "dnf", "yum", "pacman", "zypper"})
		if tool == "" {
			return "", fmt.Errorf("no package manager (apt, dnf, pacman, zypper) is installed")
		}
		cmd = strings.ReplaceAll(cmd, "{installer}", tool)
	}
	if strings.Contains(cmd, "{browser}") {
		tool := pickTool([]string{"xdg-open", "firefox", "chromium", "google-chrome"})
		if tool == "" {
			return "", fmt.Errorf("no web browser command is installed")
		}
		cmd = strings.ReplaceAll(cmd, "{browser}", tool)
	}
	if !strings.Contains(cmd, "{") {
		return cmd, nil
	}
	target := res.ActOn
	if res.ActionID == "act.set" {
		target = res.ConceptID
	}
	if strings.Contains(cmd, "{name}") {
		// The name the request gave, else the thing's own name (a program
		// installed under its name).
		name, _ := res.Params["name"].(string)
		if name == "" {
			if c, ok := r.s.graph.Get(target); ok {
				name = strings.ToLower(c.Name)
				if strings.ContainsAny(name, " ") {
					name = strings.ToLower(shortName(c.ID))
				}
			}
		}
		if strings.ContainsAny(name, "\"'`$;&|<>") {
			return "", fmt.Errorf("not a usable name: %q", name)
		}
		// If a target directory path was specified (e.g. "create dir foo in /tmp"),
		// join path and name so mkdir/touch creates it in the requested place.
		if p, _ := res.Params["path"].(string); p != "" && (res.ActionID == "act.create") {
			name = filepath.Join(expandPath(p), name)
		}
		// Quote names containing spaces safely for sh -c.
		if strings.ContainsAny(name, " \t") {
			name = "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
		}
		cmd = strings.ReplaceAll(cmd, "{name}", name)
	}
	if value, ok := res.Params["value"].(string); ok && value != "" {
		if c, ok := r.s.graph.Get(value); ok && c.Attributes != nil {
			if hex, _ := c.Attributes["rgb"].(string); hex != "" {
				cmd = strings.ReplaceAll(cmd, "{color}", hex)
				if strings.Contains(cmd, "{image}") {
					path, err := r.colorImage(hex)
					if err != nil {
						return "", err
					}
					cmd = strings.ReplaceAll(cmd, "{image}", path)
				}
			}
		}
	}
	if strings.Contains(cmd, "{color}") || strings.Contains(cmd, "{image}") {
		return "", fmt.Errorf("the request names no color for the command")
	}

	return cmd, nil
}

// colorImage writes a small image of one color, for desktops whose
// background is set as a picture.
func (r *Runner) colorImage(hex string) (string, error) {
	dir := filepath.Join(os.TempDir(), "concept-space")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "color"+strings.ReplaceAll(strings.ToLower(hex), "#", "")+".png")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	rgbv, ok := parseHexColor(hex)
	if !ok {
		return "", fmt.Errorf("not a color: %s", hex)
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{rgbv.R, rgbv.G, rgbv.B, 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return "", err
	}
	return path, nil
}

// dragGeometry is where a window is grabbed (its header, away from its
// buttons) and where that point goes so the window lands where the request
// says: a corner, a point, or a shift.
func (r *Runner) dragGeometry(res *Resolution, plan Plan, inst *Instance) (gx, gy, tx, ty int, err error) {
	screen := obsRectSize(r)
	extent := inst.Rect
	if r.recogRef != nil {
		extent = r.s.ExtentOn(context.Background(), r.recogRef, inst)
	}
	header := Rect{X0: extent.X0, Y0: extent.Y0, X1: extent.X1, Y1: extent.Y0 + max(12, extent.H()/10)}
	if r.recogRef != nil {
		if h := r.s.findInside(context.Background(), r.recogRef, "desktop.window-header", extent.Pad(4)); h != nil {
			header = h.Rect
		}
	}
	// Not on a button: the first of a few points along the header that
	// lies in no identified window button.
	var buttons []Rect
	if r.recogRef != nil {
		for _, b := range r.s.NewEvaluator(r.recogRef).Evaluate(context.Background(), "desktop.window-button", 12) {
			if b.Identified && header.Pad(6).ContainsRect(b.Rect) {
				buttons = append(buttons, b.Rect.Pad(6))
			}
		}
	}
	_, gy = header.Center()
	gx = header.X0
	for _, fx := range []float64{0.15, 0.3, 0.45, 0.6, 0.75} {
		x := header.X0 + int(fx*float64(header.W()))
		free := true
		for _, b := range buttons {
			if b.ContainsPoint(x, gy) {
				free = false
				break
			}
		}
		if free {
			gx = x
			break
		}
	}
	if buttonsCoverAll(buttons, header) {
		gx, gy = header.Center()
	}
	// Where the window's corner goes.
	originX, originY := inst.Rect.X0, inst.Rect.Y0
	params := plan.Params
	if params == nil {
		params = map[string]any{}
	}
	if v, ok := res.Params["corner"].(string); ok && v != "" {
		if _, ok := params["corner"]; !ok {
			params["corner"] = v
		}
	}
	for _, k := range []string{"toX", "toY", "dx", "dy"} {
		if v, ok := res.Params[k].(int); ok {
			if _, ok := params[k]; !ok {
				params[k] = v
			}
		}
	}
	margin := 16
	topMargin := margin
	if r.recogRef != nil {
		for _, pn := range r.recogRef.Evidence("desktop.panel") {
			if pn.Rect.Y0 <= 8 && pn.Rect.Y1 < screen.H()/4 && pn.Rect.Y1+6 > topMargin {
				topMargin = pn.Rect.Y1 + 6
			}
		}
	}
	switch params["corner"] {
	case "top-left":
		originX, originY = margin, topMargin
	case "top-right":
		originX, originY = max(margin, screen.X1-inst.Rect.W()-margin), topMargin
	case "bottom-left":
		originX, originY = margin, max(topMargin, screen.Y1-inst.Rect.H()-margin)
	case "bottom-right":
		originX, originY = max(margin, screen.X1-inst.Rect.W()-margin), max(topMargin, screen.Y1-inst.Rect.H()-margin)
	case "center", "middle":
		originX, originY = (screen.W()-inst.Rect.W())/2, max(topMargin, (screen.H()-inst.Rect.H())/2)
	case "top-center":
		originX, originY = (screen.W()-inst.Rect.W())/2, topMargin
	case "bottom-center":
		originX, originY = (screen.W()-inst.Rect.W())/2, max(topMargin, screen.Y1-inst.Rect.H()-margin)
	case "left-center":
		originX, originY = margin, max(topMargin, (screen.H()-inst.Rect.H())/2)
	case "right-center":
		originX, originY = max(margin, screen.X1-inst.Rect.W()-margin), max(topMargin, (screen.H()-inst.Rect.H())/2)
	}
	if x, y := intParam(params, "toX"), intParam(params, "toY"); x != 0 && y != 0 {
		originX, originY = x, y
	}
	if dx, dy := intParam(params, "dx"), intParam(params, "dy"); dx != 0 || dy != 0 {
		originX, originY = inst.Rect.X0+dx, inst.Rect.Y0+dy
	}
	if originX == inst.Rect.X0 && originY == inst.Rect.Y0 {
		return 0, 0, 0, 0, fmt.Errorf("dragging needs a destination")
	}
	tx = max(8, min(screen.X1-8, gx+(originX-inst.Rect.X0)))
	ty = max(topMargin, min(screen.Y1-8, gy+(originY-inst.Rect.Y0)))
	plan.Params = params
	return gx, gy, tx, ty, nil
}

func buttonsCoverAll(buttons []Rect, header Rect) bool {
	if len(buttons) == 0 {
		return false
	}
	y0 := header.Y0 + header.H()/2
	for _, fx := range []float64{0.15, 0.3, 0.45, 0.6, 0.75} {
		x := header.X0 + int(fx*float64(header.W()))
		free := true
		for _, b := range buttons {
			if b.ContainsPoint(x, y0) {
				free = false
			}
		}
		if free {
			return false
		}
	}
	return true
}

// dragExpectation is where the window should be after the drag.
func (r *Runner) dragExpectation(res *Resolution, plan Plan, inst *Instance) *ExpectationState {
	gx, gy, tx, ty, err := r.dragGeometry(res, plan, inst)
	if err != nil {
		return nil
	}
	_ = gx
	_ = gy
	expected := inst.Rect
	expected.X0 += tx - gx
	expected.Y0 += ty - gy
	expected.X1 += tx - gx
	expected.Y1 += ty - gy
	if c, ok := r.s.graph.Get(CWindow); ok {
		return &ExpectationState{ConceptID: CWindow, ConceptName: c.Name, Relation: "at-rect", Rect: expected, MinMs: 200, MaxMs: 3500}
	}
	return &ExpectationState{ConceptID: CWindow, ConceptName: "window", Relation: "at-rect", Rect: expected, MinMs: 200, MaxMs: 3500}
}
