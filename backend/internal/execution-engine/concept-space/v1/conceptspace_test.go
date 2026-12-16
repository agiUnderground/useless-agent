package conceptspace

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	executionengine "useless-agent/internal/execution-engine"
)

// newTestSpace builds an in-memory space.
func newTestSpace(t *testing.T) *Space {
	t.Helper()
	s, err := Open(":memory:", "1920x1080")
	if err != nil {
		t.Fatalf("open space: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// probe runs a prober with an instrumented pixel reader.
func probe(t *testing.T, p Prober, obs *Observation, scope Scope) []*Evidence {
	t.Helper()
	px := &Pixels{obs: obs, prober: p.ID()}
	evs, err := p.Probe(context.Background(), obs, px, scope)
	if err != nil {
		t.Fatalf("%s: %v", p.ID(), err)
	}
	return evs
}

func TestRectGeometry(t *testing.T) {
	a := Rect{0, 0, 10, 10}
	b := Rect{5, 5, 15, 15}
	if got := a.IoU(b); got < 0.14 || got > 0.15 {
		t.Fatalf("IoU = %v, want ~0.143", got)
	}
	if !a.ContainsRect(Rect{1, 1, 9, 9}) || a.ContainsRect(b) {
		t.Fatal("ContainsRect wrong")
	}
	if c, _ := a.Center(); c != 5 {
		t.Fatalf("center x = %d", c)
	}
}

func TestSeedGraph(t *testing.T) {
	g := SeedGraph()
	for _, id := range []string{CExist, "not-exist", "physical", "not-physical", "object", "something", "anything",
		"geo.dot", "geo.line", "geo.square", "geo.ring", "geo.triangle", "geo.rectangle", "action", "change", "time", "state", "information", "color", "probability", "number", "digit",
		CPanel, CPanelButton, CApplicationsButton, CWindow, "desktop.window-header", "desktop.window-button.close", CMenu, CLabel, CIcon} {
		if _, ok := g.Get(id); !ok {
			t.Fatalf("concept %q missing", id)
		}
	}
	// The window is defined the way the user described it.
	for _, want := range []struct{ from, rel, to string }{
		{CWindow, RelRequires, "desktop-environment"}, {CWindow, RelRequires, "linux"}, {CWindow, RelRequires, "computer"},
		{CWindow, RelHasShape, "geo.rectangle"}, {CWindow, RelHasShape, "geo.square"},
		{CWindow, RelHasPart, "desktop.window-header"}, {"desktop.window-header", RelLocated, "rel.top"},
		{"desktop.window-header", RelHasPart, "desktop.window-button"}, {"desktop.window-button.close", RelLocated, "rel.right-end"},
	} {
		found := false
		for _, e := range g.Out(want.from, want.rel) {
			if e.To == want.to {
				found = true
			}
		}
		if !found {
			t.Errorf("missing edge %s -%s-> %s", want.from, want.rel, want.to)
		}
	}
	if !g.IsA(CApplicationsButton, "desktop.button") || !g.IsA(CApplicationsButton, "not-physical") {
		t.Fatal("applications button must be a button and not physical")
	}
	reqs := g.Requirements(CApplicationsButton)
	if len(reqs) < 6 {
		t.Fatalf("requirement chain too short: %d", len(reqs))
	}
	for i := 1; i < len(reqs); i++ {
		if reqs[i].P > reqs[i-1].P {
			t.Fatalf("requirements must be ordered by probability: %v before %v", reqs[i-1].P, reqs[i].P)
		}
	}
	if anchors := g.AnchorConcepts(CApplicationsButton); len(anchors) != 2 || anchors[0] != CApplicationsButton || anchors[1] != CPanelButton {
		t.Fatalf("anchors = %v", anchors)
	}
	if anchors := g.AnchorConcepts("desktop.button"); len(anchors) != 2 || anchors[0] != CPanelButton || anchors[1] != "desktop.window-button" {
		t.Fatalf("general concept must borrow subclass probers: %v", anchors)
	}
	for _, id := range []string{"program", "process", "desktop.file-manager", "desktop.terminal", "desktop.web-browser", "desktop.launcher",
		"desktop.context-menu", "desktop.dropdown", "desktop.window-content", "desktop.window-title", "desktop.window-border", "desktop.dialog",
		"mouse", "mouse.button.left", "mouse.wheel", "coordinate", "background", "desktop.wallpaper", "state.running", "state.open", "state.closed",
		"act.open", "act.close", "act.minimize", "act.maximize", "act.right-click", "act.double-click", "act.drag", "act.scroll",
		"color.black", "color.white", "color.grey", "color.red", "color.blue"} {
		if _, ok := g.Get(id); !ok {
			t.Errorf("concept %q missing", id)
		}
	}
	// A file manager is a program, a program needs an operating system and is
	// started by opening it; a running program is a process.
	if !g.IsA("desktop.file-manager", "program") || !g.IsA("desktop.file-manager", "not-physical") || !g.IsA("process", "not-physical") {
		t.Fatal("programs and processes must be linked into the concept space")
	}
	for _, want := range []struct{ from, rel, to string }{
		{"program", RelRequires, "operating-system"}, {"program", RelAffords, "act.open"}, {"process", RelRequires, "program"},
		{"act.open", RelMeans, "act.click"}, {"act.close", RelMeans, "act.key"}, {"act.close", RelMeans, "act.click"},
		{"act.open", RelCauses, "state.open"}, {"act.close", RelCauses, "state.closed"},
		{"act.click", RelUses, "mouse.button.left"}, {"act.right-click", RelUses, "mouse.button.right"}, {"act.scroll", RelUses, "mouse.wheel"},
		{"mouse", RelCauses, "desktop.cursor"}, {"desktop.cursor", RelHasCoordinate, "coordinate"},
		{"desktop.context-menu", RelIsA, "desktop.menu"}, {"desktop.window", RelHasPart, "desktop.window-content"},
		{"desktop.window-header", RelHasPart, "desktop.window-title"}, {"desktop", RelIsA, "background"},
		{"desktop.panel", RelHasColor, "color.grey"}, {"color.white", RelIsA, "color"},
	} {
		found := false
		for _, e := range g.Out(want.from, want.rel) {
			if e.To == want.to {
				found = true
			}
		}
		if !found {
			t.Errorf("missing edge %s -%s-> %s", want.from, want.rel, want.to)
		}
	}
	if c, _ := g.Get("color.red"); c.Attributes["rgb"] != "#e02020" {
		t.Fatalf("color.red attributes = %v", c.Attributes)
	}
}

func TestPanelAndItemsProbers(t *testing.T) {
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	obs := NewObservation(1, img, nil)

	panels := probe(t, &panelProber{}, obs, Scope{})
	if len(panels) != 1 {
		t.Fatalf("panels = %+v", panels)
	}
	if panels[0].Rect != (Rect{0, 0, 1920, 27}) || panels[0].Conf < 0.9 {
		t.Fatalf("panel = %+v", panels[0])
	}

	items := probe(t, &panelItemsProber{}, obs, Scope{Rect: panels[0].Rect, Anchor: panels[0]})
	if len(items) < 3 {
		t.Fatalf("items = %+v", items)
	}
	if items[0].Rect != (Rect{0, 0, 111, 27}) {
		t.Fatalf("first item = %+v", items[0].Rect)
	}

	icons := probe(t, &iconProber{}, obs, Scope{Rect: items[0].Rect, Anchor: items[0]})
	if len(icons) != 1 || icons[0].Conf < 0.8 {
		t.Fatalf("icons = %+v", icons)
	}
	// A grey block is not a confident icon.
	for _, it := range items[1:] {
		if it.Rect.X0 > 1500 {
			for _, e := range probe(t, &iconProber{}, obs, Scope{Rect: it.Rect, Anchor: it}) {
				if e.Conf > 0.6 {
					t.Fatalf("grey block should not be a confident icon: %+v", e)
				}
			}
		}
	}
	// Text is a run of glyph-like clusters, read from pixels only.
	texts := probe(t, &textProber{}, obs, Scope{Rect: items[0].Rect, Anchor: items[0]})
	if len(texts) != 1 || texts[0].DetailFloat("glyphs") < 5 || texts[0].Conf < 0.7 {
		t.Fatalf("texts = %+v", texts)
	}
	if cr, ok := rectFromDetails(texts[0].Details); !ok || cr.X0 < 15 || cr.X1 > 105 {
		t.Fatalf("text rect = %+v", texts[0].Details)
	}
}

func TestRegionsProberFindsWindowAndProbesFewPixels(t *testing.T) {
	img := newSynthScreen(1920, 1080).img
	// a window: uniform grey rectangle in the middle of the black desktop
	fill(img, Rect{400, 200, 1200, 800}, color.RGBA{0xe8, 0xe8, 0xe8, 255})
	obs := NewObservation(1, img, nil)
	evs := probe(t, &regionsProber{}, obs, Scope{})
	var found bool
	for _, e := range evs {
		if e.ConceptID == "desktop.window" && e.Rect.IoU(Rect{400, 200, 1200, 800}) > 0.85 {
			found = true
		}
	}
	if !found {
		for _, e := range evs {
			t.Logf("%s conf=%v rect=%+v iou=%v details=%v", e.ConceptID, e.Conf, e.Rect, e.Rect.IoU(Rect{400, 200, 1200, 800}), e.Details)
		}
		t.Fatalf("window not found")
	}
	// Sparse probing: far fewer pixels than the frame holds.
	if reads := obs.PixelsProbed(); reads > 1920*1080/50 {
		t.Fatalf("regions prober read %d pixels, want < 2%% of the frame", reads)
	}
}

func TestMenuProberSequentialConfirmation(t *testing.T) {
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	after := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withMenu().img
	prev := NewObservation(1, before, nil)
	obs := NewObservation(2, after, prev)
	obs.Hint = Rect{X0: 0, Y0: 23, X1: 720, Y1: 730}
	evs := probe(t, &menuProber{}, obs, Scope{})
	var menu *Evidence
	for _, e := range evs {
		if e.ConceptID == "desktop.menu" {
			menu = e
		}
	}
	if menu == nil || menu.Conf < 0.8 {
		t.Fatalf("menu = %+v", evs)
	}
	tv, ok := menu.Details["test"].(TestView)
	if !ok || tv.Status != "confirmed" || tv.N == 0 {
		t.Fatalf("sequential test = %+v", menu.Details)
	}
	if r := menu.Rect; r.X0 > 10 || r.Y0 > 40 || r.X1 < 480 || r.Y1 < 500 {
		t.Fatalf("menu rect = %+v", r)
	}
	// The lines of the menu are recognized as text from pixels.
	labels := 0
	for _, e := range evs {
		if e.ConceptID == "desktop.label" {
			labels++
		}
	}
	if labels < 6 {
		t.Fatalf("menu lines = %d", labels)
	}
	if reads := obs.PixelsProbed(); reads > 6000 {
		t.Fatalf("menu prober read %d pixels", reads)
	}
	// Nothing appeared: the test must refute, not guess.
	same := NewObservation(3, before, prev)
	same.Hint = obs.Hint
	if evs := probe(t, &menuProber{}, same, Scope{}); len(evs) != 0 {
		t.Fatalf("menu reported without change: %+v", evs)
	}
}

func TestEvaluatorApplicationsButton(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	insts := s.NewEvaluator(obs).Evaluate(context.Background(), CApplicationsButton, 8)
	if len(insts) == 0 {
		t.Fatal("no instances")
	}
	best := insts[0]
	if !best.Identified || best.Rect != (Rect{0, 0, 111, 27}) || best.Posterior < 0.9 {
		t.Fatalf("best = %+v", best)
	}
	for _, it := range insts[1:] {
		if it.Identified {
			t.Fatalf("systray item must not be identified as applications button: %+v", it.Rect)
		}
	}
	// The chain shows the probability-ordered requirements and their statuses.
	var labelItem, iconItem *ChainItem
	for _, it := range best.Chain {
		if it.ConceptID == CLabel {
			labelItem = it
		}
		if it.ConceptID == CIcon {
			iconItem = it
		}
	}
	if labelItem == nil || labelItem.Status != StatusSatisfied || labelItem.Evidence[0].DetailFloat("glyphs") < 5 {
		t.Fatalf("label item = %+v", labelItem)
	}
	if reads := obs.PixelsProbed(); reads > 1920*1080/20 {
		t.Fatalf("recognition probed %d pixels, want < 5%% of the frame", reads)
	}
	if iconItem == nil || iconItem.Status != StatusSatisfied {
		t.Fatalf("icon item = %+v", iconItem)
	}
}

// fakeReporter captures the host reporting contract.
type fakeReporter struct {
	status   string
	message  string
	detail   string
	subtasks map[int]string
	snaps    []*Snapshot
}

// UpdateTaskStatus mirrors the host: a terminal message is the reason/detail.
func (f *fakeReporter) UpdateTaskStatus(taskID, status, message string) {
	f.status, f.message = status, message
	if status == executionengine.StatusCompleted || status == executionengine.StatusBroken || status == executionengine.StatusCanceled {
		f.detail = message
	}
}
func (f *fakeReporter) UpdateSubtask(taskID string, id int, desc string, active bool, actions []map[string]interface{}) {
	if f.subtasks == nil {
		f.subtasks = map[int]string{}
	}
	f.subtasks[id] = desc
}
func (f *fakeReporter) UpdateAction(taskID string, subtaskID, actionIndex int, action map[string]interface{}) {
}
func (f *fakeReporter) Emit(updateType string, data interface{}) {
	if snap, ok := data.(*Snapshot); ok {
		f.snaps = append(f.snaps, snap)
	}
}
func (f *fakeReporter) AddTokens(n int)                            {}
func (f *fakeReporter) GetUserAssist(taskID string) (string, bool) { return "", false }
func (f *fakeReporter) CleanupUserAssist(taskID string)            {}

// fakeActuator records actions.
type fakeActuator struct {
	advance     func() // called on every action (advances the fake screen)
	clicks      [][2]int
	rightClicks [][2]int
	doubleClick [][2]int
	keys        []string
	moves       [][2]int
	typed       []string
	err         error
}

func (a *fakeActuator) Click(ctx context.Context, x, y int) error {
	a.clicks = append(a.clicks, [2]int{x, y})
	if a.advance != nil {
		a.advance()
	}
	return a.err
}
func (a *fakeActuator) DoubleClick(ctx context.Context, x, y int) error {
	a.doubleClick = append(a.doubleClick, [2]int{x, y})
	if a.advance != nil {
		a.advance()
	}
	return a.err
}
func (a *fakeActuator) RightClick(ctx context.Context, x, y int) error {
	a.rightClicks = append(a.rightClicks, [2]int{x, y})
	if a.advance != nil {
		a.advance()
	}
	return a.err
}
func (a *fakeActuator) MoveTo(ctx context.Context, x, y int) error {
	a.moves = append(a.moves, [2]int{x, y})
	if a.advance != nil {
		a.advance()
	}
	return a.err
}
func (a *fakeActuator) TypeText(ctx context.Context, text string) error {
	a.typed = append(a.typed, text)
	return a.err
}
func (a *fakeActuator) TapKey(ctx context.Context, key string, mods []string) error {
	a.keys = append(a.keys, strings.Join(append(append([]string{}, mods...), key), "+"))
	if a.advance != nil {
		a.advance()
	}
	return a.err
}
func (a *fakeActuator) Scroll(ctx context.Context, x, y, amount int) error   { return a.err }
func (a *fakeActuator) DragTo(ctx context.Context, x, y, toX, toY int) error { return a.err }

// frameSource serves the current frame until the engine acts; acting
// advances to the next frame (the screen changes only when something is
// done to it).
type frameSource struct {
	frames []image.Image
	acted  int
}

func (f *frameSource) capture(ctx context.Context) (image.Image, error) {
	return f.frames[min(f.acted, len(f.frames)-1)], nil
}

// advance moves to the next frame (called by the fake actuator).
func (f *frameSource) advance() {
	if f.acted < len(f.frames)-1 {
		f.acted++
	}
}

func TestRunnerClicksApplicationsButton(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	after := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().withMenu().img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before, after}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-1", Request: "open applications menu", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	if len(act.clicks) != 1 || act.clicks[0] != [2]int{55, 13} {
		t.Fatalf("clicks = %v", act.clicks)
	}
	ep := r.Episode()
	if ep.Target == nil || ep.Target.ConceptID != CApplicationsButton || ep.Target.ActionID != "act.open" || ep.Target.By != "local" {
		t.Fatalf("target = %+v", ep.Target)
	}
	// The goal "open" was reached through the graph's way for it: a click.
	if len(ep.Plans) != 1 || ep.Plans[0].Primitive != CAbstractActClick || ep.Attempts[0].ActionID != CAbstractActClick {
		t.Fatalf("plans = %+v attempts = %+v", ep.Plans, ep.Attempts)
	}
	if len(ep.Expectations) != 1 || ep.Expectations[0].Status != "met" || ep.Expectations[0].ConceptID != CMenu {
		t.Fatalf("expectations = %+v", ep.Expectations)
	}
	if ep.Expectations[0].Test == nil || ep.Expectations[0].Test.Status != "confirmed" || ep.Expectations[0].ActualMs <= 0 {
		t.Fatalf("expectation test = %+v", ep.Expectations[0].Test)
	}
	// The confirmed pixel pattern becomes a prototype of the concept.
	if len(s.prototypes[CApplicationsButton]) < 1 {
		t.Fatalf("prototypes = %+v", s.prototypes)
	}
	if len(ep.Timeline) == 0 {
		t.Fatal("timeline empty")
	}
	// Learning reinforced the evidence that led to success.
	if s.EdgeProb(mustEdge(t, s, CApplicationsButton, RelRequires, CLabel)) <= 0.7 {
		t.Fatal("label requirement probability should rise after success")
	}
	sc := s.runtime[scoreKey("pixel.panel-items", CPanelButton, "runtime")]
	if sc == nil || sc.TP == 0 {
		t.Fatalf("runtime score not recorded: %+v", sc)
	}
	eps := s.RecentEpisodes(10)
	if len(eps) != 1 || eps[0].Status != executionengine.StatusCompleted {
		t.Fatalf("episodes = %+v", eps)
	}
	if len(rep.snaps) == 0 || rep.snaps[len(rep.snaps)-1].Task == nil || rep.snaps[len(rep.snaps)-1].Task.Outcome != executionengine.StatusCompleted {
		t.Fatal("final snapshot missing")
	}
	if s.Env() != "1920x1080" {
		t.Fatalf("env = %s", s.Env())
	}
	if st := s.envStats["panel.top"]; st < 0.9 {
		t.Fatalf("panel.top stat = %v", st)
	}
}

func mustEdge(t *testing.T, s *Space, from, rel, to string) *Edge {
	t.Helper()
	for _, e := range s.Graph().Out(from, rel) {
		if e.To == to {
			return e
		}
	}
	t.Fatalf("edge %s-%s->%s not found", from, rel, to)
	return nil
}

func TestRunnerMenuNeverAppears(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-2", Request: "click the applications button", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, MaxAttempts: 1})
	// Shorten the expectation window so the test is quick.
	for _, e := range s.Graph().Out(CApplicationsButton, RelExpect) {
		e.Meta["maxMs"] = 30.0
	}
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusBroken {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	ep := r.Episode()
	if len(ep.Attempts) != 1 || ep.Attempts[0].Outcome != "missed" || ep.Attempts[0].Note == "" {
		t.Fatalf("attempts = %+v", ep.Attempts)
	}
	// Failures weaken the evidence.
	if s.EdgeProb(mustEdge(t, s, CApplicationsButton, RelRequires, CLabel)) >= 0.7 {
		t.Fatal("label requirement probability should fall after failure")
	}
	if sc := s.runtime[scoreKey("pixel.panel-items", CPanelButton, "runtime")]; sc == nil || sc.FP == 0 {
		t.Fatalf("runtime score not recorded: %+v", sc)
	}
}

func TestRunnerCanceled(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	ctx, cancel := context.WithCancel(context.Background())
	src := &frameSource{frames: []image.Image{before}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-3", Request: "open applications menu", Reporter: rep, Actuator: act, NoSentinel: true, Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
	for _, e := range s.Graph().Out(CApplicationsButton, RelExpect) {
		e.Meta["maxMs"] = 5000.0
	}
	go func() { time.Sleep(20 * time.Millisecond); cancel() }()
	_ = r.Run(ctx)
	if rep.status != executionengine.StatusCanceled {
		t.Fatalf("status = %s", rep.status)
	}
}

func TestRunnerUnresolvable(t *testing.T) {
	s := newTestSpace(t)
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-4", Request: "write a poem about the sea", Reporter: rep, Actuator: &fakeActuator{}, NoSentinel: true, Capture: func(ctx context.Context) (image.Image, error) { return nil, fmt.Errorf("no capture") }})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusBroken || r.Episode().Target != nil {
		t.Fatalf("status = %s target = %+v", rep.status, r.Episode().Target)
	}
}

func TestResolveLocal(t *testing.T) {
	g := SeedGraph()
	cases := []struct {
		text, concept, action string
		key, textParam        string
	}{
		{"open applications menu", CApplicationsButton, "act.open", "", ""},
		{"click the applications button", CApplicationsButton, CAbstractActClick, "", ""},
		{"press the start menu please", CApplicationsButton, CAbstractActClick, "", ""},
		{"Click on Linux", "linux", CAbstractActClick, "", ""},
		{"close a menu", CMenu, "act.close", "", ""},
		{"close the window", CWindow, "act.close", "", ""},
		{"minimize the window", CWindow, "act.minimize", "", ""},
		{"maximize the window", CWindow, "act.maximize", "", ""},
		{"right click the icon", CIcon, "act.right-click", "", ""},
		{"double click the home icon", CIcon, "act.double-click", "", ""},
		{"show the file manager", "desktop.file-manager", "act.open", "", ""},
		{"launch the terminal", "desktop.terminal", "act.open", "", ""},
		{"type hello in the terminal", "desktop.terminal", "act.type", "", "hello"},
		{"type 'hello world' in the search box", "desktop.text-field", "act.type", "", "hello world"},
		{"press escape", "display", "act.key", "esc", ""},
		{"press ctrl+c", "display", "act.key", "c", ""},
		{"hit alt+f4", "display", "act.key", "f4", ""},
		{"press enter", "display", "act.key", "enter", ""},
		{"scroll down", "display", "act.scroll", "", ""},
		{"move the mouse to the menu", CMenu, "act.move", "", ""},
		{"dismiss the context menu", "desktop.context-menu", "act.close", "", ""},
	}
	for _, c := range cases {
		res := ResolveLocal(g, c.text)
		if res == nil || res.ConceptID != c.concept || res.ActionID != c.action {
			t.Errorf("%q → %+v, want %s/%s", c.text, res, c.concept, c.action)
			continue
		}
		if key, _ := res.Params["key"].(string); key != c.key {
			t.Errorf("%q key = %q, want %q", c.text, key, c.key)
		}
		if tp, _ := res.Params["text"].(string); tp != c.textParam {
			t.Errorf("%q text = %q, want %q", c.text, tp, c.textParam)
		}
	}
	if res := ResolveLocal(g, "press ctrl+c"); res != nil {
		if mods, _ := res.Params["mods"].([]string); len(mods) != 1 || mods[0] != "ctrl" {
			t.Errorf("mods = %v", mods)
		}
	}
	if res := ResolveLocal(g, "write a poem about the sea"); res != nil {
		t.Errorf("unrelated request resolved: %+v", res)
	}
	// Typing into nothing in particular is only accepted with a quoted text.
	if res := ResolveLocal(g, "type hello"); res != nil {
		t.Errorf("unfocused typing without quotes resolved: %+v", res)
	}
	if res := ResolveLocal(g, `type "hello"`); res == nil || res.ActionID != "act.type" || res.Params["text"] != "hello" {
		t.Errorf("quoted typing must resolve: %+v", res)
	}
	if res := ResolveLocal(g, ""); res != nil {
		t.Errorf("empty request resolved: %+v", res)
	}
}

func TestPlans(t *testing.T) {
	s := newTestSpace(t)
	menu := s.Plans("act.close", CMenu)
	if len(menu) != 2 || menu[0].Primitive != "act.key" || menu[0].Params["key"] != "esc" || menu[1].Params["where"] != "outside" {
		t.Fatalf("closing a menu: %+v", menu)
	}
	win := s.Plans("act.close", CWindow)
	if len(win) != 2 || win[0].Primitive != "act.click" || win[0].Params["target"] != "desktop.window-button.close" || win[1].Params["key"] != "alt+f4" {
		t.Fatalf("closing a window: %+v", win)
	}
	// Opening the applications button: only the generic way (click); the
	// double-click way is written for icons only.
	if p := s.Plans("act.open", CApplicationsButton); len(p) != 1 || p[0].Primitive != "act.click" {
		t.Fatalf("opening the applications button: %+v", p)
	}
	// Opening an icon: the way written for icons comes before the generic one.
	if p := s.Plans("act.open", CIcon); len(p) != 2 || p[0].Primitive != "act.double-click" || p[1].Primitive != "act.click" {
		t.Fatalf("opening an icon: %+v", p)
	}
	if p := s.Plans(CAbstractActClick, CWindow); len(p) != 1 || p[0].Primitive != CAbstractActClick || p[0].P != 1 {
		t.Fatalf("a primitive is its own plan: %+v", p)
	}
	if p := s.Plans("act.minimize", CWindow); len(p) != 1 || p[0].Params["target"] != "desktop.window-button.minimize" {
		t.Fatalf("minimizing a window: %+v", p)
	}
	// Ways that need a concept that is not on screen are skipped at run time.
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t", Request: "open the file manager", NoSentinel: true})
	res := &Resolution{ConceptID: "desktop.file-manager", ActionID: "act.open"}
	usable := r.usablePlans(s.Plans("act.open", "desktop.file-manager"), res, "desktop.file-manager")
	for _, p := range usable {
		if p.Requires != "" {
			t.Fatalf("way needing %s must be skipped while it is absent: %+v", p.Requires, usable)
		}
	}
	if len(usable) == 0 {
		t.Fatalf("the generic way must remain: %+v", s.Plans("act.open", "desktop.file-manager"))
	}
}

func TestBenchmarkProbers(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	set := &SampleSet{Samples: []LabeledSample{{Name: "synth", Image: img, Labels: map[string][]Rect{
		"desktop.panel":        {{0, 0, 1920, 27}},
		"desktop.panel-button": {{0, 0, 111, 27}},
	}}}}
	scores, err := s.BenchmarkProbers(context.Background(), set)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]ProberScore{}
	for _, sc := range scores {
		byKey[sc.ProberID+"|"+sc.ConceptID] = sc
	}
	if sc := byKey["pixel.panel|desktop.panel"]; sc.F1() < 0.9 {
		t.Fatalf("panel score = %+v", sc)
	}
	if sc := byKey["pixel.panel-items|desktop.panel-button"]; sc.F1() < 0.9 || sc.Runs == 0 {
		t.Fatalf("panel-items score = %+v", sc)
	}
	if FormatScoreTable(scores) == "" {
		t.Fatal("empty table")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	s := newTestSpace(t)
	e := mustEdge(t, s, CApplicationsButton, RelRequires, CLabel)
	s.Learn(e, "ocr.text", true)
	s.envStats["panel.top"] = 0.77
	s.statDirty["panel.top"] = true
	s.RecordOutcome("pixel.panel", CPanel, true)
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	learned, err := s.store.LoadLearned("1920x1080")
	if err != nil || learned[e.ID].Successes != 1 {
		t.Fatalf("learned = %+v, %v", learned, err)
	}
	stats, err := s.store.LoadEnvStats("1920x1080")
	if err != nil || stats["panel.top"] != 0.77 {
		t.Fatalf("stats = %+v, %v", stats, err)
	}
	scores, err := s.store.LoadScores()
	if err != nil || len(scores) != 1 || scores[0].TP != 1 {
		t.Fatalf("scores = %+v, %v", scores, err)
	}
}

func TestPrototypeRecognizesLearnedPattern(t *testing.T) {
	s := newTestSpace(t)
	// A screen with two icon+text items: one at the left (applications) and
	// an identical-looking decoy at the right end. Structure alone cannot
	// tell them apart (both are icon + text); the learned pixel pattern can.
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	decoy := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img // icon+text at x=2..108 on the panel color
	for y := 0; y < 26; y++ {
		for x := 2; x < 110; x++ {
			img.Set(x+1700, y, decoy.At(x, y))
		}
	}
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	insts := s.NewEvaluator(obs).Evaluate(context.Background(), CApplicationsButton, 8)
	if len(insts) == 0 || !insts[0].Identified || insts[0].Rect.X0 > 20 {
		t.Fatalf("structural recognition should prefer the left-end item: %+v", insts)
	}
	// Learn the prototype from the confirmed instance's content (the same
	// content rect the panel-item prober reports and later matches against).
	px := &Pixels{obs: obs, prober: "pixel.prototype"}
	content, ok := rectFromDetails(insts[0].Anchor.Details)
	if !ok {
		t.Fatalf("anchor has no content rect: %+v", insts[0].Anchor.Details)
	}
	if _, err := s.CapturePrototype(CApplicationsButton, px, content); err != nil {
		t.Fatal(err)
	}
	// Now the same pattern sits at the right end only: structure (left-end)
	// fails, but the prototype anchors the concept with high confidence.
	img2 := newSynthScreen(1920, 1080).withPanel().img
	for y := 0; y < 26; y++ {
		for x := 2; x < 110; x++ {
			img2.Set(x+1700, y, decoy.At(x, y))
		}
	}
	obs2 := s.NewObservation(img2, "", image.Pt(960, 540), true, 0)
	insts2 := s.NewEvaluator(obs2).Evaluate(context.Background(), CApplicationsButton, 8)
	var best *Instance
	for _, it := range insts2 {
		if best == nil || it.Posterior > best.Posterior {
			best = it
		}
	}
	if best == nil || !best.Identified || best.Anchor.ProberID != "pixel.prototype" || best.Rect.X0 < 1600 {
		t.Fatalf("prototype should recognize the moved pattern: %+v", best)
	}
	if nccVal := best.Anchor.DetailFloat("ncc"); nccVal < 0.9 {
		t.Fatalf("ncc = %v", nccVal)
	}
	// Prototypes survive a reload of the environment.
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.store.LoadPrototypes("1920x1080")
	if err != nil || len(loaded) != 1 {
		t.Fatalf("loaded prototypes = %+v, %v", loaded, err)
	}
}

func TestPersistenceWithoutEntropySpike(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	rn := NewRunner(RunnerDeps{Space: s, TaskID: "t", Request: "open applications menu", NoSentinel: true, Capture: func(ctx context.Context) (image.Image, error) { return img, nil }})
	ctx := context.Background()
	_ = rn.observe(ctx, true)
	first := rn.Episode().OnScreen
	if len(first) == 0 {
		t.Fatal("nothing recognized on the first observation")
	}
	frame1 := rn.s.LatestFrame()
	_ = rn.observe(ctx, true)
	second := rn.Episode().OnScreen
	frame2 := rn.s.LatestFrame()
	if len(second) != len(first) {
		t.Fatalf("active concepts should persist: %d → %d", len(first), len(second))
	}
	if second[0].Confirmations < 2 || second[0].FirstSeen.IsZero() || second[0].LastSeen.Before(second[0].FirstSeen) {
		t.Fatalf("persistence metadata = first %v last %v confirmations %d", second[0].FirstSeen, second[0].LastSeen, second[0].Confirmations)
	}
	// The unchanged frame was not re-probed: far fewer pixel reads than the first.
	if frame2.PixelsProbed() >= frame1.PixelsProbed()/2 {
		t.Fatalf("stable frame re-probed: %d vs %d pixels", frame2.PixelsProbed(), frame1.PixelsProbed())
	}
	for _, e := range rn.Episode().Timeline {
		if e.Type == "persist" {
			return
		}
	}
	t.Fatal("no persistence event")
}

func TestSentinelEntropyReportAndTuning(t *testing.T) {
	s := newTestSpace(t)
	frames := []image.Image{
		newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img,
		newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img,
		newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withMenu().img,
	}
	idx := 0
	capture := func(ctx context.Context) (image.Image, error) {
		img := frames[min(idx, len(frames)-1)]
		idx++
		return img, nil
	}
	s.StartSentinel(capture, SentinelConfig{Interval: 5 * time.Millisecond, MinInterval: 2 * time.Millisecond, MaxInterval: 40 * time.Millisecond, Cols: 12, Rows: 8, Spike: 0.08})
	t.Cleanup(s.StopSentinel)
	reports := make(chan EntropyReport, 16)
	unsub := s.SubscribeEntropy(func(r EntropyReport) { reports <- r })
	defer unsub()
	var spiked, stable *EntropyReport
	deadline := time.After(3 * time.Second)
	for spiked == nil || stable == nil {
		select {
		case r := <-reports:
			if r.Focus != "" {
				continue
			}
			cp := r
			if r.Spikes > 0 && r.Mean > 0.05 {
				spiked = &cp
			} else if r.Spikes == 0 && r.Max == 0 {
				stable = &cp
			}
		case <-deadline:
			t.Fatalf("sentinel reports missing: spiked=%v stable=%v", spiked, stable)
		}
	}
	if len(spiked.Cells) != 96 {
		t.Fatalf("cells = %d, want 96", len(spiked.Cells))
	}
	// The menu appeared at the top-left: the spike must be localized there.
	hot := 0
	for _, c := range spiked.Cells {
		if c.Spike && c.Rect.X0 < 600 && c.Rect.Y0 < 600 {
			hot++
		}
	}
	if hot == 0 {
		t.Fatalf("spike not localized at the menu: %+v", spiked.Cells[:12])
	}
	if stable.Next <= stable.Interval {
		t.Fatalf("a stable screen should slow probing down: %s → %s", stable.Interval, stable.Next)
	}
	if spiked.Next >= spiked.Interval {
		t.Fatalf("a spike should speed probing up: %s → %s", spiked.Interval, spiked.Next)
	}
	// Focus watcher on a region.
	sent := s.sentinel
	sent.AddFocus("menu-area", Rect{0, 27, 520, 540}, time.Millisecond)
	if foci := sent.Foci(); len(foci) != 1 {
		t.Fatalf("foci = %+v", foci)
	}
}

func TestStaticMenuRecognition(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withOpenMenu().img
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	insts := s.NewEvaluator(obs).Evaluate(context.Background(), CMenu, 8)
	var best *Instance
	for _, it := range insts {
		if best == nil || it.Posterior > best.Posterior {
			best = it
		}
	}
	if best == nil || !best.Identified {
		for _, it := range insts {
			t.Logf("candidate %+v p=%.2f identified=%v anchor=%s", it.Rect, it.Posterior, it.Identified, it.Anchor.ProberID)
		}
		t.Fatalf("an open menu must be recognized from pixels alone (no frame difference)")
	}
	if best.Rect.X0 > 10 || best.Rect.X1 < 150 || best.Rect.Y0 > 40 || best.Rect.Y1 < 280 {
		t.Fatalf("menu rect = %+v", best.Rect)
	}
	if best.Anchor.DetailString("static") != "true" && best.Anchor.ProberID != "pixel.popup" {
		t.Fatalf("menu must come from the static prober: %+v", best.Anchor)
	}
	// A full observation probes a small share of the screen only.
	if share := float64(obs.PixelsProbed()) / float64(obs.W*obs.H); share > 0.05 {
		t.Fatalf("probed %.1f%% of the screen", share*100)
	}
}

func TestRunnerClosesMenu(t *testing.T) {
	s := newTestSpace(t)
	open := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withOpenMenu().img
	closed := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{open, closed}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-close", Request: "close a menu", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	// The way came from the graph: closing a menu is done with the Escape key.
	if len(act.keys) != 1 || act.keys[0] != "esc" || len(act.clicks) != 0 {
		t.Fatalf("keys = %v clicks = %v", act.keys, act.clicks)
	}
	ep := r.Episode()
	if ep.Target == nil || ep.Target.ConceptID != CMenu || ep.Target.ActionID != "act.close" {
		t.Fatalf("target = %+v", ep.Target)
	}
	if len(ep.Expectations) != 1 || !ep.Expectations[0].Gone || ep.Expectations[0].Status != "met" {
		t.Fatalf("expectations = %+v", ep.Expectations)
	}
	if len(ep.Plans) != 2 {
		t.Fatalf("plans = %+v", ep.Plans)
	}
}

func TestRunnerClosesWindowThroughItsButton(t *testing.T) {
	s := newTestSpace(t)
	win := Rect{400, 200, 1200, 800}
	before := newSynthScreen(1920, 1080).withWindow(win).img
	after := newSynthScreen(1920, 1080).img
	obs := s.NewObservation(before, "", image.Pt(960, 540), true, 0)
	window := s.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 8)
	var w *Instance
	for _, it := range window {
		if w == nil || it.Posterior > w.Posterior {
			w = it
		}
	}
	if w == nil || !w.Identified || w.Rect.IoU(win) < 0.8 {
		t.Fatalf("window not recognized: %+v", w)
	}
	headers := s.NewEvaluator(obs).Evaluate(context.Background(), "desktop.window-header", 8)
	if len(headers) == 0 || !headers[0].Identified || headers[0].Rect.Y1 != win.Y0+28 {
		t.Fatalf("header = %+v", headers)
	}
	closes := s.NewEvaluator(obs).Evaluate(context.Background(), "desktop.window-button.close", 8)
	var close *Instance
	for _, it := range closes {
		if close == nil || it.Posterior > close.Posterior {
			close = it
		}
	}
	if close == nil || !close.Identified || close.Rect.X1 < win.X1-40 || close.Rect.Y0 != win.Y0 {
		for _, it := range closes {
			t.Logf("button %+v p=%.2f ident=%v %s", it.Rect, it.Posterior, it.Identified, it.RejectReason)
		}
		t.Fatalf("close button not recognized: %+v", close)
	}
	// "close the window": the graph says the way is clicking the close button.
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before, after}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-win", Request: "close the window", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	if len(act.clicks) != 1 || !close.Rect.ContainsPoint(act.clicks[0][0], act.clicks[0][1]) || len(act.keys) != 0 {
		t.Fatalf("clicks = %v keys = %v (close button at %+v)", act.clicks, act.keys, close.Rect)
	}
	// The summary goes into the task's detail; the card keeps the prompt.
	if !strings.Contains(rep.detail, "close by click on close button") || rep.detail == "close the window" {
		t.Fatalf("task detail = %q", rep.detail)
	}
}

