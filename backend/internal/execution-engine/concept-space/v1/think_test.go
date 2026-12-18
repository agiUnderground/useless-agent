package conceptspace

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"
)

// Something that does not exist cannot be shown on a desktop: the request
// is refused from the concept space itself, before anything is tried.
func TestRealismRefusesTheImpossible(t *testing.T) {
	s := newTestSpace(t)
	rep := &fakeReporter{}
	act := &fakeActuator{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "dino", Request: "show me a real dinosaur", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
	_ = r.Run(context.Background())
	if rep.status == "" || !strings.Contains(rep.detail, "does not exist") {
		t.Fatalf("status = %q (%q), want a refusal from the concept space", rep.status, rep.detail)
	}
	if len(act.clicks)+len(act.keys)+len(act.commands) != 0 {
		t.Fatalf("acted on an impossible request: %+v", act)
	}
}

// A critical action is not done on a bare request; it is done when the
// person says so explicitly.
func TestCriticalNeedsConfirmation(t *testing.T) {
	s := newTestSpace(t)
	rep := &fakeReporter{}
	act := &fakeActuator{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "shutdown", Request: "shut down the computer", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
	_ = r.Run(context.Background())
	if !strings.Contains(rep.detail, "critical") || !strings.Contains(rep.detail, "confirmation") {
		t.Fatalf("a critical request was not refused with a reason: %q", rep.detail)
	}
	if !confirmed("yes, shut down the computer for sure") || confirmed("shut down the computer") {
		t.Fatal("confirmation words misread")
	}
}

// "close everything" closes every window on screen, not the desktop.
func TestCloseEverything(t *testing.T) {
	s := newTestSpace(t)
	before := newSynthScreen(1920, 1080).withPanel().withWindow(Rect{400, 200, 1200, 800}).withWindow(Rect{100, 500, 500, 900}).img
	after := newSynthScreen(1920, 1080).withPanel().withWindow(Rect{100, 500, 500, 900}).img
	closed := newSynthScreen(1920, 1080).withPanel().img
	src := &frameSource{frames: []image.Image{before, after, after, closed}}
	act := &fakeActuator{advance: src.advance}
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "close-all", Request: "close everything", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	_ = r.Run(context.Background())
	if rep.status != "completed" {
		t.Fatalf("status = %q (%q)", rep.status, rep.detail)
	}
	if len(act.clicks)+len(act.keys) < 2 {
		t.Fatalf("two windows needed closing: %+v", act)
	}
}

// A window without a header is still a window: it covers the desktop.
func TestCoverProberFindsHeaderlessWindows(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).img
	// A big uniform patch of another color, with text lines in it, no header.
	fill(img, Rect{600, 300, 1500, 900}, windowBody)
	for i := 0; i < 6; i++ {
		fill(img, Rect{640, 340 + i*60, 1400, 352 + i*60}, textDark)
	}
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	_ = s.ensureEvidence(context.Background(), obs, CWindow, 0)
	var found *Instance
	coverEvidence := 0
	for _, e := range obs.Evidence(CWindow) {
		if e.ProberID == "pixel.cover" {
			coverEvidence++
		}
	}
	for _, inst := range s.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 8) {
		if inst.Identified && inst.Rect.X0 <= 620 && inst.Rect.X1 >= 1400 {
			found = inst
		}
	}
	if coverEvidence == 0 || found == nil {
		t.Fatalf("headerless window not found (cover evidence %d, instance %+v)", coverEvidence, found)
	}
}

// "the window at the top left corner" picks the instance that is there.
func TestLocationPicksTheInstance(t *testing.T) {
	s := newTestSpace(t)
	img := newSynthScreen(1920, 1080).withPanel().withWindow(Rect{1200, 700, 1800, 1000}).withWindow(Rect{60, 120, 700, 600}).img
	res := ResolveLocal(s.Graph(), "close the window at the top left corner")
	if res == nil || res.Params["where"] != "top-left" {
		t.Fatalf("location not read from the request: %+v", res)
	}
	rep := &fakeReporter{}
	src := &frameSource{frames: []image.Image{img, img}}
	act := &fakeActuator{advance: src.advance}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "where", Request: "close the window at the top left corner", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	_ = r.Run(context.Background())
	if len(act.clicks) == 0 {
		t.Fatalf("no click: %q", rep.detail)
	}
	if act.clicks[0][0] > 700 || act.clicks[0][1] > 600 {
		t.Fatalf("clicked the wrong window: %v", act.clicks)
	}
}

func TestToolSubstitution(t *testing.T) {
	s := newTestSpace(t)
	r := NewRunner(RunnerDeps{Space: s, TaskID: "t", Request: "download", Reporter: &fakeReporter{}, Actuator: &fakeActuator{}, NoSentinel: true})
	cmd, err := r.fillCommand(&Resolution{}, "{downloader} -L -o {file} {url}")
	if err != nil || !strings.Contains(cmd, "-L") {
		t.Fatalf("downloader substitution failed: %q %v", cmd, err)
	}
	if _, err := r.fillCommand(&Resolution{}, "{installer} install -y {name}"); err != nil && !strings.Contains(err.Error(), "package manager") {
		t.Fatalf("installer substitution: %v", err)
	}
	if pickTool([]string{"no-such-tool-xyz"}) != "" {
		t.Fatal("an absent tool was picked")
	}
}

func TestConceptMemoryAndWorldTimeline(t *testing.T) {
	g := SeedGraph()
	mem := NewConceptMemory()
	t0 := time.Now()

	// Frame 1: window appears.
	w1 := &Instance{ID: "i1", ConceptID: CWindow, ConceptName: "window", Rect: Rect{100, 100, 700, 500}, Posterior: 0.92, Identified: true}
	mem.SyncObservation(t0, []*Instance{w1}, g)
	if got := mem.Present(CWindow, g); len(got) != 1 || got[0].State != "present" {
		t.Fatalf("present after appear = %+v", got)
	}

	// Action recorded, then window moves.
	actSeq := mem.RecordAction(CWindow, "window", "drag window")
	w1Moved := &Instance{ID: "i2", ConceptID: CWindow, ConceptName: "window", Rect: Rect{220, 150, 820, 550}, Posterior: 0.91, Identified: true}
	mem.SyncObservation(t0.Add(time.Second), []*Instance{w1Moved}, g)

	// Frame 3: window disappears.
	mem.SyncObservation(t0.Add(2*time.Second), nil, g)
	if got := mem.Present(CWindow, g); len(got) != 0 {
		t.Fatalf("expected 0 present after close, got %+v", got)
	}
	if rem := mem.Remembered(CWindow, g); rem == nil || rem.State != "gone" {
		t.Fatalf("remembered = %+v", rem)
	}

	// Facts and snapshot.
	mem.SetFact("installed:spotify", "program", false, 1.0, "probe", time.Minute)
	if f, ok := mem.GetFact("installed:spotify"); !ok || f.Value != false {
		t.Fatalf("fact = %+v, ok=%v", f, ok)
	}
	snap := mem.Snapshot()
	if snap == nil || len(snap.Timeline) < 4 {
		t.Fatalf("timeline too short: %+v", snap)
	}
	foundCausalMove := false
	for _, ev := range snap.Timeline {
		if ev.Kind == "moved" && ev.CauseSeq == actSeq {
			foundCausalMove = true
		}
	}
	if !foundCausalMove {
		t.Fatalf("expected causally-linked move event (causeSeq=%d), got %+v", actSeq, snap.Timeline)
	}
}
