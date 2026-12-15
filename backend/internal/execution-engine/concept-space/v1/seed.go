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
	add("geo.square", "square", "a rectangle with four equal sides", KindGeo, prior(0.5), fpr(0.5), probes("pixel.regions"))
	add("geo.triangle", "triangle", "a form with three straight edges", KindGeo, prior(0.2), fpr(0.4))
	add("geo.ring", "ring", "a form bounded by a closed curved line", KindGeo, prior(0.3), fpr(0.4), probes("pixel.regions"))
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
	add("desktop.cursor", "cursor", "the pointer moved by the mouse", KindDesktop, prior(0.95), fpr(0.2), probes("x.cursor"), salient())
	add(CPanel, "panel", "a long strip at a screen edge that holds buttons", KindDesktop, prior(0.8), fpr(0.15), probes("pixel.panel", "pixel.regions", "x11.windows"), salient())
	add("desktop.dock", "dock", "a short panel, usually at the bottom", KindDesktop, prior(0.5), fpr(0.2))
	add("desktop.button", "button", "a rectangle that reacts to a click", KindDesktop, prior(0.5), fpr(0.3), aliases("button"), taskable())
	add(CPanelButton, "panel button", "a button inside a panel", KindDesktop, prior(0.6), fpr(0.25), probes("pixel.panel-items"), salient())
	add(CLabel, "label", "text on the screen that names something", KindDesktop, prior(0.7), fpr(0.3), probes("ocr.text"), salient())
	add(CIcon, "icon", "a small picture that stands for something", KindDesktop, prior(0.6), fpr(0.15), probes("pixel.icon"), salient())
	add(CMenu, "menu", "a popup list of choices", KindDesktop, prior(0.2), fpr(0.05), probes("pixel.menu", "x11.windows"), salient())
	add(CWindow, "window", "a framed area that shows an application", KindDesktop, prior(0.7), fpr(0.3), probes("x11.windows", "pixel.regions"), salient())
	add("desktop.window-header", "header", "the strip at the top of a window with its title and buttons", KindDesktop, prior(0.8), fpr(0.3))
	add("desktop.window-button", "window button", "a button in a window header", KindDesktop, prior(0.7), fpr(0.3))
	add("desktop.window-button.close", "close button", "closes the window", KindDesktop, prior(0.8), fpr(0.1))
	add("desktop.window-button.maximize", "maximize button", "makes the window fill the screen", KindDesktop, prior(0.7), fpr(0.1))
	add("desktop.window-button.minimize", "minimize button", "hides the window", KindDesktop, prior(0.7), fpr(0.1))
	add(CApplicationsButton, "applications button", "the button that opens the applications menu", KindDesktop, prior(0.35), fpr(0.03),
		aliases("applications button", "applications menu", "applications", "app menu", "apps button", "whisker menu", "start menu", "menu button"),
		salient(), taskable())

	e("operating-system", "computer", RelRequires, 1.0, nil)
	e("linux", "operating-system", RelIsA, 1.0, nil)
	e("linux", "computer", RelRequires, 1.0, nil)
	e("pixel", "not-physical", RelIsA, 0.7, nil)
	e("pixel", "color", RelHasPropertyColor, 0.95, nil)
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
	e(CWindow, "desktop.window-header", RelHasPart, 0.9, nil)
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
	e(CApplicationsButton, CLabel, RelRequires, 0.7, map[string]any{"optional": true, "where": map[string]any{"text": "applications"}})
	e(CApplicationsButton, CIcon, RelHasPart, 0.6, map[string]any{"optional": true})
	e(CApplicationsButton, "rel.left-end", RelLocated, 0.8, map[string]any{"of": CPanel})
	e(CApplicationsButton, CMenu, RelExpect, 0.9, map[string]any{"after": CAbstractActClick, "minMs": 150, "maxMs": 2500, "spatial": "rel.below"})

	// ---- Environment beliefs (fluid) ----------------------------------------
	add(CCommonShape, "most common shape", "the geometric form most often seen on this desktop; learned from observation", KindEnv, prior(0.5), fpr(0.5), hidden())
	e(CCommonShape, "geo.rectangle", RelIs, 0.85, nil)
	e(CCommonShape, "geo.square", RelIs, 0.1, nil)
	e(CCommonShape, "geo.ring", RelIs, 0.05, nil)
	add("env.panel-position", "usual panel position", "where panels are on this desktop; learned from observation", KindEnv, prior(0.5), fpr(0.5), hidden())
	for _, pos := range []string{"top", "bottom", "left", "right"} {
		e("env.panel-position", "rel."+pos, RelIs, map[string]float64{"top": 0.8, "bottom": 0.4, "left": 0.05, "right": 0.05}[pos], nil)
	}
	return g
}
