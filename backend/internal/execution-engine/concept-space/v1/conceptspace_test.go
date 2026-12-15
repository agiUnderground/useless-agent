package conceptspace

import (
	"context"
	"image"
	"testing"
	"time"

	executionengine "useless-agent/internal/execution-engine"
)

// newTestSpace builds an in-memory space with the OCR stub.
func newTestSpace(t *testing.T) *Space {
	t.Helper()
	s, err := Open(":memory:", "1920x1080")
	if err != nil {
		t.Fatalf("open space: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	cfg := s.config
	cfg.OCR = ocrStub
	s.config = cfg
	return s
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
	if anchors := g.AnchorConcepts(CApplicationsButton); len(anchors) != 1 || anchors[0] != CPanelButton {
		t.Fatalf("anchors = %v", anchors)
	}
	if anchors := g.AnchorConcepts("desktop.button"); len(anchors) != 1 || anchors[0] != CPanelButton {
		t.Fatalf("general concept must borrow subclass probers: %v", anchors)
	}
}

func TestPanelAndItemsProbers(t *testing.T) {
	img := newSynthScreen(1920, 1080).withPanel().withApplicationsButton().withSystray().img
	obs := NewObservation(1, img, nil)

	panels, err := (&panelProber{}).Probe(context.Background(), obs, Scope{})
	if err != nil || len(panels) != 1 {
		t.Fatalf("panels = %v, %v", panels, err)
	}
	if panels[0].Rect != (Rect{0, 0, 1920, 27}) || panels[0].Conf < 0.9 {
		t.Fatalf("panel = %+v", panels[0])
	}

	items, err := (&panelItemsProber{}).Probe(context.Background(), obs, Scope{Rect: panels[0].Rect})
	if err != nil || len(items) < 3 {
		t.Fatalf("items = %v, %v", items, err)
	}
	if items[0].Rect != (Rect{0, 0, 111, 27}) {
		t.Fatalf("first item = %+v", items[0].Rect)
	}

	icons, err := (&iconProber{}).Probe(context.Background(), obs, Scope{Rect: items[0].Rect})
	if err != nil || len(icons) != 1 {
		t.Fatalf("icons = %v, %v", icons, err)
	}
	if icons[0].Conf < 0.8 {
		t.Fatalf("icon conf = %v", icons[0].Conf)
	}
	// A text-only item yields no icon.
	for _, it := range items[1:] {
		if it.Rect.X0 > 1500 {
			got, _ := (&iconProber{}).Probe(context.Background(), obs, Scope{Rect: it.Rect})
			for _, e := range got {
				if e.Conf > 0.6 {
					t.Fatalf("grey block should not be a confident icon: %+v", e)
				}
			}
		}
	}
}

func TestRegionsProberShapes(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().img
	// a ring: filled circle with a hole
	cx, cy, r, ir := 600, 500, 60, 35
	for y := cy - r; y <= cy+r; y++ {
		for x := cx - r; x <= cx+r; x++ {
			dx, dy := x-cx, y-cy
			d2 := dx*dx + dy*dy
			if d2 <= r*r && d2 >= ir*ir {
				img.SetRGBA(x, y, iconBlue)
			}
		}
	}
	obs := NewObservation(1, img, nil)
	evs, err := (&regionsProber{}).Probe(context.Background(), obs, Scope{})
	if err != nil {
		t.Fatal(err)
	}
	var rectFound, ringFound bool
	for _, e := range evs {
		if e.ConceptID == "geo.rectangle" && e.Rect.Y0 == 0 && e.Rect.H() >= 26 {
			rectFound = true
		}
		if e.ConceptID == "geo.ring" {
			ringFound = true
		}
	}
	if !rectFound || !ringFound {
		t.Fatalf("rectFound=%v ringFound=%v", rectFound, ringFound)
	}
	_ = s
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
	if labelItem == nil || labelItem.Status != StatusSatisfied || labelItem.Evidence[0].DetailString("text") != "Applications" {
		t.Fatalf("label item = %+v", labelItem)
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
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-1", Request: "open applications menu", Reporter: rep, Actuator: act,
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
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-2", Request: "click the applications button", Reporter: rep, Actuator: act,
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
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-3", Request: "open applications menu", Reporter: rep, Actuator: act, Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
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
	r := NewRunner(RunnerDeps{Space: s, TaskID: "task-4", Request: "write a poem about the sea", Reporter: rep, Actuator: &fakeActuator{}})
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
