package conceptspace

import (
	"context"
	"fmt"
	"image"
	"image/color"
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
	if anchors := g.AnchorConcepts("desktop.button"); len(anchors) != 1 || anchors[0] != CPanelButton {
		t.Fatalf("general concept must borrow subclass probers: %v", anchors)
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
	if len(evs) != 1 || evs[0].Conf < 0.8 {
		t.Fatalf("menu = %+v", evs)
	}
	tv, ok := evs[0].Details["test"].(TestView)
	if !ok || tv.Status != "confirmed" || tv.N == 0 {
		t.Fatalf("sequential test = %+v", evs[0].Details)
	}
	if r := evs[0].Rect; r.X0 > 10 || r.Y0 > 40 || r.X1 < 480 || r.Y1 < 500 {
		t.Fatalf("menu rect = %+v", r)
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
	subtasks map[int]string
	snaps    []*Snapshot
}

func (f *fakeReporter) UpdateTaskStatus(taskID, status, message string) {
	f.status, f.message = status, message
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
	clicks [][2]int
	err    error
}

func (a *fakeActuator) Click(ctx context.Context, x, y int) error {
	a.clicks = append(a.clicks, [2]int{x, y})
	return a.err
}
func (a *fakeActuator) MoveTo(ctx context.Context, x, y int) error      { return nil }
func (a *fakeActuator) TypeText(ctx context.Context, text string) error { return nil }
func (a *fakeActuator) TapKey(ctx context.Context, key string) error    { return nil }

// frameSource serves frames in order; the last one repeats.
type frameSource struct{ frames []image.Image }

func (f *frameSource) capture(ctx context.Context) (image.Image, error) {
	if len(f.frames) == 1 {
		return f.frames[0], nil
	}
	img := f.frames[0]
	f.frames = f.frames[1:]
	return img, nil
}

func TestRunnerClicksApplicationsButton(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	after := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().withMenu().img
	act := &fakeActuator{}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{before, after}}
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
	if ep.Target == nil || ep.Target.ConceptID != CApplicationsButton || ep.Target.ActionID != CAbstractActClick || ep.Target.By != "local" {
		t.Fatalf("target = %+v", ep.Target)
	}
	if len(ep.Expectations) != 1 || ep.Expectations[0].Status != "met" || ep.Expectations[0].ConceptID != CMenu {
		t.Fatalf("expectations = %+v", ep.Expectations)
	}
	if ep.Expectations[0].Test == nil || ep.Expectations[0].Test.Status != "confirmed" || ep.Expectations[0].ActualMs <= 0 {
		t.Fatalf("expectation test = %+v", ep.Expectations[0].Test)
	}
	// The confirmed pixel pattern becomes a prototype of the concept.
	if len(s.prototypes[CApplicationsButton]) != 1 {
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
	}{
		{"open applications menu", CApplicationsButton, CAbstractActClick},
		{"click the applications button", CApplicationsButton, CAbstractActClick},
		{"press the start menu please", CApplicationsButton, CAbstractActClick},
		{"Click on Linux", "linux", CAbstractActClick},
	}
	for _, c := range cases {
		res := ResolveLocal(g, c.text)
		if res == nil || res.ConceptID != c.concept || res.ActionID != c.action {
			t.Errorf("%q → %+v, want %s/%s", c.text, res, c.concept, c.action)
		}
	}
	if res := ResolveLocal(g, "write a poem about the sea"); res != nil {
		t.Errorf("unrelated request resolved: %+v", res)
	}
	if res := ResolveLocal(g, ""); res != nil {
		t.Errorf("empty request resolved: %+v", res)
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
	if err := s.CapturePrototype(CApplicationsButton, px, content); err != nil {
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
