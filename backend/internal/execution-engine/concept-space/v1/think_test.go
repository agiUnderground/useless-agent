package conceptspace

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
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

func TestCoreWorkflows(t *testing.T) {
	// 1. Launching an uninstalled app fails fast with a clear message and no UI clicks.
	t.Run("uninstalled_app", func(t *testing.T) {
		s := newTestSpace(t)
		rep := &fakeReporter{}
		act := &fakeActuator{}
		t0 := time.Now()
		r := NewRunner(RunnerDeps{Space: s, TaskID: "uninst", Request: "launch definitelynotinstalledxyz999", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
		_ = r.Run(context.Background())
		if !strings.Contains(rep.detail, "not installed") {
			t.Fatalf("expected 'not installed' refusal, got status=%q detail=%q", rep.status, rep.detail)
		}
		if len(act.clicks)+len(act.keys)+len(act.commands) != 0 {
			t.Fatalf("should not act for uninstalled app: %+v", act)
		}
		if time.Since(t0) > 2*time.Second {
			t.Fatalf("uninstalled app check took too long: %s", time.Since(t0))
		}
	})

	// 2. Close N windows closes exactly N out of 3 windows.
	t.Run("close_n_windows", func(t *testing.T) {
		s := newTestSpace(t)
		w1, w2, w3 := Rect{50, 80, 550, 480}, Rect{650, 80, 1150, 480}, Rect{1250, 80, 1750, 480}
		f0 := newSynthScreen(1920, 1080).withPanel().withWindow(w1).withWindow(w2).withWindow(w3).img
		f1 := newSynthScreen(1920, 1080).withPanel().withWindow(w2).withWindow(w3).img
		f2 := newSynthScreen(1920, 1080).withPanel().withWindow(w3).img
		src := &frameSource{frames: []image.Image{f0, f1, f1, f2, f2}}
		act := &fakeActuator{advance: src.advance}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "close-2", Request: "close 2 windows", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" {
			t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
		}
		if !strings.Contains(rep.detail, "closed 2 window") {
			t.Fatalf("expected 2 windows closed, got %q", rep.detail)
		}
	})

	// 3. Find file in filesystem finds it locally and caches in ConceptMemory.
	t.Run("find_in_filesystem", func(t *testing.T) {
		s := newTestSpace(t)
		dir := t.TempDir()
		sub := filepath.Join(dir, "nested")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(sub, "target_needle.txt")
		if err := os.WriteFile(target, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		rep := &fakeReporter{}
		act := &fakeActuator{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "find-fs", Request: "find target_needle.txt in " + dir, Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" || !strings.Contains(rep.detail, "target_needle.txt") {
			t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
		}
		if f, ok := s.Memory().GetFact("last.found"); !ok || !strings.Contains(strings.Join(f.Value.([]string), ","), target) {
			t.Fatalf("last.found not cached in memory: %+v", f)
		}
	})

	// 4. Create dir with name and path runs mkdir with exact case-preserving path.
	t.Run("create_dir_with_name_and_path", func(t *testing.T) {
		s := newTestSpace(t)
		dir := t.TempDir()
		rep := &fakeReporter{}
		act := &fakeActuator{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "mk-named", Request: "create dir with name My_Test_Dir in " + dir, Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: func(ctx context.Context) (image.Image, error) { return newSynthScreen(1920, 1080).img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, MaxTime: 3 * time.Second})
		_ = r.Run(context.Background())
		wantPath := filepath.Join(dir, "My_Test_Dir")
		found := false
		for _, c := range act.commands {
			if strings.Contains(c, "mkdir") && strings.Contains(c, wantPath) {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected mkdir for %q, got commands=%v detail=%q", wantPath, act.commands, rep.detail)
		}
	})
}

func TestElasticDesktopTasks(t *testing.T) {
	// 1. "select an icon of the folder on the screen" resolves to desktop.icon + act.select and clicks it.
	t.Run("select_folder_icon", func(t *testing.T) {
		s := newTestSpace(t)
		res := ResolveLocal(s.Graph(), "select an icon of the folder on the screen")
		if res == nil || (res.ActionID != "act.select" && res.ActionID != "act.click") || res.ConceptID != CIcon {
			t.Fatalf("select folder icon → %+v", res)
		}
		img0 := newSynthScreen(1920, 1080).withDesktopIcon(Rect{120, 140, 168, 188}).img
		img1 := newSynthScreen(1920, 1080).withDesktopIcon(Rect{120, 140, 168, 188}).img
		fill(img1, Rect{120, 140, 168, 188}, color.RGBA{90, 140, 220, 255}) // selection highlight change
		src := &frameSource{frames: []image.Image{img0, img1}}
		act := &fakeActuator{advance: src.advance}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "sel", Request: "select an icon of the folder on the screen", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" || len(act.clicks) == 0 {
			t.Fatalf("status=%q detail=%q clicks=%v", rep.status, rep.detail, act.clicks)
		}
	})

	// 2. "show time on the panel" locates the panel clock, clicks it, and reports local time.
	t.Run("show_time_on_panel", func(t *testing.T) {
		s := newTestSpace(t)
		img := newSynthScreen(1920, 1080).withPanel().img
		act := &fakeActuator{}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "clock", Request: "show time on the panel", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: func(ctx context.Context) (image.Image, error) { return img, nil }, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" || !strings.Contains(rep.detail, "current time:") {
			t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
		}
		if len(act.clicks) == 0 || act.clicks[0][0] < 1700 {
			t.Fatalf("expected click on right panel clock, got clicks=%v", act.clicks)
		}
	})

	// 3. "update packages" resolves cleanly and selects an update command.
	t.Run("update_packages", func(t *testing.T) {
		s := newTestSpace(t)
		res := ResolveLocal(s.Graph(), "update packages")
		if res == nil || (res.ActionID != "act.update" && res.ActionID != "act.upgrade") {
			t.Fatalf("update packages → %+v", res)
		}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "upd", Request: "update packages", Reporter: &fakeReporter{}, Actuator: &fakeActuator{}, NoSentinel: true})
		cmds := r.commandsFor(res, Plan{Command: true})
		if len(cmds) == 0 {
			t.Fatalf("no package update commands found for %+v", res)
		}
	})

	// 4. KDE activeDE via ConceptMemory selects dolphin without needing kde onScreen.
	t.Run("kde_file_manager_command_priority", func(t *testing.T) {
		s := newTestSpace(t)
		s.Memory().SetFact("env.de", "kde", "kde", 1.0, "probe", 0)
		r := NewRunner(RunnerDeps{Space: s, TaskID: "kde-fm", Request: "open file manager", Reporter: &fakeReporter{}, Actuator: &fakeActuator{}, NoSentinel: true})
		if r.activeDE() != "kde" {
			t.Fatalf("activeDE = %q, want kde", r.activeDE())
		}
		cmds := r.commandsFor(&Resolution{ConceptID: "desktop.file-manager", ActOn: "desktop.file-manager", ActionID: "act.open"}, Plan{Command: true})
		for _, c := range cmds {
			if strings.Contains(c, "thunar") || strings.Contains(c, "exo-open") {
				t.Fatalf("xfce command %q should be skipped on KDE: %v", c, cmds)
			}
		}
	})
}