func TestRunnerRightClickOpensContextMenu(t *testing.T) {
	s := newTestSpace(t)
	icon := Rect{100, 100, 148, 148}
	before := newSynthScreen(1920, 1080).withDesktopIcon(icon).img
	after := newSynthScreen(1920, 1080).withDesktopIcon(icon).img
	drawMenu(after, Rect{150, 150, 330, 400})
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before, after}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-ctx", Request: "right click the icon", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	if len(act.rightClicks) != 1 || !icon.ContainsPoint(act.rightClicks[0][0], act.rightClicks[0][1]) {
		t.Fatalf("right clicks = %v", act.rightClicks)
	}
	ep := r.Episode()
	if ep.Target == nil || ep.Target.ConceptID != CIcon || ep.Target.ActionID != "act.right-click" {
		t.Fatalf("target = %+v", ep.Target)
	}
	if len(ep.Expectations) != 1 || ep.Expectations[0].ConceptID != "desktop.context-menu" || ep.Expectations[0].Status != "met" {
		t.Fatalf("expectations = %+v", ep.Expectations)
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	db := filepath.Join(t.TempDir(), "concept-space.db")
	s1, err := Open(db, "1920x1080")
	if err != nil {
		t.Fatal(err)
	}
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().img
	after := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withMenu().img
	src := &frameSource{frames: []image.Image{before, after}}
	act := &fakeActuator{advance: src.advance}
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s1, TaskID: "task-p", Request: "open applications menu", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.message)
	}
	if err := s1.Close(); err != nil {
		t.Fatal(err)
	}
	// A new process (after "docker compose down" and "up") opens the same file.
	s2, err := Open(db, "1920x1080")
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if len(s2.prototypes[CApplicationsButton]) < 1 {
		t.Fatalf("prototypes lost: %+v", s2.prototypes)
	}
	if p := s2.EdgeProb(mustEdge(t, s2, CApplicationsButton, RelRequires, CLabel)); p <= 0.7 {
		t.Fatalf("learned probability lost: %v", p)
	}
	if eps := s2.RecentEpisodes(10); len(eps) != 1 || eps[0].Status != executionengine.StatusCompleted {
		t.Fatalf("episodes lost: %+v", eps)
	}
	if st := s2.envStats["panel.top"]; st < 0.9 {
		t.Fatalf("environment statistics lost: %v", st)
	}
}

