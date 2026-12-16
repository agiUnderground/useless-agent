package conceptspace

// seedVersion tags the seeded catalog in the store.
const seedVersion = 1

// Concept ids used across the engine.
const (
	CExist              = "exist"
	CPanel              = "desktop.panel"
	CPanelButton        = "desktop.panel-button"
	CLabel              = "desktop.label"
	CIcon               = "desktop.icon"
	CMenu               = "desktop.menu"
	CWindow             = "desktop.window"
	CApplicationsButton = "desktop.applications-button"
	CAbstractActClick   = "act.click"
	CCommonShape        = "env.common-shape"
)

type conceptOpt func(*Concept)

func prior(p float64) conceptOpt { return func(c *Concept) { c.Prior = p } }
func fpr(f float64) conceptOpt   { return func(c *Concept) { c.FalsePositive = f } }
func probes(ids ...string) conceptOpt {
	return func(c *Concept) { c.Probers = ids }
}
func aliases(list ...string) conceptOpt { return func(c *Concept) { c.Aliases = list } }
func salient() conceptOpt               { return func(c *Concept) { c.Salient = true } }
func taskable() conceptOpt              { return func(c *Concept) { c.Taskable = true } }
func assumed(p float64) conceptOpt      { return func(c *Concept) { c.Assumed = p } }
func hidden() conceptOpt                { return func(c *Concept) { c.Hidden = true } }
func attr(k string, v any) conceptOpt {
	return func(c *Concept) {
		if c.Attributes == nil {
			c.Attributes = map[string]any{}
		}
		c.Attributes[k] = v
	}
}