func TestBackwardChainingPlanner(t *testing.T) {
	s := newTestSpace(t)
	res := ResolveLocal(s.Graph(), "create a folder named projectA")
	if res == nil {
		t.Fatal("failed to resolve create folder")
	}
	// When file manager is NOT on screen, backward planner expands the
	// prerequisite step for GUI ways and ranks the fast direct mkdir way high.
	plansNoFM := s.BackwardPlan(res, func(string) bool { return false }, "kde")
	if len(plansNoFM) == 0 {
		t.Fatal("expected backward plans for create folder")
	}
	hasPrereqStep := false
	for _, gp := range plansNoFM {
		if len(gp.Steps) >= 2 && gp.Steps[0].Target == "desktop.file-manager" {
			hasPrereqStep = true
		}
	}
	if !hasPrereqStep {
		t.Fatalf("expected at least one GUI plan to backward-chain desktop.file-manager prerequisite: %+v", plansNoFM)
	}
	// When file manager IS already on screen, GUI ways drop the prerequisite cost.
	plansWithFM := s.BackwardPlan(res, func(id string) bool { return id == "desktop.file-manager" }, "kde")
	if len(plansWithFM) == 0 || plansWithFM[0].Utility <= 0 {
		t.Fatalf("expected positive utility plans when FM is open: %+v", plansWithFM)
	}
}

type panicProber struct{}