func TestLemmatizationAndAssociation(t *testing.T) {
	g := SeedGraph()
	cases := []struct {
		text, concept, action string
	}{
		{"open the files", "desktop.file-manager", "act.open"},                        // files → file; the file manager shows files
		{"open my home folder", "desktop.file-manager", "act.open"},                   // folder is shown by the file manager
		{"opening the file manager", "desktop.file-manager", "act.open"},              // opening → open
		{"show me a website", "desktop.web-browser", "act.open"},                      // a web page is shown by the browser
		{"minimizing the windows", CWindow, "act.minimize"},                           // minimizing → minimize, windows → window
		{"close all the menus", CMenu, "act.close"},                                   // menus → menu
		{"double-clicking the directory", "desktop.file-manager", "act.double-click"}, // directory is a folder
		{"scrolling", "display", "act.scroll"},
	}
	for _, c := range cases {
		res := ResolveLocal(g, c.text)
		if res == nil || res.ConceptID != c.concept || res.ActionID != c.action {
			t.Errorf("%q → %+v, want %s/%s", c.text, res, c.concept, c.action)
		}
	}
	// Unknown words are never mangled into known ones.
	if res := ResolveLocal(g, "open the blah"); res == nil || res.ActionID != "act.open" || res.ConceptID != "display" {
		t.Errorf("unknown object: %+v", res)
	}
}