// SeedGraph builds the initial concept space: the fundamental concepts and
// the desktop concepts derived from them, all defined purely by relations
// and probabilities.
func SeedGraph() *Graph {
	g := NewGraph()
	add := func(id, name, desc, kind string, opts ...conceptOpt) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind}
		for _, o := range opts {
			o(c)
		}
		g.AddConcept(c)
	}
	e := g.AddEdge

	// ---- Fundamental concepts ------------------------------------------------
	add(CExist, "exist", "is present or can be found", KindRoot, prior(0.9), fpr(0.5))
	add("not-exist", "does not exist", "is absent", KindRoot, prior(0.5), fpr(0.5))
	add("physical", "physical", "has a material body", KindRoot, prior(0.5), fpr(0.5))
	add("not-physical", "not physical", "has no material body: information, software, ideas", KindRoot, prior(0.5), fpr(0.5))
	add("object", "object", "a distinct thing one can point to", KindAbstract, prior(0.6), fpr(0.5))
	add("something", "something", "an unspecified thing", KindMeta, prior(0.8), fpr(0.6))
	add("anything", "anything", "whatever thing, without restriction", KindMeta, prior(0.5), fpr(0.7))
	add("concept", "concept", "an idea referred to by a word, defined by its relations", KindAbstract, prior(0.9), fpr(0.6))
	add("information", "information", "that which describes or distinguishes", KindAbstract, prior(0.7), fpr(0.5))
	add("state", "state", "the condition of something at a moment", KindAbstract, prior(0.6), fpr(0.5))
	add("change", "change", "a difference between states at different moments", KindAbstract, prior(0.5), fpr(0.5))
	add("action", "action", "something done that causes change", KindAbstract, prior(0.5), fpr(0.5))
	add("time", "time", "the dimension in which change happens", KindRoot, prior(0.9), fpr(0.6))
	add("duration", "duration", "a span of time", KindTime, prior(0.7), fpr(0.5))
	add("time.short", "short time", "a span of 50 to 500 milliseconds", KindTime, prior(0.7), fpr(0.4))
	add("time.medium", "medium time", "a span of 0.5 to 3 seconds", KindTime, prior(0.6), fpr(0.4))
	add("time.long", "long time", "a span of 3 to 30 seconds", KindTime, prior(0.3), fpr(0.4))
	add("probability", "probability", "a measure of how likely something is", KindAbstract, prior(0.8), fpr(0.5))
	add("number", "number", "a quantity", KindAbstract, prior(0.7), fpr(0.5))
	add("digit", "digit", "a symbol used to write numbers", KindAbstract, prior(0.6), fpr(0.4))
	add("color", "color", "the visual quality of light reflected or emitted", KindAbstract, prior(0.9), fpr(0.6))

	e("not-exist", CExist, RelExcludes, 1.0, nil)
	e(CExist, "not-exist", RelExcludes, 1.0, nil)
	e("physical", CExist, RelRequires, 1.0, nil)
	e("not-physical", CExist, RelRequires, 1.0, nil)
	e("not-physical", "physical", RelExcludes, 1.0, nil)
	e("object", "something", RelIsA, 1.0, nil)
	e("object", CExist, RelRequires, 1.0, nil)
	e("something", CExist, RelRequires, 1.0, nil)
	e("anything", "something", RelIsA, 0.95, nil)
	e("concept", "not-physical", RelIsA, 1.0, nil)
	e("information", "not-physical", RelIsA, 1.0, nil)
	e("state", "information", RelIsA, 0.9, nil)
	e("state", "time", RelRequires, 0.95, nil)
	e("change", "not-physical", RelIsA, 1.0, nil)
	e("change", "time", RelRequires, 1.0, nil)
	e("change", "state", RelRequires, 0.9, nil)
	e("action", "something", RelIsA, 0.9, nil)
	e("action", "change", RelCauses, 0.95, nil)
	e("action", "time", RelRequires, 0.9, nil)
	e("probability", "number", RelIsA, 0.8, nil)
	e("number", "information", RelIsA, 0.9, nil)
	e("digit", "not-physical", RelIsA, 0.8, nil)
	e("digit", "number", RelRepresents, 0.95, nil)
	e("color", "information", RelIsA, 0.7, nil)
	e("duration", "time", RelIsA, 1.0, nil)
	e("time.short", "duration", RelIsA, 1.0, nil)
	e("time.medium", "duration", RelIsA, 1.0, nil)
	e("time.long", "duration", RelIsA, 1.0, nil)

	// ---- Geometric forms -----------------------------------------------------
	add("geo.form", "geometric form", "the shape of a region: how its boundary is arranged", KindGeo, prior(0.8), fpr(0.6))
	add("geo.dot", "dot", "a form with position but no extent", KindGeo, prior(0.6), fpr(0.5))
	add("geo.line", "line", "a form with length but no width", KindGeo, prior(0.7), fpr(0.5))
	add("geo.rectangle", "rectangle", "a form with four straight edges and four right angles", KindGeo, prior(0.8), fpr(0.6), probes("pixel.regions"))
	add("geo.square", "square", "a rectangle with four equal sides", KindGeo, prior(0.5), fpr(0.08), probes("pixel.regions"))
	add("geo.triangle", "triangle", "a form with three straight edges", KindGeo, prior(0.2), fpr(0.4))
	add("geo.ring", "ring", "a form bounded by a closed curved line", KindGeo, prior(0.3), fpr(0.4))
	for _, id := range []string{"geo.dot", "geo.line", "geo.rectangle", "geo.triangle", "geo.ring"} {
		e(id, "geo.form", RelIsA, 1.0, nil)
		e(id, "not-physical", RelIsA, 0.9, nil)
	}
	e("geo.square", "geo.rectangle", RelIsA, 1.0, nil)
	e("geo.line", "geo.dot", RelHasPart, 0.9, map[string]any{"note": "a line consists of points"})
	e("geo.rectangle", "geo.line", RelHasPart, 0.95, map[string]any{"count": 4, "note": "four edges"})
	e("geo.triangle", "geo.line", RelHasPart, 0.95, map[string]any{"count": 3})
	e("geo.ring", "geo.line", RelHasPart, 0.5, map[string]any{"note": "a closed curve"})

	// ---- Spatial relations ---------------------------------------------------
	for _, r := range []struct {
		id, name, desc string
		fpr            float64
	}{
		{"rel.inside", "inside", "within the bounds of", 0.6},
		{"rel.top", "top", "in the upper part of", 0.35},
		{"rel.bottom", "bottom", "in the lower part of", 0.35},
		{"rel.left", "left", "in the left part of", 0.35},
		{"rel.right", "right", "in the right part of", 0.35},
		{"rel.left-end", "left end", "at the far left of", 0.15},
		{"rel.right-end", "right end", "at the far right of", 0.15},
		{"rel.above", "above", "higher on the screen than", 0.3},
		{"rel.below", "below", "lower on the screen than", 0.3},
		{"rel.near", "near", "close to", 0.4},
	} {
		add(r.id, r.name, r.desc, KindRelation, prior(0.5), fpr(r.fpr), hidden())
	}

	// ---- Actions -------------------------------------------------------------
	add(CAbstractActClick, "click", "press and release the left mouse button", KindAction, prior(0.9), fpr(0.5), aliases("click", "press", "tap", "select", "choose", "hit", "push"))
	add("act.move", "move", "move the cursor", KindAction, prior(0.5), fpr(0.5), aliases("move", "hover", "point"))
	add("act.type", "type", "type text", KindAction, prior(0.5), fpr(0.5), aliases("type", "write", "enter", "input"))
	add("act.key", "key", "press a key", KindAction, prior(0.5), fpr(0.5), aliases("key", "hotkey", "shortcut"))
	add("act.wait", "wait", "do nothing for a while", KindAction, prior(0.5), fpr(0.5), aliases("wait"))
	for _, id := range []string{CAbstractActClick, "act.move", "act.type", "act.key", "act.wait"} {
		e(id, "action", RelIsA, 1.0, nil)
	}
	e(CAbstractActClick, "time.short", RelDuration, 0.9, map[string]any{"minMs": 50, "maxMs": 200})
	e("act.type", "time.medium", RelDuration, 0.6, map[string]any{"minMs": 200, "maxMs": 5000})
	e("act.wait", "duration", RelDuration, 0.9, nil)

	// ---- Computer and desktop ------------------------------------------------
	add("computer", "computer", "a physical machine that runs software", KindDesktop, prior(0.99), fpr(0.5), assumed(1.0))
	add("operating-system", "operating system", "software that manages a computer", KindDesktop, prior(0.95), fpr(0.3), assumed(0.99))
	add("linux", "Linux", "an operating system", KindDesktop, prior(0.8), fpr(0.2), assumed(0.95), aliases("linux"), taskable())
	add("display", "display", "the screen that shows images", KindDesktop, prior(0.99), fpr(0.5), assumed(1.0))
	add("pixel", "pixel", "the smallest element of a digital image", KindDesktop, prior(0.95), fpr(0.6), assumed(1.0))
	add("image", "image", "pixels arranged in a pattern", KindDesktop, prior(0.9), fpr(0.4), assumed(0.99))
	add("desktop-environment", "desktop environment", "the software that draws a desktop: windows, panels, icons", KindDesktop, prior(0.9), fpr(0.3), assumed(0.98))
	add("xfce", "Xfce", "a desktop environment", KindDesktop, prior(0.5), fpr(0.2))
	add("desktop", "desktop", "the background of the screen", KindDesktop, prior(0.9), fpr(0.4))
	add("desktop.cursor", "cursor", "the pointer moved by the mouse", KindDesktop, prior(0.95), fpr(0.2), probes("x.cursor"), aliases("cursor", "mouse pointer", "pointer"), salient(), taskable())
	add(CPanel, "panel", "a long strip at a screen edge that holds buttons", KindDesktop, prior(0.8), fpr(0.15), probes("pixel.panel", "pixel.regions"), attr("area", true), salient())
	add("desktop.dock", "dock", "a short panel, usually at the bottom", KindDesktop, prior(0.5), fpr(0.2), aliases("dock"), taskable())
	add("desktop.button", "button", "a rectangle that reacts to a click", KindDesktop, prior(0.5), fpr(0.3), aliases("button"), taskable())
	add(CPanelButton, "panel button", "a button inside a panel", KindDesktop, prior(0.6), fpr(0.25), probes("pixel.panel-items"), aliases("panel button"), salient(), taskable())
	add(CLabel, "text", "a run of glyph-like pixel clusters: text (which word is a learned pixel pattern)", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.text"), salient())
	add(CIcon, "icon", "a small picture that stands for something: a program, a file, a folder", KindDesktop, prior(0.6), fpr(0.15), probes("pixel.icon", "pixel.desktop-icon"), aliases("icon", "desktop icon"), salient(), taskable())
	add(CMenu, "menu", "a list of choices that pops up on the screen", KindDesktop, prior(0.2), fpr(0.05), probes("pixel.menu", "pixel.popup"), aliases("menu"), attr("area", true), salient(), taskable())
	add(CWindow, "window", "a framed area that shows an application", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.regions", "pixel.frame"), aliases("window"), attr("area", true), salient(), taskable())
	add("desktop.window-header", "header", "the strip at the top of a window with its title and buttons", KindDesktop, prior(0.8), fpr(0.3), probes("pixel.header"), salient())
	add("desktop.window-button", "window button", "a button of a window: in its header, or in the body of a dialog", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.header-buttons", "pixel.buttons"), salient())
	add("desktop.window-button.close", "close button", "closes the window", KindDesktop, prior(0.8), fpr(0.1))
	add("desktop.window-button.maximize", "maximize button", "makes the window fill the screen", KindDesktop, prior(0.7), fpr(0.1))
	add("desktop.window-button.minimize", "minimize button", "hides the window", KindDesktop, prior(0.7), fpr(0.1))
	add(CApplicationsButton, "applications button", "the button that opens the applications menu", KindDesktop, prior(0.35), fpr(0.03), probes("pixel.prototype"),
		aliases("applications button", "applications menu", "applications", "app menu", "apps button", "whisker menu", "start menu", "menu button"),
		salient(), taskable())

	e("operating-system", "computer", RelRequires, 1.0, nil)
	e("linux", "operating-system", RelIsA, 1.0, nil)
	e("linux", "computer", RelRequires, 1.0, nil)
	e("pixel", "not-physical", RelIsA, 0.7, nil)
	e("pixel", "color", RelHasColor, 0.95, nil)
	e("image", "not-physical", RelIsA, 1.0, nil)
	e("image", "pixel", RelHasPart, 1.0, map[string]any{"hard": true})
	e("image", "display", RelRequires, 0.95, nil)
	e("desktop-environment", "not-physical", RelIsA, 1.0, nil)
	e("desktop-environment", "operating-system", RelRequires, 0.98, nil)
	e("desktop-environment", "display", RelRequires, 0.98, nil)
	e("desktop-environment", "image", RelRequires, 0.95, nil)
	e("xfce", "desktop-environment", RelIsA, 1.0, nil)
	e("xfce", "linux", RelRequires, 0.95, nil)
	e("desktop", "image", RelIsA, 0.9, nil)
	e("desktop", "display", RelRequires, 0.95, nil)
	e("desktop-environment", "desktop", RelHasPart, 0.9, nil)
	e("desktop-environment", CPanel, RelHasPart, 0.85, nil)
	e("desktop-environment", "desktop.cursor", RelHasPart, 0.95, nil)
	e("desktop-environment", CIcon, RelHasPart, 0.7, nil)
	e("desktop.cursor", "image", RelIsA, 0.8, nil)
	e("desktop.cursor", "display", RelRequires, 0.95, nil)

	e(CPanel, "not-physical", RelIsA, 1.0, nil)
	e(CPanel, "desktop-environment", RelRequires, 0.98, map[string]any{"hard": true})
	e(CPanel, "image", RelRequires, 0.95, nil)
	e(CPanel, "geo.rectangle", RelHasShape, 0.97, map[string]any{"hard": true, "attr": "shape", "value": "rectangle"})
	e("desktop.dock", CPanel, RelIsA, 0.95, nil)
	e("desktop.dock", "rel.bottom", RelLocated, 0.8, map[string]any{"of": "display"})
	e(CPanel, "rel.top", RelLocated, 0.6, map[string]any{"of": "display"})

	e("desktop.button", "not-physical", RelIsA, 1.0, nil)
	e("desktop.button", "geo.rectangle", RelRequires, 0.98, map[string]any{"hard": true, "attr": "shape", "value": "rectangle"})
	e("desktop.button", "desktop-environment", RelRequires, 0.9, nil)
	e("desktop.button", CIcon, RelHasPart, 0.6, nil)
	e("desktop.button", CLabel, RelHasPart, 0.6, nil)
	e("desktop.button", CAbstractActClick, RelAffords, 0.99, nil)
	e(CPanelButton, "desktop.button", RelIsA, 0.95, nil)
	e(CPanelButton, CPanel, RelRequires, 1.0, map[string]any{"hard": true})
	e(CPanelButton, "rel.inside", RelLocated, 1.0, map[string]any{"of": CPanel})

	e(CLabel, "information", RelIsA, 0.9, nil)
	e(CLabel, "image", RelRequires, 0.95, nil)
	e(CIcon, "image", RelIsA, 0.9, nil)
	e(CIcon, "desktop-environment", RelRequires, 0.8, nil)

	e(CMenu, "not-physical", RelIsA, 1.0, nil)
	e(CMenu, "geo.rectangle", RelRequires, 0.95, map[string]any{"hard": true, "attr": "shape", "value": "rectangle"})
	e(CMenu, "desktop-environment", RelRequires, 0.9, nil)
	e(CMenu, CAbstractActClick, RelAffords, 0.9, nil)
	e(CMenu, "time.medium", RelDuration, 0.8, map[string]any{"minMs": 200, "maxMs": 3000})

	e(CWindow, "not-physical", RelIsA, 1.0, nil)
	e(CWindow, "desktop-environment", RelRequires, 0.95, map[string]any{"hard": true})
	e(CWindow, "linux", RelRequires, 0.6, nil)
	e(CWindow, "computer", RelRequires, 0.99, nil)
	e(CWindow, "image", RelRequires, 0.9, map[string]any{"note": "pixels organized in a pattern"})
	e(CWindow, "geo.rectangle", RelHasShape, 0.9, map[string]any{"attr": "shape", "value": "rectangle"})
	e(CWindow, "geo.square", RelHasShape, 0.07, map[string]any{"attr": "shape", "value": "square"})
	// Many windows and dialogs have no header of their own.
	e(CWindow, "desktop.window-header", RelHasPart, 0.6, nil)
	e("desktop.window-header", "not-physical", RelIsA, 1.0, nil)
	e("desktop.window-header", "geo.rectangle", RelRequires, 0.9, nil)
	e("desktop.window-header", "rel.top", RelLocated, 0.95, map[string]any{"of": CWindow})
	e("desktop.window-header", "desktop.window-button", RelHasPart, 0.9, map[string]any{"count": 3, "countProb": 0.6})
	e("desktop.window-header", CLabel, RelHasPart, 0.8, nil)
	e("desktop.window-button", "desktop.button", RelIsA, 0.95, nil)
	e("desktop.window-button", "rel.inside", RelLocated, 1.0, map[string]any{"of": "desktop.window-header"})
	e("desktop.window-button", "rel.right", RelLocated, 0.9, map[string]any{"of": "desktop.window-header"})
	for _, id := range []string{"desktop.window-button.close", "desktop.window-button.maximize", "desktop.window-button.minimize"} {
		e(id, "desktop.window-button", RelIsA, 0.95, nil)
		e(id, CAbstractActClick, RelAffords, 1.0, nil)
	}
	e("desktop.window-button.close", "rel.right-end", RelLocated, 0.9, map[string]any{"of": "desktop.window-header"})
	e("desktop.window-button.maximize", "rel.right", RelLocated, 0.8, map[string]any{"of": "desktop.window-header"})
	e("desktop.window-button.minimize", "rel.right", RelLocated, 0.7, map[string]any{"of": "desktop.window-header"})

	e(CApplicationsButton, CPanelButton, RelIsA, 0.98, nil)
	e(CApplicationsButton, CLabel, RelRequires, 0.7, map[string]any{"optional": true, "where": map[string]any{"glyphs": 5}})
	e(CApplicationsButton, CIcon, RelHasPart, 0.6, map[string]any{"optional": true})
	e(CApplicationsButton, "rel.left-end", RelLocated, 0.8, map[string]any{"of": CPanel})
	e(CApplicationsButton, CMenu, RelExpect, 0.9, map[string]any{"after": []string{CAbstractActClick, "act.open"}, "minMs": 150, "maxMs": 4000, "spatial": "rel.below"})
	e(CApplicationsButton, "act.open", RelAffords, 0.95, nil)

	// ---- Environment beliefs (fluid) ----------------------------------------
	add(CCommonShape, "most common shape", "the geometric form most often seen on this desktop; learned from observation", KindEnv, prior(0.5), fpr(0.5), hidden())
	e(CCommonShape, "geo.rectangle", RelIs, 0.85, nil)
	e(CCommonShape, "geo.square", RelIs, 0.1, nil)
	e(CCommonShape, "geo.ring", RelIs, 0.05, nil)
	add("env.panel-position", "usual panel position", "where panels are on this desktop; learned from observation", KindEnv, prior(0.5), fpr(0.5), hidden())
	for _, pos := range []string{"top", "bottom", "left", "right"} {
		e("env.panel-position", "rel."+pos, RelIs, map[string]float64{"top": 0.8, "bottom": 0.4, "left": 0.05, "right": 0.05}[pos], nil)
	}
	seedDesktopWorld(g)
	return g
}

// seedDesktopWorld extends the concept space with everything a Linux desktop
// is made of: programs and processes, the programs a desktop has, icons and
// launchers, menus and context menus, window structure, the mouse and
// coordinates, the actions the engine can perform, states, colors and the
// background. Goals are actions; a goal is reached through `means` edges
// (which primitive action achieves it, for which kind of target), never
// through code specific to a concept.
func seedDesktopWorld(g *Graph) {
	add := func(id, name, desc, kind string, opts ...conceptOpt) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind}
		for _, o := range opts {
			o(c)
		}
		g.AddConcept(c)
	}
	e := g.AddEdge

	// ---- States: what goals want concepts to be in --------------------------
	states := []struct{ id, name, desc string }{
		{"state.running", "running", "a program being executed"}, {"state.stopped", "stopped", "not running"},
		{"state.visible", "visible", "shown on the screen"}, {"state.hidden", "hidden", "not shown but still there"},
		{"state.minimized", "minimized", "a window hidden from the screen, shown only as a button"},
		{"state.maximized", "maximized", "a window filling the screen"}, {"state.open", "open", "shown and waiting for input"},
		{"state.closed", "closed", "no longer shown"}, {"state.focused", "focused", "receiving keyboard input"},
		{"state.selected", "selected", "marked for the next action"}, {"state.hovered", "hovered", "under the cursor"},
		{"state.pressed", "pressed", "held down by a mouse button"},
	}
	for _, st := range states {
		add(st.id, st.name, st.desc, KindAbstract, hidden(), aliases(st.name))
		e(st.id, "state", RelIsA, 0.95, nil)
	}

	// ---- Actions: goals and primitives -----------------------------------------
	add("act.open", "open", "make something start to exist on screen or run", KindAction, aliases("open", "launch", "start", "run", "show", "display"))
	add("act.close", "close", "make something stop being shown", KindAction, aliases("close", "dismiss", "hide", "cancel"))
	add("act.minimize", "minimize", "hide a window but keep its program running", KindAction, aliases("minimize"))
	add("act.maximize", "maximize", "make a window fill the screen", KindAction, aliases("maximize"))
	add("act.right-click", "right click", "press and release the right mouse button", KindAction, aliases("right click", "right-click", "context"))
	add("act.double-click", "double click", "click twice quickly", KindAction, aliases("double click", "double-click"))
	add("act.drag", "drag", "press, move and release to carry something to a new place", KindAction, aliases("drag", "drop", "reposition"))
	add("act.scroll", "scroll", "turn the mouse wheel to see more", KindAction, aliases("scroll", "swipe"))
	add("act.set", "set", "put something into a state, or give it a property value (a color, a size…)", KindAction, aliases("set", "change", "make", "turn"))
	for _, id := range []string{"act.open", "act.close", "act.minimize", "act.maximize", "act.right-click", "act.double-click", "act.drag", "act.scroll", "act.set"} {
		e(id, "action", RelIsA, 1.0, nil)
	}
	e("act.set", "change", RelCauses, 0.95, nil)
	e("act.open", "state.open", RelCauses, 0.95, nil)
	e("act.close", "state.closed", RelCauses, 0.95, nil)
	e("act.minimize", "state.minimized", RelCauses, 0.95, nil)
	e("act.maximize", "state.maximized", RelCauses, 0.95, nil)
	e("act.click", "state.pressed", RelCauses, 0.9, nil)
	e("act.right-click", "change", RelCauses, 0.9, nil)
	e("act.drag", "change", RelCauses, 0.95, nil)
	e("act.scroll", "change", RelCauses, 0.95, nil)
	e("act.drag", "time", RelRequires, 1.0, nil)
	e("act.double-click", "time.short", RelDuration, 0.9, map[string]any{"minMs": 50, "maxMs": 300})
	e("act.right-click", "time.short", RelDuration, 0.9, map[string]any{"minMs": 50, "maxMs": 300})
	e("act.open", "time.medium", RelDuration, 0.8, map[string]any{"minMs": 100, "maxMs": 4000})
	e("act.close", "time.short", RelDuration, 0.8, map[string]any{"minMs": 50, "maxMs": 1500})

	// How goals are reached. Scope limits a method to targets that are a kind
	// of the scope concept; methods without a scope are generic. The engine
	// tries the most probable method first and falls back to the next one.
	e("act.open", "act.click", RelMeans, 0.85, nil)
	e("act.open", "act.double-click", RelMeans, 0.6, map[string]any{"scope": "desktop.icon"})
	e("act.close", "act.key", RelMeans, 0.9, map[string]any{"scope": "desktop.menu", "key": "esc"})
	e("act.close", "act.click", RelMeans, 0.5, map[string]any{"scope": "desktop.menu", "where": "outside"})
	e("act.close", "act.click", RelMeans, 0.8, map[string]any{"scope": "desktop.window", "target": "desktop.window-button.close"})
	e("act.close", "act.key", RelMeans, 0.6, map[string]any{"scope": "desktop.window", "key": "alt+f4"})
	e("act.minimize", "act.click", RelMeans, 0.8, map[string]any{"scope": "desktop.window", "target": "desktop.window-button.minimize"})
	e("act.maximize", "act.click", RelMeans, 0.8, map[string]any{"scope": "desktop.window", "target": "desktop.window-button.maximize"})
	e("act.move", "act.move", RelMeans, 0.9, nil)
	e("act.type", "act.type", RelMeans, 0.9, nil)

	// ---- Mouse, coordinates, cursor ------------------------------------------
	add("mouse", "mouse", "a physical device that moves the cursor; it has buttons and a wheel", KindDesktop, aliases("mouse", "mice"))
	add("mouse.button", "mouse button", "a button of the mouse that can be pressed", KindDesktop, hidden())
	add("mouse.button.left", "left mouse button", "the mouse button used to click", KindDesktop, hidden())
	add("mouse.button.right", "right mouse button", "the mouse button used for context menus", KindDesktop, hidden())
	add("mouse.wheel", "mouse wheel", "the wheel between the mouse buttons, used to scroll", KindDesktop, hidden())
	add("coordinate", "coordinate", "a pair of numbers (x, y) naming a point of the screen", KindAbstract, aliases("coordinate", "coordinates", "position"))
	add("screen-point", "screen point", "a place on the display, named by a coordinate", KindDesktop, hidden())
	e("mouse", "physical", RelIsA, 1.0, nil)
	e("mouse", "object", RelIsA, 1.0, nil)
	e("mouse.button", "physical", RelIsA, 1.0, nil)
	e("mouse", "mouse.button", RelHasPart, 0.95, map[string]any{"hard": true})
	e("mouse", "mouse.wheel", RelHasPart, 0.7, nil)
	for _, id := range []string{"mouse.button.left", "mouse.button.right"} {
		e(id, "mouse.button", RelIsA, 0.95, nil)
	}
	e("mouse.wheel", "physical", RelIsA, 1.0, nil)
	e("mouse", "desktop.cursor", RelCauses, 0.98, map[string]any{"note": "moving the mouse moves the cursor"})
	e("act.click", "mouse.button.left", RelUses, 0.95, nil)
	e("act.double-click", "mouse.button.left", RelUses, 0.95, nil)
	e("act.right-click", "mouse.button.right", RelUses, 0.95, nil)
	e("act.scroll", "mouse.wheel", RelUses, 0.8, nil)
	e("act.drag", "mouse.button.left", RelUses, 0.95, nil)
	e("act.move", "mouse", RelUses, 0.9, nil)
	e("coordinate", "information", RelIsA, 0.9, nil)
	e("coordinate", "number", RelHasPart, 1.0, map[string]any{"count": 2, "note": "x and y"})
	e("screen-point", "coordinate", RelHasCoordinate, 1.0, nil)
	e("screen-point", "rel.inside", RelLocated, 1.0, map[string]any{"of": "display"})
	for _, id := range []string{"desktop.cursor", "desktop.icon", "desktop.window", "desktop.menu", "desktop.button", "geo.dot"} {
		e(id, "coordinate", RelHasCoordinate, 0.95, nil)
	}
	e("desktop.cursor", "state.hovered", RelCauses, 0.9, map[string]any{"note": "what is under the cursor is hovered"})

	// ---- Programs and processes ------------------------------------------------
	add("program", "program", "software that does something for the user; it has to be started to run", KindSoftware,
		aliases("program", "application", "app", "software"), taskable())
	add("process", "process", "a program being executed by the operating system", KindSoftware, aliases("process"), taskable())
	e("program", "not-physical", RelIsA, 1.0, nil)
	e("program", "information", RelIsA, 0.8, nil)
	e("program", "operating-system", RelRequires, 1.0, map[string]any{"hard": true})
	e("program", "act.open", RelAffords, 0.95, nil)
	e("program", "act.close", RelAffords, 0.9, nil)
	e("program", "state.running", RelHasState, 0.5, nil)
	e("program", "state.stopped", RelHasState, 0.5, nil)
	e("program", "process", RelHasPart, 0.5, map[string]any{"note": "only while it is running"})
	e("program", "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.open"}, "minMs": 300, "maxMs": 8000})
	// A program has a window only while it is running; an icon that stands
	// for it must not be penalized for the window being absent.
	e("program", "desktop.window", RelHasPart, 0.5, map[string]any{"optional": true, "note": "only while it is running"})
	e("process", "not-physical", RelIsA, 1.0, nil)
	e("process", "program", RelRequires, 1.0, map[string]any{"hard": true})
	e("process", "operating-system", RelRequires, 1.0, map[string]any{"hard": true})
	e("process", "time", RelRequires, 0.9, nil)
	e("process", "state.running", RelHasState, 1.0, nil)
	// A program is started by opening it: clicking an icon or launcher that
	// stands for it, or typing its command in a terminal.
	// Opening a program that is not on screen: act on something that
	// represents it. Which icon or launcher represents this particular
	// program is knowledge about the environment (learned or taught as pixel
	// patterns); the engine never guesses.
	e("act.open", "act.click", RelMeans, 0.6, map[string]any{"scope": "program", "target": "desktop.launcher", "requires": "desktop.launcher"})
	e("act.open", "act.double-click", RelMeans, 0.55, map[string]any{"scope": "program", "target": "desktop.icon", "requires": "desktop.icon"})
	e("act.open", "act.click", RelMeans, 0.4, map[string]any{"scope": "program", "target": "desktop.icon", "requires": "desktop.icon"})
	e("act.open", "act.type", RelMeans, 0.4, map[string]any{"scope": "program", "target": "desktop.terminal", "requires": "desktop.terminal", "command": true, "note": "run its command in a terminal"})
	e("act.close", "act.click", RelMeans, 0.6, map[string]any{"scope": "program", "target": "desktop.window-button.close"})
	e("act.close", "act.key", RelMeans, 0.35, map[string]any{"scope": "program", "key": "ctrl+q"})
	e("act.minimize", "act.click", RelMeans, 0.5, map[string]any{"scope": "program", "target": "desktop.window-button.minimize"})
	e("act.maximize", "act.click", RelMeans, 0.5, map[string]any{"scope": "program", "target": "desktop.window-button.maximize"})

	add("desktop.file-manager", "file manager", "a program that shows files and folders", KindSoftware, aliases("file manager", "files", "file browser"), taskable(), probes("pixel.prototype"))
	add("desktop.terminal", "terminal", "a program in which you type commands to the operating system", KindSoftware, aliases("terminal", "console", "command line", "shell"), taskable(), probes("pixel.prototype"))
	add("desktop.web-browser", "web browser", "a program that shows web pages", KindSoftware, aliases("browser", "web browser", "firefox", "internet"), taskable(), probes("pixel.prototype"))
	add("desktop.text-editor", "text editor", "a program to write and change text files", KindSoftware, aliases("text editor", "editor", "notepad"), taskable(), probes("pixel.prototype"))
	for _, id := range []string{"desktop.file-manager", "desktop.terminal", "desktop.web-browser", "desktop.text-editor"} {
		e(id, "program", RelIsA, 0.95, nil)
		e(id, "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.open"}, "minMs": 300, "maxMs": 8000})
	}
	// What programs show: naming a thing names the program that shows it.
	add("file", "file", "a named piece of information stored on a computer", KindSoftware, aliases("file", "document"), taskable())
	add("folder", "folder", "a container for files and other folders", KindSoftware, aliases("folder", "directory", "home"), taskable())
	add("web-page", "web page", "a page of a website shown by a browser", KindSoftware, aliases("web page", "website", "web site", "site", "page", "url", "internet"), taskable())
	add("command", "command", "a line of text that tells the operating system to run a program", KindSoftware, aliases("command"), taskable())
	e("file", "information", RelIsA, 0.9, nil)
	e("folder", "not-physical", RelIsA, 0.8, nil)
	e("folder", "file", RelHasPart, 0.9, map[string]any{"count": -1, "note": "a folder holds files and folders"})
	e("web-page", "information", RelIsA, 0.9, nil)
	e("command", "information", RelIsA, 0.9, nil)
	e("desktop.file-manager", "file", RelShows, 0.95, nil)
	e("desktop.file-manager", "folder", RelShows, 0.95, nil)
	e("desktop.web-browser", "web-page", RelShows, 0.95, nil)
	e("desktop.terminal", "command", RelShows, 0.9, nil)
	e("desktop.text-editor", "file", RelShows, 0.7, nil)
	// A program's icon stands for the things it shows too.
	e("desktop.icon", "folder", RelRepresents, 0.5, nil)
	add("desktop.text-area", "text area", "a region filled with lines of text", KindDesktop, attr("area", true))
	e("desktop.text-area", "image", RelIsA, 0.9, nil)
	e("desktop.text-area", "desktop.label", RelHasPart, 0.9, map[string]any{"count": -1, "note": "many lines"})
	e("desktop.terminal", "desktop.text-area", RelHasPart, 0.8, map[string]any{"optional": true})
	e("desktop.terminal", "act.type", RelAffords, 0.9, nil)
	e("desktop.terminal", "act.open", RelAffords, 0.95, nil)
	add("desktop.text-field", "text field", "a box you type text into", KindDesktop, aliases("text field", "input", "search box", "search field", "search bar"), taskable())
	e("desktop.text-field", "not-physical", RelIsA, 1.0, nil)
	e("desktop.text-field", "geo.rectangle", RelRequires, 0.9, map[string]any{"optional": true})
	e("desktop.text-field", "act.type", RelAffords, 0.95, nil)
	e("desktop.text-field", "act.click", RelAffords, 0.9, nil)

	// ---- Icons and launchers ----------------------------------------------------
	e("desktop.icon", "desktop.label", RelHasPart, 0.9, map[string]any{"optional": true, "note": "an icon usually has its name under it"})
	e("desktop.icon", "rel.inside", RelLocated, 0.6, map[string]any{"of": "desktop", "optional": true})
	for _, id := range []string{"desktop.icon", "desktop.launcher"} {
		e(id, "act.click", RelAffords, 0.9, nil)
		e(id, "act.double-click", RelAffords, 0.8, nil)
		e(id, "act.right-click", RelAffords, 0.9, nil)
		e(id, "act.open", RelAffords, 0.9, nil)
		e(id, "desktop.window", RelExpect, 0.6, map[string]any{"after": []string{"act.open", "act.double-click"}, "minMs": 300, "maxMs": 8000})
		e(id, "desktop.context-menu", RelExpect, 0.7, map[string]any{"after": []string{"act.right-click"}, "minMs": 100, "maxMs": 1500, "spatial": "rel.near"})
	}
	add("desktop.launcher", "launcher", "a panel or dock item that starts a program", KindDesktop, aliases("launcher", "dock item"), taskable(), salient())
	e("desktop.launcher", "desktop.panel-button", RelIsA, 0.95, nil)
	e("desktop.launcher", "desktop.icon", RelIsA, 0.7, nil)
	e("desktop.launcher", "program", RelRepresents, 0.9, nil)
	// A launcher is a panel button: it rarely has a name under it, unlike an
	// icon lying on the desktop.
	e("desktop.launcher", "desktop.label", RelHasPart, 0.1, map[string]any{"optional": true})
	// What tells a launcher from other panel items (a clock, a tray): it shows an icon.
	e("desktop.launcher", "desktop.icon", RelHasPart, 0.95, map[string]any{"optional": true})
	e("desktop.launcher", "rel.inside", RelLocated, 0.5, map[string]any{"of": "desktop.dock", "optional": true})
	e("desktop.icon", "program", RelRepresents, 0.5, nil)
	e("desktop.dock", "desktop.launcher", RelHasPart, 0.8, map[string]any{"optional": true})

	// A context menu is what a right click produces, wherever it is done:
	// the desktop, a panel, a window's content, an icon.
	e("desktop", "act.right-click", RelAffords, 0.8, nil)
	for _, c := range []struct {
		from string
		p    float64
	}{{"desktop", 0.7}, {"desktop.panel", 0.5}, {"desktop.window-content", 0.6}} {
		e(c.from, "desktop.context-menu", RelExpect, c.p, map[string]any{"after": []string{"act.right-click"}, "minMs": 100, "maxMs": 1500, "spatial": "rel.near"})
	}

	// ---- Menus: dropdowns and context menus ----------------------------------
	e("desktop.menu", "act.close", RelAffords, 0.95, nil)
	e("desktop.menu", "desktop.label", RelHasPart, 0.8, map[string]any{"optional": true, "count": -1, "note": "the menu entries"})
	e("desktop.menu", "desktop.icon", RelHasPart, 0.5, map[string]any{"optional": true})
	e("desktop.menu", "state.open", RelHasState, 0.5, nil)
	e("desktop.menu", "not-exist", RelExpect, 0.9, map[string]any{"after": []string{"act.close"}, "minMs": 100, "maxMs": 1500, "gone": true})
	add("desktop.context-menu", "context menu", "a menu that appears where you right-click, offering actions for that spot", KindDesktop,
		aliases("context menu", "right click menu", "right-click menu", "popup menu"), taskable())
	e("desktop.context-menu", "desktop.menu", RelIsA, 0.95, nil)
	e("desktop.context-menu", "not-exist", RelExpect, 0.9, map[string]any{"after": []string{"act.close"}, "minMs": 100, "maxMs": 1500, "gone": true})
	add("desktop.dropdown", "dropdown", "a menu that opens from a button or a field", KindDesktop, aliases("dropdown", "dropdown menu", "combo box"), taskable())
	e("desktop.dropdown", "desktop.menu", RelIsA, 0.95, nil)
	for _, id := range []string{"desktop.menu", "desktop.context-menu", "desktop.dropdown"} {
		e(id, "background", RelHasPart, 0.8, map[string]any{"optional": true})
		e(id, "color.white", RelHasColor, 0.6, map[string]any{"optional": true})
		e(id, "color.grey", RelHasColor, 0.2, map[string]any{"optional": true})
	}

	// ---- Windows: their structure ---------------------------------------------
	add("desktop.window-content", "window content", "the area of a window below its header, where the program shows things", KindDesktop, hidden(), attr("area", true))
	add("desktop.window-title", "window title", "the text in a window header that names the window or its program", KindDesktop, hidden())
	add("desktop.window-border", "window border", "the frame around a window", KindDesktop, hidden())
	add("desktop.dialog", "dialog", "a small window that asks something or reports something", KindDesktop, aliases("dialog", "dialog box", "popup"), taskable())
	e("desktop.window-content", "image", RelIsA, 0.95, nil)
	e("desktop.window", "desktop.window-content", RelHasPart, 0.95, map[string]any{"optional": true})
	e("desktop.window-content", "rel.below", RelLocated, 0.9, map[string]any{"of": "desktop.window-header", "optional": true})
	e("desktop.window-title", "desktop.label", RelIsA, 0.95, nil)
	e("desktop.window-header", "desktop.window-title", RelHasPart, 0.9, map[string]any{"optional": true})
	e("desktop.window-title", "rel.left", RelLocated, 0.8, map[string]any{"of": "desktop.window-header", "optional": true})
	e("desktop.window-border", "not-physical", RelIsA, 1.0, nil)
	e("desktop.window-border", "geo.rectangle", RelHasShape, 0.9, nil)
	e("desktop.window", "desktop.window-border", RelHasPart, 0.7, map[string]any{"optional": true})
	e("desktop.dialog", "desktop.window", RelIsA, 0.9, nil)
	for _, id := range []string{"desktop.window", "desktop.dialog"} {
		e(id, "act.close", RelAffords, 0.9, nil)
		e(id, "act.minimize", RelAffords, 0.7, nil)
		e(id, "act.maximize", RelAffords, 0.7, nil)
		e(id, "act.click", RelAffords, 0.9, nil)
		e(id, "state.visible", RelHasState, 0.9, nil)
		e(id, "state.minimized", RelHasState, 0.1, nil)
		e(id, "state.maximized", RelHasState, 0.2, nil)
		e(id, "state.focused", RelHasState, 0.3, nil)
		e(id, "not-exist", RelExpect, 0.9, map[string]any{"after": []string{"act.close"}, "minMs": 100, "maxMs": 2500, "gone": true})
		e(id, "change", RelExpect, 0.8, map[string]any{"after": []string{"act.minimize", "act.maximize"}, "minMs": 100, "maxMs": 2500})
		e(id, "background", RelHasPart, 0.8, map[string]any{"optional": true})
		e(id, "color.white", RelHasColor, 0.6, map[string]any{"optional": true})
		e(id, "color.black", RelHasColor, 0.25, map[string]any{"optional": true})
	}
	e("desktop.window-header", "color.grey", RelHasColor, 0.4, map[string]any{"optional": true})
	e("desktop.window-header", "color.black", RelHasColor, 0.3, map[string]any{"optional": true})
	e("desktop.window-header", "color.white", RelHasColor, 0.3, map[string]any{"optional": true})
	e("desktop.window-button", "act.close", RelAffords, 0.9, nil)
	for id, aliases := range map[string][]string{
		"desktop.window-button.close":    {"close button", "x button"},
		"desktop.window-button.maximize": {"maximize button", "square button"},
		"desktop.window-button.minimize": {"minimize button", "minus button"},
	} {
		if c, ok := g.Get(id); ok {
			c.Aliases = append(c.Aliases, aliases...)
			c.Taskable = true
		}
	}

	// ---- Colors and background ---------------------------------------------------
	colors := []struct {
		id, name, desc, rgb string
	}{
		{"color.black", "black", "the darkest color, no light", "#000000"}, {"color.white", "white", "the lightest color, all light", "#ffffff"},
		{"color.grey", "grey", "between black and white", "#808080"}, {"color.light-grey", "light grey", "a grey close to white", "#d0d0d0"},
		{"color.dark-grey", "dark grey", "a grey close to black", "#404040"}, {"color.red", "red", "the color of blood and stop signs", "#e02020"},
		{"color.green", "green", "the color of plants and go", "#20a020"}, {"color.blue", "blue", "the color of the sky and links", "#2060e0"},
		{"color.yellow", "yellow", "the color of the sun and warnings", "#f0e000"}, {"color.orange", "orange", "between yellow and red", "#f08020"},
		{"color.purple", "purple", "between red and blue", "#8020c0"}, {"color.brown", "brown", "the color of wood and earth", "#805020"},
	}
	for _, c := range colors {
		add(c.id, c.name, c.desc, KindColor, attr("rgb", c.rgb), aliases(c.name))
		e(c.id, "color", RelIsA, 1.0, nil)
	}
	add("background", "background", "what is behind everything else on a surface", KindDesktop, aliases("background"), taskable())
	e("background", "image", RelIsA, 0.9, nil)
	e("desktop", "background", RelIsA, 0.95, nil)
	// The background can be given a color; changing it is done through the
	// desktop's settings, a way the concept space does not know yet.
	for _, c := range []struct {
		to string
		p  float64
	}{{"color.black", 0.5}, {"color.blue", 0.2}, {"color.orange", 0.05}} {
		e("background", c.to, RelHasColor, c.p, map[string]any{"optional": true, "settable": true})
	}
	add("desktop.wallpaper", "wallpaper", "the picture shown as the background of the desktop", KindDesktop, aliases("wallpaper", "desktop background"), taskable())
	e("desktop.wallpaper", "image", RelIsA, 1.0, nil)
	e("desktop.wallpaper", "background", RelIsA, 0.9, nil)
	e("desktop", "desktop.wallpaper", RelHasPart, 0.6, map[string]any{"optional": true})
	for _, c := range []struct {
		to string
		p  float64
	}{
		{"color.black", 0.35}, {"color.blue", 0.2}, {"color.green", 0.1},
	} {
		e("desktop", c.to, RelHasColor, c.p, map[string]any{"optional": true})
	}
	for _, c := range []struct {
		to string
		p  float64
	}{
		{"color.grey", 0.5}, {"color.black", 0.25}, {"color.light-grey", 0.15}, {"color.white", 0.1},
	} {
		e("desktop.panel", c.to, RelHasColor, c.p, map[string]any{"optional": true})
	}
	for _, c := range []struct {
		to string
		p  float64
	}{
		{"color.black", 0.5}, {"color.white", 0.4}, {"color.dark-grey", 0.3},
	} {
		e("desktop.label", c.to, RelHasColor, c.p, map[string]any{"optional": true})
	}
	e("desktop.button", "color.light-grey", RelHasColor, 0.5, map[string]any{"optional": true})
	e("desktop.button", "color.grey", RelHasColor, 0.3, map[string]any{"optional": true})
	// Everything on screen has a color; the regions probers report it.
	for _, id := range []string{"desktop.panel", "desktop.window", "desktop.window-header", "desktop.menu", "desktop.button"} {
		e(id, "color", RelHasColor, 0.98, nil)
	}
}