func (panicProber) ID() string      { return "test.panic" }
func (panicProber) Kind() string    { return "pixel" }
func (panicProber) Desc() string    { return "panics intentionally" }
func (panicProber) Needs() []string { return nil }
func (panicProber) Probe(context.Context, *Observation, *Pixels, Scope) ([]*Evidence, error) {
	panic("boom")
}

func TestSelfHealAndPanicRecovery(t *testing.T) {
	s := newTestSpace(t)
	if _, err := safeProbe(panicProber{}, context.Background(), nil, nil, Scope{}); err == nil {
		t.Fatal("expected error from recovered panic")
	}
	s.Memory().SetFact("expired.fact", "", "old", 1.0, "test", time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	if !s.SelfHeal() {
		t.Fatal("expected SelfHeal to prune expired fact")
	}
	if _, ok := s.Memory().GetFact("expired.fact"); ok {
		t.Fatal("expired fact should have been removed by SelfHeal")
	}
	h := s.Health()
	if h.ProberPanics < 1 || h.HealCount < 1 {
		t.Fatalf("unexpected health counters: %+v", h)
	}
}

func TestCloseStackedWindowsAndBackgroundCmd(t *testing.T) {
	// 1. Compound shell command binary extraction for Xfce/KDE backdrop commands.
	if b := commandBinary(`mon=$(xrandr --query | awk '/ connected/{print $1; exit}'); xfconf-query -c xfce4-desktop`); b != "xfconf-query" {
		t.Fatalf("commandBinary(xfce) = %q, want xfconf-query", b)
	}
	if b := commandBinary(`for d in $(xfconf-query -l); do xfconf-query -p $d; done`); b != "xfconf-query" {
		t.Fatalf("commandBinary(for-loop) = %q, want xfconf-query", b)
	}

	// 2. Closing 2 out of 3 stacked (overlapping) windows closes exactly 2 and leaves the 3rd.
	s := newTestSpace(t)
	wRect := Rect{300, 150, 1000, 700}
	makeWin := func(body color.RGBA) image.Image {
		sc := newSynthScreen(1920, 1080).withPanel().withWindow(wRect)
		fill(sc.img, Rect{wRect.X0 + 10, wRect.Y0 + 50, wRect.X1 - 10, wRect.Y1 - 10}, body)
		return sc.img
	}
	f0 := makeWin(color.RGBA{230, 230, 230, 255}) // top window 1
	f1 := makeWin(color.RGBA{40, 48, 60, 255})    // stacked window 2 revealed underneath
	f2 := makeWin(color.RGBA{200, 220, 190, 255}) // stacked window 3 revealed underneath
	src := &frameSource{frames: []image.Image{f0, f1, f1, f2, f2}}
	act := &fakeActuator{advance: src.advance}
	rep := &fakeReporter{}
	r := NewRunner(RunnerDeps{Space: s, TaskID: "close-stacked", Request: "close 2 windows", Reporter: rep, Actuator: act, NoSentinel: true,
		Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
	_ = r.Run(context.Background())
	if rep.status != "completed" || !strings.Contains(rep.detail, "closed 2 window") {
		t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
	}
}

func TestRealTimeSynthProberClock(t *testing.T) {
	s := newTestSpace(t)
	sc := newSynthScreen(1920, 1080).withPanel()
	// Draw a crisp "12:34" glyph pattern on the right side of the top panel (y=6..20).
	fg := textDark
	// Two digits before colon
	fill(sc.img, Rect{1830, 8, 1836, 20}, fg)
	fill(sc.img, Rect{1840, 8, 1848, 20}, fg)
	// Two vertical colon dots (upper + lower, gap in center y=13..15)
	fill(sc.img, Rect{1853, 9, 1855, 12}, fg)
	fill(sc.img, Rect{1853, 16, 1855, 19}, fg)
	// Two digits after colon
	fill(sc.img, Rect{1860, 8, 1868, 20}, fg)
	fill(sc.img, Rect{1872, 8, 1880, 20}, fg)

	obs := s.NewObservation(sc.img, "", image.Pt(960, 540), true, 0)
	_ = s.ensureEvidence(context.Background(), obs, "de.panel-clock", 0)
	var synthEv *Evidence
	for _, ev := range obs.Evidence("de.panel-clock") {
		if ev.ProberID == "pixel.synth" {
			synthEv = ev
			break
		}
	}
	if synthEv == nil {
		h := synthesizeHypothesis(s.Graph(), "de.panel-clock", "")
		px := &Pixels{obs: obs, prober: "debug"}
		ev2, err2 := synthProber{}.Probe(context.Background(), obs, px, Scope{Space: s, ConceptID: "de.panel-clock"})
		t.Fatalf("pixel.synth missed; h=%+v direct=(%d, %v) runs=%+v", h, len(ev2), err2, obs.Runs())
	}
	steps, _ := synthEv.Details["steps"].([]string)
	joined := strings.Join(steps, ",")
	if !strings.Contains(joined, "colon-2dots") || !strings.Contains(joined, "digits-after-colon") {
		t.Fatalf("expected active time-pattern proof (colon-2dots + digits-after-colon), got steps=%v conf=%.2f rect=%+v", steps, synthEv.Conf, synthEv.Rect)
	}
	if synthEv.Conf < 0.85 {
		t.Fatalf("expected high confidence after colon+digits proof, got %.2f", synthEv.Conf)
	}
}

func TestDragToSideAndRegionClose(t *testing.T) {
	// 1. "drag a window to the left side of the screen" resolves to desktop.window + corner=left-center
	//    (never hijacked by "screen" or degraded to a 150px shift) and drags it to the left edge.
	t.Run("drag_window_to_left_side", func(t *testing.T) {
		s := newTestSpace(t)
		res := ResolveLocal(s.Graph(), "drag a window to the left side of the screen")
		if res == nil || res.ConceptID != CWindow || (res.ActionID != "act.drag" && res.ActionID != "act.move") || res.Params["corner"] != "left-center" {
			t.Fatalf("resolve drag to left side → %+v", res)
		}
		wBefore := Rect{900, 220, 1500, 720}
		wAfter := Rect{16, 220, 616, 720}
		f0 := newSynthScreen(1920, 1080).withPanel().withWindow(wBefore).img
		f1 := newSynthScreen(1920, 1080).withPanel().withWindow(wAfter).img
		src := &frameSource{frames: []image.Image{f0, f1, f1}}
		act := &fakeActuator{advance: src.advance}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "drag-left", Request: "drag a window to the left side of the screen", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" {
			t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
		}
	})

	// 2. "close all windows at the left side of the screen" closes ONLY the left windows
	//    and never clicks or fails on the right-side window.
	t.Run("close_all_windows_left_side", func(t *testing.T) {
		s := newTestSpace(t)
		wL1 := Rect{40, 80, 520, 440}
		wL2 := Rect{60, 520, 540, 900}
		wRight := Rect{1250, 180, 1820, 760}
		f0 := newSynthScreen(1920, 1080).withPanel().withWindow(wL1).withWindow(wL2).withWindow(wRight).img
		f1 := newSynthScreen(1920, 1080).withPanel().withWindow(wL2).withWindow(wRight).img
		f2 := newSynthScreen(1920, 1080).withPanel().withWindow(wRight).img
		src := &frameSource{frames: []image.Image{f0, f1, f1, f2, f2, f2}}
		act := &fakeActuator{advance: src.advance}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "close-left", Request: "close all windows at the left side of the screen", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" {
			t.Fatalf("status=%q detail=%q", rep.status, rep.detail)
		}
		if len(act.clicks) < 2 {
			t.Fatalf("expected 2 left-window closes, got clicks=%v", act.clicks)
		}
		for _, c := range act.clicks {
			if c[0] >= 960 {
				t.Fatalf("clicked right-side window at %v when asked to close only left-side windows", c)
			}
		}
	})

	// 3. Minor hover/focus change inside a window must NEVER falsely confirm stacked closure.
	t.Run("no_false_positive_close_on_hover", func(t *testing.T) {
		s := newTestSpace(t)
		w := Rect{300, 150, 1000, 700}
		f0 := newSynthScreen(1920, 1080).withPanel().withWindow(w).img
		f1 := newSynthScreen(1920, 1080).withPanel().withWindow(w).img
		fill(f1, Rect{960, 154, 992, 178}, color.RGBA{220, 60, 60, 255}) // hover highlight on close button only
		obs0 := s.NewObservation(f0, "", image.Pt(500, 500), true, 0)
		obs1 := s.NewObservation(f1, "", image.Pt(975, 166), true, 0)
		if interiorReplaced(obs1, obs0, w) {
			t.Fatal("hover highlight falsely triggered interiorReplaced")
		}
	})
}

func TestWindowHeaderDeltaAndLockScreen(t *testing.T) {
	// 1. Large flat-theme window (>55% of screen, zero header contrast) is detected
	//    via corner background consensus AND gets a top-band header.
	t.Run("large_flat_window_and_header", func(t *testing.T) {
		s := newTestSpace(t)
		sc := newSynthScreen(1920, 1080).withPanel()
		// Giant flat dark window covering >60% of the screen, no contrasting header color.
		big := Rect{180, 70, 1740, 1010}
		fill(sc.img, big, color.RGBA{42, 46, 54, 255})
		obs := s.NewObservation(sc.img, "", image.Pt(960, 540), true, 0)
		_ = s.ensureEvidence(context.Background(), obs, CWindow, 0)
		wins := s.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 8)
		var found *Instance
		for _, w := range wins {
			if w.Identified && w.Rect.IoU(big) > 0.7 {
				found = w
				break
			}
		}
		if found == nil {
			t.Fatalf("large flat window not detected: %+v", wins)
		}
		// Header must be detected at the top of the window even with zero color contrast.
		_ = s.ensureEvidence(context.Background(), obs, "desktop.window-header", 0)
		hdr := s.findInside(context.Background(), obs, "desktop.window-header", found.Rect.Pad(4))
		if hdr == nil || hdr.Rect.Y0 > big.Y0+10 || hdr.Rect.H() < 14 {
			all := s.NewEvaluator(obs).Evaluate(context.Background(), "desktop.window-header", 8)
			t.Fatalf("expected top-band header for flat window, got %+v (ev=%d, inst0=%+v)", hdr, len(obs.Evidence("desktop.window-header")), all[0])
		}
	})

	// 2. Delta-window prober detects a newly appeared rectangular cluster on a
	//    noisy/striped wallpaper with zero prior desktop memory.
	t.Run("delta_window_on_wallpaper", func(t *testing.T) {
		s := newTestSpace(t)
		makeWallpaper := func() *image.RGBA {
			img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
			for y := 0; y < 1080; y++ {
				for x := 0; x < 1920; x++ {
					img.SetRGBA(x, y, color.RGBA{uint8((x / 8) % 256), uint8((y / 6) % 256), 120, 255})
				}
			}
			return img
		}
		f0 := makeWallpaper()
		f1 := makeWallpaper()
		winRect := Rect{450, 180, 1350, 820}
		fill(f1, winRect, color.RGBA{245, 245, 248, 255})
		obs0 := s.NewObservation(f0, "", image.Pt(100, 100), true, 0)
		obs1 := s.NewObservation(f1, "", image.Pt(100, 100), true, 0)
		obs1.DiffRef = obs0
		_ = s.ensureEvidence(context.Background(), obs1, CWindow, 0)
		foundDelta := false
		for _, ev := range obs1.Evidence(CWindow) {
			if ev.ProberID == "pixel.delta-window" && ev.Rect.IoU(winRect) > 0.7 {
				foundDelta = true
				break
			}
		}
		if !foundDelta {
			t.Fatalf("delta-window prober missed new window on wallpaper: %+v", obs1.Evidence(CWindow))
		}
	})

	// 3. Lock screen (even with a centered password box) is detected and unlocked.
	t.Run("unlock_lock_screen", func(t *testing.T) {
		s := newTestSpace(t)
		locked := newSynthScreen(1920, 1080).img
		// Small centered greeter/password box on lock screen (no panel).
		fill(locked, Rect{760, 480, 1160, 560}, color.RGBA{240, 240, 245, 255})
		unlocked := newSynthScreen(1920, 1080).withPanel().img
		src := &frameSource{frames: []image.Image{locked, unlocked, unlocked}}
		act := &fakeActuator{advance: src.advance}
		rep := &fakeReporter{}
		r := NewRunner(RunnerDeps{Space: s, TaskID: "unlock", Request: "unlock the lock screen", Reporter: rep, Actuator: act, NoSentinel: true,
			Capture: src.capture, PollBase: time.Millisecond, PollMax: 2 * time.Millisecond, RetryDelay: time.Millisecond})
		_ = r.Run(context.Background())
		if rep.status != "completed" || !strings.Contains(rep.detail, "unlocked") {
			t.Fatalf("status=%q detail=%q clicks=%v keys=%v", rep.status, rep.detail, act.clicks, act.keys)
		}
	})
}