func TestResultAsObjectInversion(t *testing.T) {
	g := SeedGraph()
	res := ResolveLocal(g, "right click context menu")
	if res == nil || res.ConceptID != "desktop.context-menu" || res.ActionID != "act.right-click" {
		t.Fatalf("resolution = %+v", res)
	}
	if res.ActOn != "desktop" {
		t.Fatalf("the context menu is what a right click on the desktop produces; actOn = %q (%s)", res.ActOn, res.Reason)
	}
	// When the object is named too, that object is acted on.
	res = ResolveLocal(g, "right click the icon for a context menu")
	if res == nil || res.ActOn != CIcon {
		t.Fatalf("named object must be acted on: %+v", res)
	}
}

func TestUnknownRepresentativeIsNotGuessed(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withDesktopIcon(Rect{100, 100, 148, 148}).withDesktopIcon(Rect{300, 100, 348, 148}).img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t-fm", Request: "open file manager", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return img, nil }, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusBroken {
		t.Fatalf("status = %s (%s)", rep.status, rep.detail)
	}
	// Nothing may be clicked when no icon is known to be the file manager.
	if len(act.clicks)+len(act.doubleClick)+len(act.rightClicks)+len(act.keys) != 0 {
		t.Fatalf("acted without knowing the representative: %+v", act)
	}
	if !strings.Contains(rep.detail, "known to be the file manager") || !strings.Contains(rep.detail, "2 icon") {
		t.Fatalf("reason must say what is unknown and what was seen: %q", rep.detail)
	}
}

