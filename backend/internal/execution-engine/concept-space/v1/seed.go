package conceptspace

import "strings"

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

// passive: recognized on screen (a menu entry read by name), never the object of a request.
func passive() conceptOpt { return func(c *Concept) { c.Passive = true } }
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
	add(CLabel, "text", "a run of glyphs: a word or a line of words, read as geometric letter forms", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.text"), salient())
	add(CIcon, "icon", "a small picture that stands for something: a program, a file, a folder", KindDesktop, prior(0.6), fpr(0.15), probes("pixel.icon", "pixel.desktop-icon"), aliases("icon", "desktop icon"), salient(), taskable())
	add(CMenu, "menu", "a list of choices that pops up on the screen", KindDesktop, prior(0.2), fpr(0.05), probes("pixel.menu", "pixel.popup"), aliases("menu"), attr("area", true), salient(), taskable())
	add(CWindow, "window", "a framed area that shows an application", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.regions", "pixel.frame", "pixel.cover", "pixel.delta-window"), aliases("window"), attr("area", true), salient(), taskable())
	add("desktop.window-header", "header", "the strip at the top of a window with its title and buttons", KindDesktop, prior(0.8), fpr(0.3), probes("pixel.header"), salient())
	add("desktop.window-button", "window button", "a button of a window: in its header, or in the body of a dialog", KindDesktop, prior(0.7), fpr(0.3), probes("pixel.header-buttons", "pixel.buttons"), salient())
	add("desktop.window-button.close", "close button", "closes the window", KindDesktop, prior(0.8), fpr(0.1))
	add("desktop.window-button.maximize", "maximize button", "makes the window fill the screen", KindDesktop, prior(0.7), fpr(0.1))
	add("desktop.window-button.minimize", "minimize button", "hides the window", KindDesktop, prior(0.7), fpr(0.1))
	add(CApplicationsButton, "applications button", "the button that opens the applications menu", KindDesktop, prior(0.35), fpr(0.03), probes("pixel.prototype", "pixel.panel-end"),
		aliases("applications button", "applications", "apps button", "whisker menu", "start menu", "menu button", "launcher button"),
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
	// Where the panel is depends on the environment: the same concept, a
	// probability per desktop ("de" in the meta; the engine keeps only the
	// edges of the environment it sees).
	e(CPanel, "rel.top", RelLocated, 0.85, map[string]any{"of": "display", "de": []string{"xfce", "gnome", "mate", "cinnamon"}, "scope": "de"})
	e(CPanel, "rel.bottom", RelLocated, 0.85, map[string]any{"of": "display", "de": []string{"kde"}, "scope": "de"})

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
	e("desktop.window-header", "desktop.window-button", RelHasPart, 0.65, map[string]any{"count": 3, "countProb": 0.6, "optional": true})
	e("desktop.window-header", CLabel, RelHasPart, 0.6, map[string]any{"optional": true})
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
	e(CApplicationsButton, "rel.left-end", RelLocated, 0.9, map[string]any{"of": CPanel, "de": []string{"kde", "xfce", "mate", "cinnamon"}, "scope": "de"})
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
	seedReachingWhatIsNotOnScreen(g)
	seedMoreOfTheWorld(g)
	seedTheWorld(g)
	seedTheWorld2(g)
	seedTheWorld3(g)
	seedTheWorld4(g)
	seedTheWorld5(g)
	seedTheWorld6(g)
	seedTheWorld7(g)
	return g
}

// seedMoreOfTheWorld adds the rest of what a desktop is made of and what
// can be done with it — more of the vocabulary a request may use, each
// thing defined by its relations and the ways that reach it (keys are the
// common bindings of Linux desktops; the engine verifies what they do).
func seedMoreOfTheWorld(g *Graph) {
	add := func(id, name, desc, kind string, opts ...conceptOpt) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind}
		for _, o := range opts {
			o(c)
		}
		g.AddConcept(c)
	}
	e := g.AddEdge

	// ---- Actions done with the keyboard --------------------------------------
	keys := []struct {
		id, name, alias, key, mods, scope, note string
	}{
		{"act.copy", "copy", "copy", "c", "ctrl", "", "put the selection on the clipboard"},
		{"act.paste", "paste", "paste", "v", "ctrl", "", "put the clipboard's content where the caret is"},
		{"act.cut", "cut", "cut", "x", "ctrl", "", "remove the selection and put it on the clipboard"},
		{"act.undo", "undo", "undo", "z", "ctrl", "", "take back the last change"},
		{"act.redo", "redo", "redo", "y", "ctrl", "", "do again what was undone"},
		{"act.save", "save", "save", "s", "ctrl", "", "write the file as it is"},
		{"act.find", "find", "find,search,locate,look for,where is", "f", "ctrl", "", "look for text or files"},
		{"act.select-all", "select all", "select all", "a", "ctrl", "", "select everything"},
		{"act.new-tab", "new tab", "new tab", "t", "ctrl", "desktop.window", "open a new tab"},
		{"act.close-tab", "close tab", "close tab", "w", "ctrl", "desktop.window", "close the current tab"},
		{"act.zoom-in", "zoom in", "zoom in", "plus", "ctrl", "desktop.window", "show things larger"},
		{"act.zoom-out", "zoom out", "zoom out", "minus", "ctrl", "desktop.window", "show things smaller"},
		{"act.fullscreen", "fullscreen", "fullscreen", "f11", "", "desktop.window", "fill the screen with the window"},
		{"act.refresh", "refresh", "refresh,reload", "f5", "", "desktop.window", "show the current content again"},
		{"act.rename", "rename", "rename", "f2", "", "file", "give the file another name"},
		{"act.delete", "delete", "delete,remove", "delete", "", "file", "remove the file"},
		{"act.back", "back", "back", "left", "alt", "desktop.window", "go back to the previous place"},
		{"act.forward", "forward", "forward", "right", "alt", "desktop.window", "go forward again"},
		{"act.properties", "properties", "properties", "return", "alt", "file", "show the file's properties"},
		{"act.switch-window", "switch window", "switch window,switch app,alt tab", "tab", "alt", "desktop", "bring the next window to the front"},
		{"act.show-desktop", "show desktop", "show desktop", "d", "super", "desktop", "hide all windows"},
		{"act.lock", "lock screen", "lock screen,lock", "l", "super", "desktop", "lock the session"},
		{"act.screenshot", "screenshot", "screenshot", "printscreen", "", "desktop", "take a picture of the screen"},
	}
	for _, k := range keys {
		al := []string{k.name}
		for _, a := range strings.Split(k.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(k.id, k.name, k.note, KindAction, aliases(al...))
		e(k.id, "action", RelIsA, 1.0, nil)
		meta := map[string]any{"key": k.mods + "+" + k.key, "note": k.note}
		if k.scope != "" {
			meta["scope"] = k.scope
		}
		e(k.id, "act.key", RelMeans, 0.9, meta)
	}
	e("act.switch-window", "act.key", RelMeans, 0.9, map[string]any{"scope": "", "key": "alt+tab", "note": "the desktop's window switcher"})
	e("desktop.window", "act.switch-window", RelAffords, 0.7, nil)
	e("desktop", "act.show-desktop", RelAffords, 0.6, nil)
	e("desktop", "act.lock", RelAffords, 0.7, nil)
	e("desktop", "act.screenshot", RelAffords, 0.9, nil)
	e("file", "act.rename", RelAffords, 0.8, nil)
	e("file", "act.delete", RelAffords, 0.8, nil)
	e("file", "act.properties", RelAffords, 0.7, nil)
	e("file", "act.copy", RelAffords, 0.8, nil)
	e("file", "act.paste", RelAffords, 0.7, nil)
	e("desktop.text-field", "act.copy", RelAffords, 0.7, nil)
	e("desktop.text-field", "act.paste", RelAffords, 0.7, nil)
	e("desktop.text-field", "act.select-all", RelAffords, 0.8, nil)
	e("desktop.text-field", "act.undo", RelAffords, 0.6, nil)
	// Programs that show documents offer the document actions.
	for _, id := range []string{"desktop.text-editor", "desktop.web-browser", "desktop.file-manager"} {
		e(id, "act.zoom-in", RelAffords, 0.6, nil)
		e(id, "act.zoom-out", RelAffords, 0.6, nil)
		e(id, "act.find", RelAffords, 0.7, nil)
		e(id, "act.fullscreen", RelAffords, 0.5, nil)
	}
	e("desktop.web-browser", "act.new-tab", RelAffords, 0.9, nil)
	e("desktop.web-browser", "act.close-tab", RelAffords, 0.9, nil)
	e("desktop.web-browser", "act.refresh", RelAffords, 0.9, nil)
	e("desktop.web-browser", "act.back", RelAffords, 0.8, nil)
	e("desktop.web-browser", "act.forward", RelAffords, 0.8, nil)
	e("desktop.text-editor", "act.save", RelAffords, 0.9, nil)
	e("desktop.text-editor", "act.undo", RelAffords, 0.9, nil)
	e("desktop.text-editor", "act.redo", RelAffords, 0.8, nil)
	// Clipboard and selection: what copy and paste move around.
	add("clipboard", "clipboard", "where copied text and files wait to be pasted", KindSoftware, aliases("clipboard"), taskable())
	e("clipboard", "information", RelIsA, 0.9, nil)
	e("act.copy", "clipboard", RelCauses, 0.9, nil)
	add("selection", "selection", "the part of the content marked for the next action", KindAbstract, aliases("selection", "selected text"))
	e("selection", "state.selected", RelIsA, 0.9, nil)
	e("act.select-all", "selection", RelCauses, 0.9, nil)
	e("act.copy", "selection", RelRequires, 0.7, nil)

	// ---- Parts of windows and dialogs ------------------------------------------
	parts := []struct {
		id, name, alias, desc string
	}{
		{"desktop.toolbar", "toolbar", "toolbar,tool bar", "a row of buttons at the top of a window"},
		{"desktop.sidebar", "sidebar", "sidebar,side pane,places pane", "a column at the side of a window listing places or sections"},
		{"desktop.status-bar", "status bar", "status bar,statusbar", "a line at the bottom of a window telling counts and states"},
		{"desktop.scrollbar", "scrollbar", "scrollbar,scroll bar", "a strip at the edge of an area that moves the view along it"},
		{"desktop.progress-bar", "progress bar", "progress bar", "a bar that fills as work proceeds"},
		{"desktop.tooltip", "tooltip", "tooltip,hint", "a small label that appears under the cursor naming what it is on"},
		{"desktop.notification", "notification", "notification,popup message,toast", "a message the desktop shows for a moment at a screen edge"},
		{"desktop.taskbar", "taskbar", "taskbar,window list,window buttons", "the part of the panel holding a button for each open window"},
		{"desktop.system-tray", "system tray", "system tray,tray,systray", "the part of the panel holding small status icons"},
		{"desktop.tab", "tab", "tab", "one of several pages a window shows one at a time, switched by its label"},
		{"desktop.checkbox", "checkbox", "checkbox,check box", "a small box that is either ticked or not"},
		{"desktop.radio-button", "radio button", "radio button", "one of a group of small round buttons, only one chosen"},
		{"desktop.slider", "slider", "slider", "a handle moved along a track to set an amount"},
		{"desktop.switch", "switch", "switch,toggle", "a control that is either on or off"},
		{"desktop.combo-box", "combo box", "combo box,dropdown list,select", "a field showing one choice of a list that opens below it"},
		{"desktop.list", "list", "list", "a column of rows, one item each"},
		{"desktop.table", "table", "table,grid", "rows and columns of cells"},
		{"desktop.link", "link", "link,hyperlink", "text that opens something when clicked"},
		{"desktop.address-bar", "address bar", "address bar,location bar,path bar,url bar", "a field showing where the window is: a path or a web address"},
		{"desktop.caret", "caret", "caret,text cursor,insertion point", "the blinking mark where typed text goes"},
		{"desktop.separator", "separator", "separator,divider", "a line that separates sections"},
	}
	for _, p := range parts {
		al := []string{p.name}
		for _, a := range strings.Split(p.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(p.id, p.name, p.desc, KindDesktop, aliases(al...), taskable())
		e(p.id, "not-physical", RelIsA, 1.0, nil)
		e(p.id, "image", RelRequires, 0.9, nil)
	}
	for _, id := range []string{"desktop.toolbar", "desktop.sidebar", "desktop.status-bar", "desktop.address-bar", "desktop.taskbar", "desktop.system-tray"} {
		// Most windows have only some of these: their absence says nothing.
		e("desktop.window", id, RelHasPart, 0.3, map[string]any{"optional": true})
	}
	e("desktop.taskbar", "desktop.panel-button", RelIsA, 0.8, nil)
	e("desktop.taskbar", "desktop.window", RelRepresents, 0.9, map[string]any{"note": "each button stands for an open window"})
	e("desktop.taskbar", "act.click", RelAffords, 0.9, nil)
	e("desktop.taskbar", "act.switch-window", RelAffords, 0.8, nil)
	e("desktop.tab", CLabel, RelIsA, 0.7, nil)
	e("desktop.tab", "act.click", RelAffords, 0.95, nil)
	e("desktop.tab", "desktop.window", RelHasPart, 0.5, map[string]any{"optional": true, "note": "a tab shows a page of the window"})
	e("desktop.link", "act.click", RelAffords, 0.95, nil)
	e("desktop.checkbox", "act.click", RelAffords, 0.95, nil)
	e("desktop.radio-button", "act.click", RelAffords, 0.95, nil)
	e("desktop.switch", "act.click", RelAffords, 0.95, nil)
	e("desktop.combo-box", "act.click", RelAffords, 0.9, nil)
	e("desktop.combo-box", "desktop.dropdown", RelExpect, 0.8, map[string]any{"after": []string{CAbstractActClick}, "minMs": 100, "maxMs": 1500, "spatial": "rel.below"})
	e("desktop.slider", "act.drag", RelAffords, 0.9, nil)
	e("desktop.scrollbar", "act.drag", RelAffords, 0.9, nil)
	e("desktop.scrollbar", "act.scroll", RelAffords, 0.8, nil)
	e("desktop.tooltip", "desktop.label", RelIsA, 0.8, nil)
	e("desktop.tooltip", "act.move", RelExpect, 0.0, nil)
	for _, cid := range []string{"desktop.launcher", "desktop.panel-button", "desktop.icon", "desktop.button", "desktop.window-button"} {
		e(cid, "desktop.tooltip", RelExpect, 0.6, map[string]any{"after": []string{"act.move"}, "minMs": 300, "maxMs": 2500, "spatial": "rel.near", "note": "resting on it shows its name"})
	}
	e("desktop.notification", "desktop.dialog", RelIsA, 0.6, nil)
	e("desktop.address-bar", "desktop.text-field", RelIsA, 0.8, nil)
	e("desktop.web-browser", "desktop.address-bar", RelHasPart, 0.8, map[string]any{"optional": true})
	e("desktop.file-manager", "desktop.address-bar", RelHasPart, 0.7, map[string]any{"optional": true})
	e("desktop.file-manager", "desktop.sidebar", RelHasPart, 0.7, map[string]any{"optional": true})
	e("desktop.file-manager", "desktop.status-bar", RelHasPart, 0.7, map[string]any{"optional": true})
	e("desktop.file-manager", "desktop.list", RelHasPart, 0.7, map[string]any{"optional": true})
	e("desktop.terminal", "desktop.caret", RelHasPart, 0.8, map[string]any{"optional": true})
	e("desktop.text-field", "desktop.caret", RelHasPart, 0.8, map[string]any{"optional": true})
	// Context menu entries: the names the desktops use for the same things.
	entries := []struct {
		id, name, alias, parent string
	}{
		{"desktop.entry.open", "Open", "open", "desktop.context-menu"},
		{"desktop.entry.copy", "Copy", "copy", "desktop.context-menu"},
		{"desktop.entry.paste", "Paste", "paste", "desktop.context-menu"},
		{"desktop.entry.rename", "Rename", "rename", "desktop.context-menu"},
		{"desktop.entry.delete", "Delete", "delete,remove,move to trash", "desktop.context-menu"},
		{"desktop.entry.properties", "Properties", "properties", "desktop.context-menu"},
		{"desktop.entry.new-folder", "New Folder", "new folder,create folder", "desktop.context-menu"},
		{"desktop.entry.new-file", "New File", "new file,create document,create new", "desktop.context-menu"},
		{"desktop.entry.change-background", "Change Background", "change background,desktop settings,background settings,configure desktop,change wallpaper", "desktop.context-menu"},
		{"desktop.entry.refresh", "Refresh", "refresh,reload", "desktop.context-menu"},
		{"desktop.entry.exit", "Exit", "exit,quit,close", "desktop.context-menu"},
		{"desktop.entry.ok", "OK", "ok,apply,save", "desktop.dialog"},
		{"desktop.entry.cancel", "Cancel", "cancel", "desktop.dialog"},
	}
	for _, en := range entries {
		al := []string{strings.ToLower(en.name)}
		for _, a := range strings.Split(en.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(en.id, en.name, "an entry of the "+en.parent+"'s menu, named as the desktop names it", KindDesktop, passive(), aliases(al...))
		e(en.id, "desktop.menu-entry", RelIsA, 0.9, nil)
		// A menu holds a few of the entries that exist: any one entry is
		// rarely there, so its absence says nothing against the menu.
		e(en.parent, en.id, RelHasPart, 0.12, map[string]any{"optional": true})
	}
	e("desktop.entry.change-background", "desktop.background-settings", RelCauses, 0.9, nil)
	e("desktop.entry.open", "act.open", RelCauses, 0.9, nil)
	e("desktop.entry.copy", "act.copy", RelCauses, 0.9, nil)
	e("desktop.entry.paste", "act.paste", RelCauses, 0.9, nil)
	e("desktop.entry.rename", "act.rename", RelCauses, 0.9, nil)
	e("desktop.entry.delete", "act.delete", RelCauses, 0.9, nil)
	e("desktop.entry.exit", "act.close", RelCauses, 0.9, nil)
	e("act.set", "act.right-click", RelMeans, 0.6, map[string]any{"scope": "background", "note": "the desktop's own menu has its settings"})
	e("desktop.context-menu", "desktop.entry.change-background", RelExpect, 0.7, map[string]any{"after": []string{"act.right-click"}, "minMs": 100, "maxMs": 1500, "spatial": "rel.near"})

	// ---- Files, their kinds, and the programs that show them -----------------
	kinds := []struct {
		id, name, alias, shownBy string
	}{
		{"file.text", "text file", "text file,document,note,readme", "desktop.text-editor"},
		{"file.image", "image", "image,picture,photo,png,jpg,screenshot", "desktop.image-viewer"},
		{"file.video", "video", "video,movie,film,mp4,mkv", "desktop.video-player"},
		{"file.audio", "audio", "audio,music,song,mp3,sound", "desktop.music-player"},
		{"file.archive", "archive", "archive,zip,tar,gz,compressed file", "desktop.archive-manager"},
		{"file.executable", "executable", "executable,binary,program file,script", "desktop.terminal"},
	}
	for _, k := range kinds {
		al := []string{k.name}
		for _, a := range strings.Split(k.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(k.id, k.name, "a kind of file", KindSoftware, aliases(al...), taskable())
		e(k.id, "file", RelIsA, 0.95, nil)
		e(k.shownBy, k.id, RelShows, 0.9, nil)
	}
	programs := []struct {
		id, name, alias string
		cmds            []struct {
			cmd string
			p   float64
			req string
		}
	}{
		{"desktop.image-viewer", "image viewer", "image viewer,photo viewer,picture viewer", []struct {
			cmd string
			p   float64
			req string
		}{{"ristretto", 0.7, "xfce"}, {"eog", 0.7, "gnome"}, {"gwenview", 0.7, "kde"}, {"feh", 0.3, ""}, {"xdg-open {file}", 0.4, ""}}},
		{"desktop.video-player", "video player", "video player,movie player,media player,vlc,mpv", []struct {
			cmd string
			p   float64
			req string
		}{{"vlc", 0.6, ""}, {"mpv", 0.5, ""}, {"parole", 0.5, "xfce"}, {"totem", 0.4, "gnome"}, {"haruna", 0.4, "kde"}}},
		{"desktop.music-player", "music player", "music player,audio player,spotify,rhythmbox", []struct {
			cmd string
			p   float64
			req string
		}{{"rhythmbox", 0.5, "gnome"}, {"audacious", 0.4, ""}, {"elisa", 0.4, "kde"}, {"spotify", 0.4, ""}}},
		{"desktop.archive-manager", "archive manager", "archive manager,zip tool,file roller,extract", []struct {
			cmd string
			p   float64
			req string
		}{{"xarchiver", 0.6, "xfce"}, {"file-roller", 0.6, "gnome"}, {"ark", 0.6, "kde"}, {"engrampa", 0.5, "mate"}}},
		{"desktop.calculator", "calculator", "calculator", []struct {
			cmd string
			p   float64
			req string
		}{{"gnome-calculator", 0.6, ""}, {"kcalc", 0.5, "kde"}, {"galculator", 0.4, "xfce"}, {"xcalc", 0.4, ""}}},
		{"desktop.calendar", "calendar", "calendar", []struct {
			cmd string
			p   float64
			req string
		}{{"gnome-calendar", 0.6, "gnome"}, {"kalendar", 0.4, "kde"}, {"orage", 0.4, "xfce"}}},
		{"desktop.system-monitor", "system monitor", "system monitor,task manager,process viewer,resource usage", []struct {
			cmd string
			p   float64
			req string
		}{{"gnome-system-monitor", 0.6, "gnome"}, {"plasma-systemmonitor", 0.5, "kde"}, {"xfce4-taskmanager", 0.6, "xfce"}, {"htop", 0.5, ""}}},
		{"desktop.software", "software center", "software center,software manager,package manager,app store,install software", []struct {
			cmd string
			p   float64
			req string
		}{{"gnome-software", 0.6, "gnome"}, {"plasma-discover", 0.6, "kde"}, {"synaptic", 0.4, ""}}},
	}
	for _, pr := range programs {
		al := []string{pr.name}
		for _, a := range strings.Split(pr.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(pr.id, pr.name, "a program of the desktop", KindSoftware, aliases(al...), taskable(), fpr(0.05), probes("pixel.prototype", "pixel.letters"))
		e(pr.id, "program", RelIsA, 0.95, nil)
		e(pr.id, "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.open"}, "minMs": 300, "maxMs": 8000})
		for _, c := range pr.cmds {
			cmd := c.cmd
			if strings.Contains(cmd, "{file}") {
				continue
			}
			meta := map[string]any{"cmd": cmd}
			if c.req != "" {
				meta["requires"] = c.req
			}
			e(pr.id, "command", RelDoneBy, c.p, meta)
		}
	}
	add("desktop.prompt", "prompt", "the line in a terminal that waits for a command", KindDesktop, aliases("prompt", "command prompt"))
	e("desktop.prompt", "desktop.label", RelIsA, 0.8, nil)
	e("desktop.terminal", "desktop.prompt", RelHasPart, 0.8, map[string]any{"optional": true})
	e("desktop.terminal", "act.type", RelAffords, 0.95, nil)
	add("desktop.output", "output", "what a program printed in the terminal", KindSoftware, aliases("output", "command output", "result"))
	e("desktop.output", "information", RelIsA, 0.9, nil)
	e("desktop.terminal", "desktop.output", RelShows, 0.9, nil)
	e("command", "act.run", RelAffords, 0.95, nil)
	e("command", "desktop.terminal", RelRequires, 0.5, map[string]any{"optional": true, "note": "a command runs in a terminal or a run dialog"})
	// Window states a request may name.
	add("state.fullscreen", "fullscreen", "filling the whole screen", KindAbstract, hidden(), aliases("fullscreen"))
	e("state.fullscreen", "state", RelIsA, 0.95, nil)
	add("state.tiled", "tiled", "placed beside another window, half the screen", KindAbstract, hidden(), aliases("tiled"))
	e("state.tiled", "state", RelIsA, 0.95, nil)
	e("desktop.window", "state.fullscreen", RelHasState, 0.2, nil)
	e("desktop.window", "state.tiled", RelHasState, 0.15, nil)
	e("act.fullscreen", "state.fullscreen", RelCauses, 0.9, nil)
	// Sessions: logging out, restarting and powering off exist as concepts
	// but no way reaches them — they need a person's confirmation.
	for _, id := range []struct {
		id, name, alias string
	}{{"act.logout", "log out", "log out,logout,sign out"}, {"act.restart", "restart", "restart,reboot"}, {"act.shutdown", "shut down", "shut down,shutdown,power off,poweroff"}} {
		al := []string{id.name}
		for _, a := range strings.Split(id.alias, ",") {
			if a != "" && !containsString(al, a) {
				al = append(al, a)
			}
		}
		add(id.id, id.name, "ends the session; only a person may confirm it", KindAction, aliases(al...))
		e(id.id, "action", RelIsA, 1.0, nil)
	}
	e("desktop", "act.logout", RelAffords, 0.6, nil)
	add("workspace", "workspace", "one of several virtual desktops, each with its own windows", KindDesktop, aliases("workspace", "virtual desktop", "desktop space"), taskable())
	e("workspace", "not-physical", RelIsA, 1.0, nil)
	e("desktop-environment", "workspace", RelHasPart, 0.7, map[string]any{"optional": true, "count": -1})
	e("desktop.window", "rel.inside", RelLocated, 0.8, map[string]any{"of": "workspace", "optional": true})
	e("act.switch-window", "workspace", RelRequires, 0.0, nil)
	add("keyboard", "keyboard", "the device that types; its keys name shortcuts", KindDesktop, aliases("keyboard"))
	e("keyboard", "physical", RelIsA, 1.0, nil)
	e("act.key", "keyboard", RelUses, 0.95, nil)
	add("shortcut", "shortcut", "a key combination that does something directly", KindDesktop, aliases("shortcut", "hotkey", "key combination", "keybinding"))
	e("shortcut", "information", RelIsA, 0.9, nil)
	e("act.key", "shortcut", RelUses, 0.9, nil)
}

// seedReachingWhatIsNotOnScreen adds what the concept space knows about
// reaching things that are not on screen yet, none of it specific to a
// desktop: programs are named in the applications menu, which the
// applications button opens; a command can be typed where the desktop runs
// commands (its run dialog, opened with a key the desktop binds); a program
// or a property is set by a command (a list of candidates, ordered by how
// likely each is on this machine — learned from outcomes); windows are
// moved by dragging their header; the desktop environment is recognized and
// commands may depend on it.
func seedReachingWhatIsNotOnScreen(g *Graph) {
	add := func(id, name, desc string, kind string, opts ...conceptOpt) {
		c := &Concept{ID: id, Name: name, Description: desc, Kind: kind}
		for _, o := range opts {
			o(c)
		}
		g.AddConcept(c)
	}
	e := g.AddEdge

	// ---- Moving: a window goes where its header is dragged to ----------
	if c, ok := g.Get("act.move"); ok {
		c.Name, c.Description = "move", "put something in another place (a window, the cursor)"
		c.Aliases = []string{"move", "reposition", "relocate", "shift", "drag", "hover", "point"}
	}
	add("act.drag", "drag", "press, hold and move with the mouse", KindAction, aliases("drag"), hidden())
	add("act.run", "run a command", "have the computer execute a command line", KindAction, aliases("run command", "execute"), hidden())
	add("corner.top-left", "top-left corner", "the corner at the top and the left of the screen", KindRelation, hidden())
	add("corner.top-right", "top-right corner", "the corner at the top and the right of the screen", KindRelation, hidden())
	add("corner.bottom-left", "bottom-left corner", "the corner at the bottom and the left of the screen", KindRelation, hidden())
	add("corner.bottom-right", "bottom-right corner", "the corner at the bottom and the right of the screen", KindRelation, hidden())
	add("corner.center", "center", "the middle of the screen", KindRelation, hidden(), aliases("center", "middle"))
	e("act.move", "act.drag", RelMeans, 0.85, map[string]any{"scope": "desktop.window", "target": "desktop.window-header", "note": "a window is carried by its header"})
	e("act.move", "act.move", RelMeans, 0.9, map[string]any{"scope": "desktop.cursor", "note": "the cursor itself"})
	e("desktop.window-header", "act.drag", RelAffords, 0.9, nil)
	e("desktop.window", "coordinate", RelHasCoordinate, 0.95, nil)

	// ---- The applications menu names the programs -----------------------
	add("desktop.applications-menu", "applications menu", "the menu that lists the installed programs, opened from the applications button", KindDesktop,
		aliases("applications menu", "app menu", "apps menu", "start menu", "programs menu", "launcher menu", "application menu", "application launcher", "app launcher", "kickoff"), taskable())
	e("desktop.applications-menu", CMenu, RelIsA, 0.95, nil)
	add("desktop.menu-entry", "menu entry", "one line of an open menu; its text names what clicking it opens", KindDesktop,
		aliases("menu entry", "menu item", "entry", "item"), taskable(), probes("pixel.letters"))
	e("desktop.menu-entry", CLabel, RelIsA, 0.9, nil)
	e("desktop.menu-entry", "rel.inside", RelLocated, 0.95, map[string]any{"of": CMenu})
	e("desktop.menu-entry", CIcon, RelHasPart, 0.5, map[string]any{"optional": true})
	e("desktop.menu-entry", CAbstractActClick, RelAffords, 0.95, nil)
	e("desktop.menu-entry", "act.open", RelAffords, 0.9, nil)
	e("desktop.applications-menu", "desktop.menu-entry", RelHasPart, 0.9, map[string]any{"count": -1, "optional": true})
	e("desktop.applications-menu", "act.close", RelAffords, 0.95, nil)
	// The applications button opens the applications menu (below it).
	// The menu opens on the panel's side that faces the screen: under a top
	// panel (Xfce, GNOME, MATE), above a bottom one (Plasma).
	e(CApplicationsButton, "desktop.applications-menu", RelExpect, 0.92, map[string]any{"after": []string{CAbstractActClick, "act.open"}, "minMs": 150, "maxMs": 4000, "spatial": "rel.near"})
	e(CApplicationsButton, "desktop.applications-menu", RelExpect, 0.92, map[string]any{"after": []string{CAbstractActClick, "act.open"}, "minMs": 150, "maxMs": 4000, "spatial": "rel.below", "de": []string{"xfce", "gnome", "mate", "cinnamon"}, "scope": "de"})
	e(CApplicationsButton, "desktop.applications-menu", RelExpect, 0.92, map[string]any{"after": []string{CAbstractActClick, "act.open"}, "minMs": 150, "maxMs": 4000, "spatial": "rel.above", "de": []string{"kde"}, "scope": "kde"})
	e("desktop.applications-button", "act.click", RelAffords, 0.95, nil)
	e("act.open", "act.click", RelMeans, 0.6, map[string]any{"scope": "program", "target": "desktop.menu-entry", "requires": "", "note": "the program's entry in an open menu"})
	e("act.open", "act.click", RelMeans, 0.75, map[string]any{"scope": "program", "target": "desktop.applications-menu", "requires": "", "note": "the applications menu, where programs are listed by name"})

	// ---- Running a command where the desktop runs commands --------------
	add("desktop.run-dialog", "run dialog", "a small window with one text field, where a command can be typed to run a program", KindDesktop,
		aliases("run dialog", "run box", "run command", "command dialog", "krunner"), taskable(), prior(0.3), fpr(0.1))
	e("desktop.run-dialog", "desktop.dialog", RelIsA, 0.95, nil)
	e("desktop.run-dialog", "desktop.text-field", RelHasPart, 0.85, map[string]any{"optional": true})
	e("desktop.run-dialog", "act.run", RelAffords, 0.95, nil)
	e("desktop.run-dialog", "act.type", RelAffords, 0.9, nil)
	e("desktop.run-dialog", "act.close", RelAffords, 0.9, nil)
	e("desktop.run-dialog", "not-exist", RelExpect, 0.9, map[string]any{"after": []string{"act.run", "act.key"}, "minMs": 100, "maxMs": 3000, "gone": true})
	e("act.close", "act.key", RelMeans, 0.8, map[string]any{"scope": "desktop.dialog", "key": "esc"})
	// Every common desktop binds a key to its command runner.
	e("desktop", "desktop.run-dialog", RelExpect, 0.8, map[string]any{"after": []string{"act.key"}, "minMs": 300, "maxMs": 3000, "key": "alt+f2"})
	e("act.key", "act.key", RelMeans, 0.9, map[string]any{"scope": "desktop", "key": "alt+f2", "note": "the desktop's run key"})
	e("act.open", "act.run", RelMeans, 0.5, map[string]any{"scope": "program", "target": "desktop.run-dialog", "command": true, "note": "type its command where the desktop runs commands"})
	e("act.open", "act.run", RelMeans, 0.5, map[string]any{"scope": "program", "host": true, "command": true, "note": "run its command on the computer"})

	// ---- Commands: knowledge about programs and properties, ordered by
	// how likely each is on a Linux machine; outcomes reorder them here.
	cmd := func(from, cmd string, p float64, requires string) {
		meta := map[string]any{"cmd": cmd}
		if requires != "" {
			meta["requires"] = requires
		}
		e(from, "command", RelDoneBy, p, meta)
	}
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		{"x-terminal-emulator", 0.75, ""}, {"xfce4-terminal", 0.6, "xfce"}, {"konsole", 0.6, "kde"}, {"gnome-terminal", 0.6, "gnome"},
		{"xterm", 0.6, ""}, {"mate-terminal", 0.5, "mate"}, {"alacritty", 0.3, ""}, {"kitty", 0.3, ""}, {"tilix", 0.2, ""}, {"terminator", 0.2, ""},
	} {
		cmd("desktop.terminal", c.cmd, c.p, c.req)
	}
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		{"exo-open --launch FileManager", 0.7, "xfce"}, {"thunar", 0.7, "xfce"}, {"nautilus", 0.7, "gnome"}, {"dolphin", 0.7, "kde"},
		{"pcmanfm", 0.5, ""}, {"nemo", 0.4, ""}, {"caja", 0.4, "mate"}, {"xdg-open $HOME", 0.5, ""},
	} {
		cmd("desktop.file-manager", c.cmd, c.p, c.req)
	}
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		{"exo-open --launch WebBrowser", 0.7, "xfce"}, {"firefox", 0.7, ""}, {"chromium", 0.5, ""}, {"google-chrome", 0.5, ""},
		{"xdg-open http://example.com", 0.4, ""}, {"epiphany", 0.3, "gnome"}, {"falkon", 0.3, "kde"},
	} {
		cmd("desktop.web-browser", c.cmd, c.p, c.req)
	}
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		{"mousepad", 0.6, "xfce"}, {"gedit", 0.6, "gnome"}, {"kate", 0.6, "kde"}, {"xed", 0.3, ""}, {"kwrite", 0.3, "kde"},
	} {
		cmd("desktop.text-editor", c.cmd, c.p, c.req)
	}
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		{"xfce4-settings-manager", 0.8, "xfce"}, {"systemsettings", 0.8, "kde"}, {"gnome-control-center", 0.8, "gnome"},
		{"mate-control-center", 0.7, "mate"}, {"cinnamon-settings", 0.7, "cinnamon"},
	} {
		cmd("desktop.settings", c.cmd, c.p, c.req)
	}
	// A program's own name is its command more often than not.
	cmd("program", "{name}", 0.3, "")
	// The background's color: the desktop's own settings, by environment,
	// with a flat image of the color as the way that works anywhere.
	for _, c := range []struct {
		cmd string
		p   float64
		req string
	}{
		// Xfce names the backdrop per RandR output: the output's name is read
		// from the screen itself; a flat image of the color, spanning, is the
		// setting that works on every Xfce release.
		{"mon=$(xrandr --query | awk '/ connected/{print $1; exit}'); xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor$mon/workspace0/last-image -s {image} --create -t string; xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor$mon/workspace0/image-style -s 5 --create -t int", 0.85, "xfce"},
		{"for d in $(xfconf-query -c xfce4-desktop -l 2>/dev/null | grep -E '/backdrop/.*last-image$' | sed -E 's#/last-image$##' | sort -u); do xfconf-query -c xfce4-desktop -p $d/last-image -s {image} --create -t string; xfconf-query -c xfce4-desktop -p $d/image-style -s 5 --create -t int; done", 0.6, "xfce"},
		{"xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor0/workspace0/last-image -s {image} --create -t string; xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor0/workspace0/image-style -s 5 --create -t int", 0.4, "xfce"},
		{"mon=$(xrandr --query | awk '/ connected/{print $1; exit}'); xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor$mon/workspace0/color-style -s 1 --create -t int; xfconf-query -c xfce4-desktop -p /backdrop/screen0/monitor$mon/workspace0/color1 -s {color} --create -t string", 0.3, "xfce"},
		{"gsettings set org.gnome.desktop.background picture-options 'none' && gsettings set org.gnome.desktop.background primary-color {color}", 0.8, "gnome"},
		{"gsettings set org.cinnamon.desktop.background picture-options 'none' && gsettings set org.cinnamon.desktop.background primary-color {color}", 0.7, "cinnamon"},
		{"gsettings set org.mate.background picture-options 'none' && gsettings set org.mate.background primary-color {color}", 0.6, "mate"},
		{"plasma-apply-wallpaperimage {image}", 0.9, "kde"},
		{"qdbus6 org.kde.plasmashell /PlasmaShell org.kde.PlasmaShell.evaluateScript 'desktops().forEach(function(d){d.wallpaperPlugin=\"org.kde.color\";d.currentConfigGroup=[\"Wallpaper\",\"org.kde.color\",\"General\"];d.writeConfig(\"Color\",\"{color}\");})'", 0.75, "kde"},
		{"kwriteconfig5 --file plasma-org.kde.plasma.desktop-appletsrc --group Containments --group 1 --group Wallpaper --key plugin org.kde.color && kwriteconfig5 --file plasma-org.kde.plasma.desktop-appletsrc --group Containments --group 1 --group Wallpaper --group org.kde.color --group General --key color {color} && qdbus org.kde.plasmashell /PlasmaShell org.kde.PlasmaShell.evaluateScript 'desktops().forEach(function(d){d.reloadConfig()})'", 0.5, "kde"},
		{"gsettings set org.gnome.desktop.background picture-uri file://{image} && gsettings set org.gnome.desktop.background picture-uri-dark file://{image}", 0.5, "gnome"},
		{"xsetroot -solid {color}", 0.35, ""},
	} {
		cmd("background", c.cmd, c.p, c.req)
	}
	e("act.set", "act.run", RelMeans, 0.75, map[string]any{"scope": "background", "host": true, "command": true, "note": "set it with the desktop's own settings command"})
	// The way a person does it: the desktop's context menu has an entry that
	// opens the desktop's settings, where the background is chosen.
	add("desktop.background-settings", "desktop settings", "the entry of the desktop's context menu that opens the settings of the desktop, where its background is chosen", KindDesktop,
		aliases("desktop settings", "background settings", "desktop preferences", "appearance settings"), taskable())
	e("desktop.background-settings", "desktop.menu-entry", RelIsA, 0.9, nil)
	e("desktop.context-menu", "desktop.background-settings", RelHasPart, 0.2, map[string]any{"optional": true, "note": "an entry of the desktop's context menu"})
	e("desktop.background-settings", "desktop.settings", RelCauses, 0.7, nil)
	e("background", "act.set", RelAffords, 0.9, nil)
	e("background", "act.run", RelAffords, 0.6, nil)
	e("act.set", "change", RelCauses, 0.95, nil)

	// ---- Desktop environments: recognized, and what depends on them ----
	for id, p := range map[string]float64{"xfce": 0.5, "kde": 0.5, "gnome": 0.5, "mate": 0.4, "cinnamon": 0.4} {
		name := map[string]string{"xfce": "Xfce", "kde": "KDE Plasma", "gnome": "GNOME", "mate": "MATE", "cinnamon": "Cinnamon"}[id]
		if c, ok := g.Get(id); ok {
			c.Probers = append(c.Probers, "x11.env")
			c.Salient = true
			continue
		}
		add(id, name, "a desktop environment", KindDesktop, prior(p), fpr(0.1), probes("x11.env"), salient())
	}
	for _, id := range []string{"kde", "gnome", "mate", "cinnamon"} {
		if _, ok := g.Get(id); ok {
			e(id, "desktop-environment", RelIsA, 1.0, nil)
			e(id, "linux", RelRequires, 0.95, nil)
		}
	}
	// ---- The lock screen: a surface that hides the desktop and asks for a
	// password. The program that locks is known (x11.env); its look is not
	// needed. Getting past it: click it (the password field takes focus),
	// type the password when the desktop has one, confirm.
	if c, ok := g.Get("de.lock-screen"); ok {
		c.Probers = append(c.Probers, "x11.env", "pixel.lock-screen")
		c.Salient = true
		c.Aliases = append(c.Aliases, "locked screen", "unlock screen", "password prompt")
	}
	e("de.lock-screen", "desktop-environment", RelCovers, 0.98, nil)
	e("de.lock-screen", "state.locked", RelHasState, 0.95, nil)
	e("de.lock-screen", "security.password", RelRequires, 0.7, map[string]any{"optional": true, "note": "an account without a password is let in by an empty one"})
	e("de.lock-screen", "act.unlock", RelAffords, 0.95, nil)
	add("act.unlock", "unlock", "get past the lock screen: type the password and confirm", KindAction, prior(0.9), fpr(0.05),
		aliases("unlock", "unlock the screen", "unlock screen", "log in", "login"), taskable())
	e("act.unlock", "act.click", RelMeans, 0.85, map[string]any{"scope": "lock", "target": "de.lock-screen", "requires": "de.lock-screen", "thenType": "password",
		"note": "click the lock screen (its password field takes focus), type the password if there is one, confirm"})
	e("act.unlock", "de.lock-screen", RelExpect, 0.95, map[string]any{"after": []string{"act.click"}, "gone": true, "minMs": 300, "maxMs": 6000})

	// Labels on screen that name the environment confirm it ("About Xfce").
	for _, id := range []string{"xfce", "kde", "gnome"} {
		if c, ok := g.Get(id); ok {
			c.Aliases = append(c.Aliases, map[string]string{"xfce": "xfce", "kde": "kde plasma", "gnome": "gnome"}[id])
		}
	}
	// Named things are found by their names on screen: a label that reads
	// like the concept's name is evidence for it. Reading is only done when
	// a named concept is looked for.
	for _, id := range []string{"desktop.file-manager", "desktop.terminal", "desktop.web-browser", "desktop.text-editor", "desktop.settings", "file", "folder", "web-page", CApplicationsButton, "desktop.run-dialog", "desktop.wallpaper", "desktop.background-settings"} {
		if c, ok := g.Get(id); ok {
			c.Probers = append(c.Probers, "pixel.letters")
		}
	}
	// The background prober names the color of the desktop itself.
	if c, ok := g.Get("background"); ok {
		c.Probers = append(c.Probers, "pixel.screen", "pixel.background")
	}
	for _, c := range g.Concepts() {
		if c.Kind == KindColor {
			c.Probers = append(c.Probers, "pixel.color")
		}
	}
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
	add("act.select", "select", "choose or highlight an item on screen", KindAction, aliases("select", "pick", "choose", "highlight", "focus"))
	add("act.minimize", "minimize", "hide a window but keep its program running", KindAction, aliases("minimize"))
	add("act.maximize", "maximize", "make a window fill the screen", KindAction, aliases("maximize"))
	add("act.right-click", "right click", "press and release the right mouse button", KindAction, aliases("right click", "right-click", "context"))
	add("act.double-click", "double click", "click twice quickly", KindAction, aliases("double click", "double-click"))
	add("act.drag", "drag", "press, move and release to carry something to a new place", KindAction, aliases("drag", "drop", "reposition"))
	add("act.scroll", "scroll", "turn the mouse wheel to see more", KindAction, aliases("scroll", "swipe"))
	add("act.set", "set", "put something into a state, or give it a property value (a color, a size…)", KindAction, aliases("set", "change", "turn"))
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
	e("act.select", "act.click", RelMeans, 0.9, map[string]any{"note": "clicking an item selects it"})
	e("desktop.icon", "act.select", RelAffords, 0.95, nil)
	e("folder", "act.select", RelAffords, 0.9, nil)
	e("file", "act.select", RelAffords, 0.9, nil)
	e("desktop.window", "act.select", RelAffords, 0.85, nil)
	e("desktop.button", "act.select", RelAffords, 0.8, nil)
	e("desktop.icon", "change", RelExpect, 0.85, map[string]any{"after": []string{"act.select", "act.click"}, "minMs": 50, "maxMs": 1500})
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
		aliases("program", "application", "app", "software", "tool", "utility"), taskable())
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

	add("desktop.file-manager", "file manager", "a program that shows files and folders", KindSoftware, aliases("file manager", "files", "file browser"), taskable(), fpr(0.05), probes("pixel.prototype"))
	add("desktop.terminal", "terminal", "a program in which you type commands to the operating system", KindSoftware, aliases("terminal", "console", "command line", "shell"), taskable(), fpr(0.05), probes("pixel.prototype"))
	add("desktop.web-browser", "web browser", "a program that shows web pages", KindSoftware, aliases("browser", "web browser", "firefox", "internet"), taskable(), fpr(0.05), probes("pixel.prototype"))
	add("desktop.text-editor", "text editor", "a program to write and change text files", KindSoftware, aliases("text editor", "editor", "notepad"), taskable(), fpr(0.05), probes("pixel.prototype"))
	add("desktop.settings", "settings", "the program where the desktop and its programs are configured", KindSoftware,
		aliases("settings", "preferences", "configuration", "system settings", "settings manager", "control center"), taskable(), fpr(0.05), probes("pixel.prototype"))
	for _, id := range []string{"desktop.file-manager", "desktop.terminal", "desktop.web-browser", "desktop.text-editor", "desktop.settings"} {
		e(id, "program", RelIsA, 0.95, nil)
		e(id, "desktop.window", RelExpect, 0.8, map[string]any{"after": []string{"act.open"}, "minMs": 300, "maxMs": 8000})
	}
	// What programs show: naming a thing names the program that shows it.
	add("file", "file", "a named piece of information stored on a computer", KindSoftware, aliases("file", "document"), taskable())
	add("folder", "folder", "a container for files and other folders", KindSoftware, aliases("folder", "directory", "dir", "subfolder", "home"), taskable())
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