func TestTaughtRepresentativeOpensProgram(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withDesktopIcon(Rect{100, 100, 148, 148}).withDesktopIcon(Rect{300, 100, 348, 148}).img
	// Teaching: "this icon is the file manager" (a labeled example).
	if err := s.Teach("desktop.file-manager", before, Rect{96, 96, 144, 160}); err != nil {
		t.Fatal(err)
	}
	after := newSynthScreen(1920, 1080).withDesktopIcon(Rect{100, 100, 148, 148}).withDesktopIcon(Rect{300, 100, 348, 148}).withWindow(Rect{400, 200, 1200, 800}).img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before, after}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t-fm2", Request: "open file manager", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.detail)
	}
	// Icons are opened with a double click, on the taught icon only.
	taught := Rect{96, 96, 144, 160}
	if len(act.doubleClick) != 1 || !taught.Pad(4).ContainsPoint(act.doubleClick[0][0], act.doubleClick[0][1]) {
		t.Fatalf("double clicks = %v clicks = %v", act.doubleClick, act.clicks)
	}
	ep := r.Episode()
	if ep.Target.ConceptID != "desktop.file-manager" || ep.Expectations[0].ConceptID != CWindow || ep.Expectations[0].Status != "met" {
		t.Fatalf("target = %+v expectations = %+v", ep.Target, ep.Expectations)
	}
	// Success also taught what the resulting window looks like, so the open
	// program can be found again later (to close it).
	if n := s.countPrototypes("desktop.file-manager"); n < 2 {
		t.Fatalf("prototypes after success = %d", n)
	}
}

func TestImportSamplesTeaches(t *testing.T) {
	s := newTestSpace(t)
	dir := t.TempDir()
	img := newSynthScreen(1920, 1080).withDesktopIcon(Rect{100, 100, 148, 148}).img
	if err := SaveSamplePNG(filepath.Join(dir, "a.png"), img); err != nil {
		t.Fatal(err)
	}
	labels := `{"samples":[{"image":"a.png","labels":{"desktop.file-manager":[{"x0":96,"y0":96,"x1":144,"y1":160}],"no-such-concept":[{"x0":0,"y0":0,"x1":10,"y1":10}]}}]}`
	if err := os.WriteFile(filepath.Join(dir, "labels.json"), []byte(labels), 0o644); err != nil {
		t.Fatal(err)
	}
	n, err := s.ImportSamples(dir)
	if err != nil || n != 1 {
		t.Fatalf("imported %d, %v", n, err)
	}
	if s.countPrototypes("desktop.file-manager") != 1 {
		t.Fatal("pattern not learned")
	}
	// Importing again does not duplicate a near-identical pattern.
	if n, _ := s.ImportSamples(dir); n != 0 {
		t.Fatalf("second import learned %d duplicates", n)
	}
}

func TestDockIsAPanelWithLaunchers(t *testing.T) {
	img := newSynthScreen(1920, 1080).img
	fill(img, Rect{807, 1031, 1113, 1080}, panelColor)
	for i, x := range []int{812, 869, 922, 966, 1014, 1070} {
		col := []color.RGBA{iconBlue, iconDark, iconBlue, green, orange, red}[i]
		fill(img, Rect{x, 1038, x + 36, 1074}, col)
	}
	obs := NewObservation(1, img, nil)
	var dock *Evidence
	for _, e := range probe(t, &panelProber{}, obs, Scope{}) {
		if e.Rect.Y0 > 1000 {
			dock = e
		}
	}
	if dock == nil || dock.Rect.X0 > 812 || dock.Rect.X1 < 1108 || dock.Rect.Y0 > 1034 {
		t.Fatalf("dock not found as a panel: %+v", dock)
	}
	items := probe(t, &panelItemsProber{}, obs, Scope{Rect: dock.Rect, Anchor: dock})
	if len(items) != 6 {
		t.Fatalf("dock launchers = %d: %+v", len(items), items)
	}
}

func TestCloseProgramThroughItsWindowNotItsIcon(t *testing.T) {
	s := newTestSpace(t)
	icon := Rect{100, 100, 148, 148}
	win := Rect{400, 200, 1200, 800}
	withWindow := newSynthScreen(1920, 1080).withDesktopIcon(icon).withWindow(win).img
	withoutWindow := newSynthScreen(1920, 1080).withDesktopIcon(icon).img
	// Taught: this icon is the file manager, and this window is the file manager's.
	_ = s.Teach("desktop.file-manager", withoutWindow, Rect{96, 96, 144, 160})
	_ = s.Teach("desktop.file-manager", withWindow, win)

	// The program is running: it is closed through its window's close button.
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{withWindow, withoutWindow}}
	act.advance = src.advance
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t-close-fm", Request: "close the file manager", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep.status, rep.detail)
	}
	if len(act.clicks) != 1 || !win.ContainsPoint(act.clicks[0][0], act.clicks[0][1]) || len(act.keys) != 0 {
		t.Fatalf("clicks = %v keys = %v (the window's close button must be clicked, nothing else)", act.clicks, act.keys)
	}
	if !strings.Contains(rep.detail, "close by click on close button") {
		t.Fatalf("detail = %q", rep.detail)
	}

	// The program is not running: nothing may be sent to the desktop (Alt+F4
	// with no window focused would log the session out).
	act2 := &fakeActuator{}
	rep2 := &fakeReporter{}
	src2 := &frameSource{frames: []image.Image{withoutWindow}}
	act2.advance = src2.advance
	r2 := NewRunner(RunnerDeps{Space: s, TaskID: "t-close-fm2", Request: "close the file manager", Reporter: rep2, Actuator: act2, NoSentinel: true,
		Capture: src2.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	if err := r2.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rep2.status != executionengine.StatusBroken {
		t.Fatalf("status = %s (%s)", rep2.status, rep2.detail)
	}
	if len(act2.clicks)+len(act2.keys)+len(act2.doubleClick)+len(act2.rightClicks) != 0 {
		t.Fatalf("acted without a window: %+v", act2)
	}
	if !strings.Contains(rep2.detail, "no window of the file manager on screen") {
		t.Fatalf("detail = %q", rep2.detail)
	}
}

func TestPropertyRequests(t *testing.T) {
	g := SeedGraph()
	cases := []struct {
		text, concept, action, property, value string
	}{
		{"change background to orange", "background", "act.set", "color", "color.orange"},
		{"set the wallpaper to blue", "desktop.wallpaper", "act.set", "color", "color.blue"},
		{"make the background black", "background", "act.set", "color", "color.black"},
		{"change the desktop background to red", "desktop.wallpaper", "act.set", "color", "color.red"},
	}
	for _, c := range cases {
		res := ResolveLocal(g, c.text)
		if res == nil || res.ConceptID != c.concept || res.ActionID != c.action || res.Params["property"] != c.property || res.Params["value"] != c.value {
			t.Errorf("%q → %+v, want %s/%s %s=%s", c.text, res, c.concept, c.action, c.property, c.value)
		}
	}
	// A property request is understood even when no way to satisfy it exists yet.
	s := newTestSpace(t)
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t-bg", Request: "change background to orange", Reporter: rep, Actuator: &fakeActuator{}, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }})
	_ = r.Run(context.Background())
	if rep.status != executionengine.StatusBroken || !strings.Contains(rep.detail, "understood") || !strings.Contains(rep.detail, "no way to set a property") {
		t.Fatalf("status = %s (%s)", rep.status, rep.detail)
	}
}

func TestLearnsFromDemonstration(t *testing.T) {
	s := newTestSpace(t)
	// A desktop with two launchers and nothing known about the terminal.
	withDock := func(open bool) image.Image {
		img := newSynthScreen(1920, 1080).img
		fill(img, Rect{807, 1031, 1113, 1080}, panelColor)
		for i, x := range []int{812, 869, 922, 966, 1014, 1070} {
			col := []color.RGBA{iconBlue, iconDark, iconBlue, green, orange, red}[i]
			fill(img, Rect{x, 1038, x + 36, 1074}, col)
		}
		if open {
			fill(img, Rect{400, 200, 1000, 700}, windowBody)
			fill(img, Rect{400, 200, 1000, 228}, windowHeader)
		}
		return img
	}
	act := &fakeActuator{}
	rep := &fakeReporter{}
	img := withDock(false)
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t-term", Request: "open terminal", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return img, nil }, RetryDelay: time.Millisecond})
	_ = r.Run(context.Background())
	if rep.status != executionengine.StatusBroken {
		t.Fatalf("status = %s (%s)", rep.status, rep.detail)
	}
	if !strings.Contains(rep.detail, "open it once yourself") || len(act.clicks)+len(act.doubleClick)+len(act.keys) != 0 {
		t.Fatalf("detail = %q actions = %+v", rep.detail, act)
	}
	if target, ok := s.PendingDemonstration(); !ok || target != "desktop.terminal" {
		t.Fatalf("no demonstration pending for the terminal: %q %v", target, ok)
	}

	// The user opens the terminal: the cursor rests on its launcher and a
	// window appears. The sentinel's frames are simulated here.
	s.SetCursorFunc(func() (image.Point, bool) { return image.Pt(887, 1055), true })
	before := s.NewObservation(withDock(false), "", image.Pt(887, 1055), true, 0)
	_ = s.CheckDemonstration(context.Background(), before) // nothing new yet
	if s.countPrototypes("desktop.terminal") != 0 {
		t.Fatal("learned before anything happened")
	}
	after := s.NewObservation(withDock(true), "", image.Pt(887, 1055), true, 0)
	if !s.CheckDemonstration(context.Background(), after) {
		t.Fatal("the demonstration was not learned")
	}
	if s.countPrototypes("desktop.terminal") < 2 {
		t.Fatalf("prototypes = %+v (launcher and window expected)", s.prototypes)
	}
	if _, ok := s.PendingDemonstration(); ok {
		t.Fatal("demonstration still pending after learning")
	}

	// Now the engine opens the terminal itself: a single click on the launcher.
	act2 := &fakeActuator{}
	rep2 := &fakeReporter{}
	frames := &frameSource{frames: []image.Image{withDock(false), withDock(true)}}
	act2.advance = frames.advance
	r2 := NewRunner(RunnerDeps{Space: s, TaskID: "t-term2", Request: "open terminal", Reporter: rep2, Actuator: act2, NoSentinel: true,
		Capture: frames.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	_ = r2.Run(context.Background())
	if rep2.status != executionengine.StatusCompleted {
		t.Fatalf("status = %s (%s)", rep2.status, rep2.detail)
	}
	launcher := Rect{866, 1032, 910, 1080}
	if len(act2.clicks) != 1 || !launcher.Pad(2).ContainsPoint(act2.clicks[0][0], act2.clicks[0][1]) {
		t.Fatalf("clicks = %v (the terminal launcher must be clicked)", act2.clicks)
	}
}
