package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-vgo/robotgo"
	"useless-agent/internal/config"
	executionengine "useless-agent/internal/execution-engine"
	"useless-agent/internal/mouse"
	"useless-agent/internal/screenshot"
)

// Engine is the Concept space execution engine (version 1).
type Engine struct{}

// New returns the Concept space engine.
func New() executionengine.Engine { return Engine{} }

// LLMOptional marks the engine as able to run without any LLM credentials.
func (Engine) LLMOptional() bool { return true }

// Info returns the engine identity.
func (Engine) Info() executionengine.Info {
	return executionengine.Info{Name: EngineName, Version: EngineVersion, Description: EngineDescription}
}

// Run executes a task on the concept space.
func (Engine) Run(ctx context.Context, task *executionengine.Task, deps *executionengine.Dependencies) error {
	if deps == nil || deps.Reporter == nil || deps.Session == nil {
		return fmt.Errorf("execution engine dependencies are incomplete: Reporter is required")
	}
	if task == nil {
		return fmt.Errorf("execution engine task is nil")
	}
	s, err := Default()
	if err != nil {
		return fmt.Errorf("open concept space: %w", err)
	}
	// A request that names several tasks ("open a menu and click settings")
	// is executed as the tasks it names, in order.
	clauses := Clauses(task.Message)
	if len(clauses) > 1 {
		// The chain is one task: its status is reported once, when the last
		// clause is done (or a clause failed and the rest were abandoned),
		// never after the first.
		chain := &chainReporter{Reporter: deps.Reporter}
		cdeps := *deps
		cdeps.Reporter = chain
		var results []string
		var last *Resolution
		for i, clause := range clauses {
			// "open the menu and close it": a bare pronoun is the thing the
			// task before was about.
			if last != nil && hasBarePronoun(clause) {
				clause = replacePronoun(clause, last.ConceptName)
			}
			chain.Reporter.UpdateSubtask(task.ID, 1, fmt.Sprintf("Task %d of %d: %s", i+1, len(clauses), clause), true, nil)
			res, err := runOne(ctx, task, &cdeps, s, clause, i+1, len(clauses))
			if res != nil {
				last = res
			}
			if err != nil {
				results = append(results, fmt.Sprintf("%d. %s — %s", i+1, clause, err.Error()))
				for j := i + 1; j < len(clauses); j++ {
					results = append(results, fmt.Sprintf("%d. %s — not tried: the step before it failed", j+1, clauses[j]))
				}
				chain.Reporter.UpdateTaskStatus(task.ID, executionengine.StatusBroken, strings.Join(results, "; "))
				return fmt.Errorf("%s", strings.Join(results, "; "))
			}
			results = append(results, fmt.Sprintf("%d. %s — done", i+1, clause))
		}
		chain.Reporter.UpdateTaskStatus(task.ID, executionengine.StatusCompleted, strings.Join(results, "; "))
		return nil
	}
	_, err = runOne(ctx, task, deps, s, task.Message, 1, 1)
	return err
}

// chainReporter forwards progress but holds back the task status: a chain
// of tasks is one task, reported when the chain is done.
type chainReporter struct {
	executionengine.Reporter
}

func (c *chainReporter) UpdateTaskStatus(taskID, status, message string) {}

// hasBarePronoun reports whether a clause says "it", "them" or "that".
func hasBarePronoun(clause string) bool {
	for _, w := range wordSplit.FindAllString(strings.ToLower(clause), -1) {
		if w == "it" || w == "them" || w == "that" || w == "one" || w == "him" || w == "her" {
			return true
		}
	}
	return false
}

// replacePronoun puts the thing the previous task was about in place of
// its pronoun.
func replacePronoun(clause, name string) string {
	for _, p := range []string{" it ", " them ", " that ", " one ", " him ", " her "} {
		if i := strings.Index(" "+clause+" ", p); i >= 0 {
			padded := " " + clause + " "
			return strings.TrimSpace(padded[:i] + " " + name + " " + padded[i+len(p):])
		}
	}
	return clause + " " + name
}

// runOne executes one task (one clause of a request) on the concept space.
func runOne(ctx context.Context, task *executionengine.Task, deps *executionengine.Dependencies, s *Space, request string, index, total int) (*Resolution, error) {
	r := NewRunner(RunnerDeps{
		Space:    s,
		TaskID:   task.ID,
		Request:  request,
		Reporter: deps.Reporter,
		LLM:      deps.LLM,
		Provider: task.Provider,
		Model:    task.Model,
		Thinking: task.ThinkingLevel,
		Capture:  deps.Session.CaptureScreenshot,
		Cursor:   func() (image.Point, bool) { x, y := deps.Session.CursorPosition(); return image.Pt(x, y), true },
		Windows:  deps.Session.WindowsJSON,
		Actuator: HostActuator{},
		LLMRequests: func(n int) {
			if n > 0 {
				deps.Reporter.AddTokens(n)
			}
		},
	})
	if err := r.Run(ctx); err != nil {
		return r.Episode().Target, err
	}
	return r.Episode().Target, nil
}

func init() { executionengine.Register(New()) }

// Actuator performs primitive actions on the desktop.
type Actuator interface {
	Click(ctx context.Context, x, y int) error
	DoubleClick(ctx context.Context, x, y int) error
	RightClick(ctx context.Context, x, y int) error
	MoveTo(ctx context.Context, x, y int) error
	TypeText(ctx context.Context, text string) error
	TapKey(ctx context.Context, key string, mods []string) error
	Scroll(ctx context.Context, x, y, amount int) error
	DragTo(ctx context.Context, x, y, toX, toY int) error
	Run(ctx context.Context, command string) error
	// RunSync runs a command to completion and reports a non-zero exit as an error.
	RunSync(ctx context.Context, command string) error
}

// HostActuator performs primitive actions through robotgo and the shell.
type HostActuator struct{}

// mouseTo puts the cursor on a point before an action, and makes sure it
// got there: a click lands where the cursor is, not where it was told to go.
func mouseTo(x, y int) {
	robotgo.Move(x, y)
	for i := 0; i < 3; i++ {
		cx, cy := mouse.GetCursorPosition()
		if abs64(cx-x) <= 1 && abs64(cy-y) <= 1 {
			return
		}
		robotgo.MoveSmooth(x, y)
		time.Sleep(20 * time.Millisecond)
	}
}

// Click moves to (x,y) and left-clicks.
func (HostActuator) Click(ctx context.Context, x, y int) error {
	mouseTo(x, y)
	return robotgo.Click("left")
}

// DoubleClick moves to (x,y) and double-clicks.
func (HostActuator) DoubleClick(ctx context.Context, x, y int) error {
	mouseTo(x, y)
	return robotgo.MultiClick("left", 2)
}

// RightClick moves to (x,y) and right-clicks.
func (HostActuator) RightClick(ctx context.Context, x, y int) error {
	mouseTo(x, y)
	return robotgo.Click("right")
}

// MoveTo moves the cursor.
func (HostActuator) MoveTo(ctx context.Context, x, y int) error {
	mouseTo(x, y)
	return nil
}

// TypeText types text.
func (HostActuator) TypeText(ctx context.Context, text string) error {
	if text == "" {
		return nil
	}
	return robotgo.TypeStr(text)
}

// TapKey presses a key with optional modifiers ("f4" with ["alt"]).
func (HostActuator) TapKey(ctx context.Context, key string, mods []string) error {
	args := make([]any, 0, len(mods))
	for _, m := range mods {
		args = append(args, m)
	}
	return robotgo.KeyTap(key, args...)
}

// Scroll turns the wheel at (x,y); a negative amount scrolls down.
func (HostActuator) Scroll(ctx context.Context, x, y, amount int) error {
	mouseTo(x, y)
	return robotgo.ScrollSmooth(amount)
}

// DragTo presses at (x,y), drags in smooth steps, and releases at (toX,toY).
// Explicit press -> stepped move -> release is far more reliable on X11 WMs
// (xfwm4, kwin, mutter) than robotgo.DragSmooth alone.
func (HostActuator) DragTo(ctx context.Context, x, y, toX, toY int) error {
	mouseTo(x, y)
	if err := robotgo.Toggle("left", "down"); err != nil {
		return err
	}
	defer func() { _ = robotgo.Toggle("left", "up") }()
	time.Sleep(60 * time.Millisecond)
	const steps = 14
	for i := 1; i <= steps; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		nx := x + (toX-x)*i/steps
		ny := y + (toY-y)*i/steps
		robotgo.Move(nx, ny)
		time.Sleep(14 * time.Millisecond)
	}
	time.Sleep(60 * time.Millisecond)
	return nil
}

// RunSync runs a command to completion (for commands whose success is their
// exit status: making a folder, installing a package).
func (HostActuator) RunSync(ctx context.Context, command string) error {
	sessionEnvOnce.Do(func() {
		if addr := sessionBusAddress(); addr != "" {
			_ = os.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
		}
	})
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Env = append(os.Environ(), "DISPLAY="+*config.Display)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", command, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// sessionEnvOnce caches the session bus of the desktop session once found.
var sessionEnvOnce sync.Once

// Run executes a command line on this computer, the way a user would in a
// terminal: in the desktop's session (its session bus, when one is found),
// detached from the engine so that programs keep running.
func (HostActuator) Run(ctx context.Context, command string) error {
	sessionEnvOnce.Do(func() {
		if addr := sessionBusAddress(); addr != "" {
			_ = os.Setenv("DBUS_SESSION_BUS_ADDRESS", addr)
		}
	})
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Env = append(os.Environ(), "DISPLAY="+*config.Display)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// sessionBusAddress finds the D-Bus session bus of the running desktop: the
// address most of the session's processes carry in their environment.
func sessionBusAddress() string {
	counts := map[string]int{}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		for _, c := range e.Name() {
			if c < '0' || c > '9' {
				break
			}
		}
		raw, err := os.ReadFile(filepath.Join("/proc", e.Name(), "environ"))
		if err != nil {
			continue
		}
		for _, kv := range strings.Split(string(raw), "\x00") {
			if strings.HasPrefix(kv, "DBUS_SESSION_BUS_ADDRESS=") && strings.Contains(kv, "unix:") {
				counts[strings.TrimPrefix(kv, "DBUS_SESSION_BUS_ADDRESS=")]++
			}
		}
	}
	best, bestN := "", 0
	for addr, n := range counts {
		if n > bestN {
			best, bestN = addr, n
		}
	}
	return best
}

// HostCapture captures the X11 screen.
func HostCapture(ctx context.Context) (image.Image, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return screenshot.CaptureX11Screenshot()
}

// HostCursor returns the cursor position.
func HostCursor() (image.Point, bool) {
	x, y := mouse.GetCursorPosition()
	return image.Pt(x, y), true
}

// HostWindows returns the X11 window snapshot of the configured display.
func HostWindows(ctx context.Context) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return X11Snapshot(*config.Display)
}

// RunnerDeps are the host capabilities and tunables of one engine run.
type RunnerDeps struct {
	Space    *Space
	TaskID   string
	Request  string
	Reporter executionengine.Reporter
	LLM      executionengine.LLM
	Provider string
	Model    string
	Thinking string

	Capture    func(ctx context.Context) (image.Image, error)
	Cursor     func() (image.Point, bool)
	Windows    func(ctx context.Context) (string, error)
	Actuator   Actuator
	MaxTime    time.Duration // the time budget of a task: rounds of trying stop here
	NoSentinel bool          // do not start background entropy probing (tests)

	PollBase          time.Duration        // first poll interval while verifying
	PollMax           time.Duration        // largest poll interval
	RetryDelay        time.Duration        // delay between recognition attempts
	MaxAttempts       int                  // instances tried per task
	RecognizeAttempts int                  // observations per recognition
	Emit              func(snap *Snapshot) // snapshot sink (defaults to Reporter.Emit)
	LLMRequests       func(n int)          // token accounting hook
}

// Runner drives one episode: resolve, observe, recognize, act, verify, learn.
type Runner struct {
	deps        RunnerDeps
	s           *Space
	ep          *Episode
	seq         int
	lastEmit    time.Time
	failed      []Rect       // instances that already failed (skipped by later attempts)
	recogRef    *Observation // frame the recognition of the current attempt used
	rep         *Instance    // representative instance (icon/launcher) the current way acts on
	lastLightAt time.Time    // capture time of the last frame used by a light observation
	bestChain   []*ChainItem
	bestPost    float64
	bestReason  string
	before      []*Instance     // windows identified before the action of the current attempt
	produced    map[string]bool // things already brought on screen by reaching for them
	reached     map[string]bool // ways whose missing piece was already reached for once
	plan        Plan            // the way of the current attempt
}

// NewRunner creates a runner for one task.
func NewRunner(deps RunnerDeps) *Runner {
	if deps.PollBase <= 0 {
		deps.PollBase = 100 * time.Millisecond
	}
	if deps.PollMax <= 0 {
		deps.PollMax = 400 * time.Millisecond
	}
	if deps.RetryDelay <= 0 {
		deps.RetryDelay = 400 * time.Millisecond
	}
	if deps.MaxAttempts <= 0 {
		deps.MaxAttempts = 6
	}
	// No artificial wall-clock deadline by default: tasks only stop when
	// completed, canceled by ctx, or when the engine itself decides it cannot
	// complete the goal (deps.MaxTime > 0 still honored when explicitly set).
	if deps.RecognizeAttempts <= 0 {
		deps.RecognizeAttempts = 3
	}
	if deps.Cursor == nil {
		deps.Cursor = func() (image.Point, bool) { return image.Point{}, false }
	}
	if deps.Emit == nil && deps.Reporter != nil {
		deps.Emit = func(snap *Snapshot) { deps.Reporter.Emit("conceptSpace", snap) }
	}
	s := deps.Space
	ep := &Episode{ID: fmt.Sprintf("ep-%d", time.Now().UnixNano()), TaskID: deps.TaskID, Request: deps.Request,
		Phase: PhaseResolve, StartedAt: time.Now(), UpdatedAt: time.Now()}
	r := &Runner{deps: deps, s: s, ep: ep, produced: map[string]bool{}, reached: map[string]bool{}}
	s.SetCurrentEpisode(ep)
	return r
}

// Episode returns the runner's episode.
func (r *Runner) Episode() *Episode { return r.ep }

// Run executes the whole episode and reports a terminal task status. The
// goal is reached through the plans the concept graph offers for it; each
// plan is tried on recognized instances until an expectation confirms it.
func (r *Runner) Run(ctx context.Context) error {
	ep := r.ep
	if r.deps.Capture != nil && !r.deps.NoSentinel {
		r.s.StartSentinel(r.deps.Capture, DefaultSentinelConfig())
	}
	r.setPhase(PhaseResolve)
	r.subtask(1, "Resolve request → target concept", true, nil)
	res := r.resolve(ctx)
	if res == nil {
		r.subtask(1, "Request could not be mapped to a concept", false, nil)
		return r.fail(ctx, "could not map the request to a known concept; known targets: "+strings.Join(r.taskableNames(), ", "))
	}
	ep.Target = res
	goal := fmt.Sprintf("%s %s", res.ActionName, res.ConceptName)
	if res.ConceptID == "display" {
		goal = res.ActionName
	}
	r.subtask(1, fmt.Sprintf("%s (%s)", goal, res.By), false,
		map[string]interface{}{"action": "resolve", "actionSequenceId": 1, "inputString": fmt.Sprintf("%s / %s", res.ConceptID, res.ActionID)})
	r.event("resolve", res.ConceptID, "", fmt.Sprintf("%s (%s, p=%.2f)", goal, res.By, res.Confidence))

	// A request may name the action itself ("close all windows" is the
	// action close-all): what is meant is that action, on the whole desktop,
	// preserving any extracted parameters (such as "where": "left").
	if res.ConceptID != res.ActionID && r.s.graph.IsA(res.ConceptID, "action") {
		r.event("resolve", res.ConceptID, "", fmt.Sprintf("the request names the action itself: %s", res.ConceptID))
		res.ActionID, res.ActOn = res.ConceptID, ""
		if res.Params == nil {
			res.Params = map[string]any{}
		}
	}
	actOn := res.ActOn
	if actOn == "" {
		actOn = res.ConceptID
	}
	if r.s.graph.IsA(actOn, "action") {
		actOn = "display"
	}
	res.ActOn = actOn
	// Before anything is tried: can this be at all, and what would a
	// mistake cost?
	if why := r.realism(res); why != "" {
		r.event("judge", res.ConceptID, "", why)
		return r.fail(ctx, why)
	}
	if level, why := r.criticality(res); criticalRank(level) >= 3 && !confirmed(r.deps.Request) {
		r.event("judge", res.ConceptID, "", fmt.Sprintf("refused without confirmation: %s", why))
		return r.fail(ctx, fmt.Sprintf("%s — %s. Nothing was done; ask again with an explicit confirmation to do it anyway", why, res.ActionName))
	}
	// Explicit unlock / log in request ("unlock", "unlock the lock screen").
	if res.ConceptID == "de.lock-screen" || res.ActionID == "act.unlock" {
		if obs := r.observe(ctx, true); obs == nil && ctx.Err() != nil {
			return r.cancel(ctx)
		}
		if !r.onScreen("de.lock-screen") {
			return r.finish(executionengine.StatusCompleted, "screen is already unlocked")
		}
		if r.unlockScreen(ctx) {
			return r.finish(executionengine.StatusCompleted, "unlocked the lock screen")
		}
		return r.fail(ctx, "lock screen is still active after unlock attempts")
	}
	// Unknown/unlisted program launch ("launch spotify", "open nonexistentapp"):
	// probe PATH and .desktop entries locally before wasting time on screen retries.
	if unk, _ := res.Params["unknownProgram"].(bool); unk && (res.ActionID == "act.open" || res.ActionID == "act.run") {
		return r.handleUnknownProgram(ctx, res)
	}
	// Filesystem search ("find config.json in file system", "search for notes.txt").
	if (res.ActionID == "act.find" || res.ActionID == "act.search") && res.Params["query"] != nil {
		return r.findInFilesystem(ctx, res)
	}
	// Showing the time / panel clock ("show time", "show time on the panel", "what time is it").
	if (res.ConceptID == "de.panel-clock" || res.ConceptID == "time") && (res.ActionID == "act.open" || res.ActionID == "act.click") {
		return r.showTime(ctx, res)
	}
	// Closing everything or closing/minimizing N windows.
	switch res.ActionID {
	case "act.close":
		if n, _ := res.Params["count"].(int); n > 0 {
			return r.closeWindows(ctx, res, n, false, false)
		}
		// "close" with nothing named: everything there is to close.
		if actOn == "display" || actOn == "desktop" {
			return r.closeAll(ctx, res, false, false)
		}
	case "act.minimize":
		if n, _ := res.Params["count"].(int); n > 0 {
			return r.closeWindows(ctx, res, n, true, false)
		}
	case "act.close-all", "act.close-others":
		return r.closeAll(ctx, res, false, res.ActionID == "act.close-others")
	case "act.minimize-all", "act.show-desktop":
		return r.closeAll(ctx, res, true, false)
	case "act.reveal":
		// Something cannot be seen because something lies over it: close
		// what covers it, then look.
		if err := r.closeAll(ctx, res, false, false); err != nil {
			return err
		}
		return nil
	}
	if already := r.alreadySo(ctx, res, actOn); already {
		return r.finish(executionengine.StatusCompleted, fmt.Sprintf("%s: already so — %s is on screen, nothing to do", r.ep.Request, res.ConceptName))
	}
	plans := r.s.Plans(res.ActionID, actOn)
	if len(plans) == 0 {
		// The concept space has no way: ask outside for the missing
		// knowledge, then look again.
		r.event("judge", res.ConceptID, "", "no way is known; asking outside for one")
		r.askOutside(ctx, res, actOn)
		plans = r.s.Plans(res.ActionID, actOn)
	}
	ep.Plans = plans
	if len(plans) == 0 {
		if res.ActionID == "act.set" {
			if v, ok := res.Params["value"].(string); ok {
				if c, _ := r.s.graph.Get(v); ok {
					return r.fail(ctx, fmt.Sprintf("the request is understood — give the %s the %s %s — but the concept space knows no way to set a property yet (it would be done through the desktop's settings; teach that sequence when skills can be learned)", res.ConceptName, res.Params["property"], c.Name))
				}
			}
		}
		return r.fail(ctx, fmt.Sprintf("the concept space knows no way to %s", goal))
	}
	for i, p := range plans {
		r.event("plan", res.ConceptID, "", fmt.Sprintf("way %d/%d: %s", i+1, len(plans), r.describePlan(p)))
	}

	r.setPhase(PhaseObserve)
	// A first full observation: what exists on screen decides which ways can
	// be used (a way needing a terminal needs a terminal on screen).
	if obs := r.observe(ctx, true); obs == nil && ctx.Err() != nil {
		return r.cancel(ctx)
	}
	r.unlockIfLocked(ctx)
	// Backward-chain from target goal to current observed state: rank plans by
	// expected utility (probability / approx cost + risk, accounting for what
	// is already on screen and which commands are installed locally).
	if goalPlans := r.s.BackwardPlan(res, r.onScreen, r.activeDE()); len(goalPlans) > 0 {
		ranked := make([]Plan, 0, len(goalPlans))
		for _, gp := range goalPlans {
			ranked = append(ranked, gp.Primary)
		}
		plans = ranked
		ep.Plans = plans
		top := goalPlans[0]
		r.event("plan", res.ConceptID, "planner.backward",
			fmt.Sprintf("best path (%d step(s), p=%.2f, ~%.1fs, utility=%.2f): %s",
				len(top.Steps), top.TotalP, top.TotalCost, top.Utility, r.describePlan(top.Primary)))
	}
	// What the ways need on screen is brought there first: a folder is made
	// inside the file manager, so with no file manager on screen it is opened
	// (by the program's own command, the way that needs nothing on screen).
	if r.openRequirements(ctx, plans, res, actOn) {
		if obs := r.observe(ctx, true); obs == nil && ctx.Err() != nil {
			return r.cancel(ctx)
		}
	}
	// The engine does not give up after one pass: the ways are tried in
	// order, and when none worked the screen is put back in order and they
	// are tried again (a second look reads what the first missed), for up
	// to the task's time budget.
	var deadline time.Time
	if r.deps.MaxTime > 0 {
		deadline = time.Now().Add(r.deps.MaxTime)
	}
	timedOut := func() bool { return !deadline.IsZero() && time.Now().After(deadline) }
	var notes []string
	for round := 0; round < 4 && !timedOut(); round++ {
		if round > 0 {
			if ctx.Err() != nil {
				return r.cancel(ctx)
			}
			r.event("explore", res.ConceptID, "", fmt.Sprintf("round %d: nothing worked once; the screen is put back in order and the ways are tried again", round+1))
			r.resetScreen(ctx)
			r.failed, r.produced, r.reached, r.bestReason = nil, map[string]bool{}, map[string]bool{}, ""
			r.bestPost = 0
			notes = nil
			r.subtask(2, fmt.Sprintf("Try again (round %d): observe screen and recognize %s", round+1, res.ConceptName), true, nil)
			if obs := r.observe(ctx, true); obs == nil && ctx.Err() != nil {
				return r.cancel(ctx)
			}
			r.unlockIfLocked(ctx)
		}
		attempt := 0
		for pi, plan := range r.usablePlans(plans, res, actOn) {
			if ctx.Err() != nil {
				return r.cancel(ctx)
			}
			if timedOut() {
				break
			}
			// A menu an earlier way opened is closed before a way that does
			// not use it: left open, it covers what the next way produces.
			if pi > 0 && r.onScreen(CMenu) && !r.s.graph.IsA(plan.Target, CMenu) && plan.Target != "desktop.menu-entry" {
				r.closeAfter(ctx, Plan{Target: CMenu})
			}
			cmds := r.commandsFor(res, plan)
			if plan.Primitive == "act.run" && len(cmds) == 0 {
				r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s skipped: no command is known for it", r.describePlan(plan)))
				continue
			}
			tries := 2 // up to two instances per way…
			if plan.Primitive == "act.run" {
				tries = max(2, len(cmds)) // …or one try per known command
			}
			for n := 0; n < tries; n++ {
				if timedOut() {
					break
				}
				var inst, rep *Instance
				attempt++
				if plan.Primitive == "act.run" && n < len(cmds) {
					planTry := plan
					planTry.Params = map[string]any{}
					for k, v := range plan.Params {
						planTry.Params[k] = v
					}
					planTry.Params["cmd"] = cmds[n]
					plan = planTry
				}
				r.subtask(2, fmt.Sprintf("Observe screen and recognize %s (way %d/%d, try %d)", res.ConceptName, pi+1, len(plans), attempt), true, nil)
				if plan.Target != "" && !plan.Part && plan.Primitive != "act.run" {
					// The way acts on something that stands for the target and is
					// not a part of it: an icon or launcher known to be it, a menu
					// in which it is listed by name. When none is on screen, the
					// graph tells what produces it.
					inst, rep = r.recognizeRepresentative(ctx, res, plan)
					if inst == nil && !r.reached[plan.Target] {
						r.reached[plan.Target] = true
						if r.produce(ctx, res, plan) {
							n-- // what the way needs was brought on screen: look once more
							continue
						}
					}
					if inst == nil {
						notes = append(notes, r.unknownRepresentative(ctx, res, plan)...)
						break
					}
				} else {
					inst = r.recognize(ctx, actOn)
					if inst == nil && plan.Target != "" && plan.Primitive == "act.run" {
						// The way runs a command where the desktop runs commands:
						// that place (its run dialog) is what is acted on.
						inst = r.recognize(ctx, plan.Target)
						if inst == nil && !r.reached[plan.Target] {
							r.reached[plan.Target] = true
							if r.produce(ctx, res, plan) {
								n--
								continue
							}
						}
						if inst == nil {
							notes = append(notes, fmt.Sprintf("no %s could be opened to run a command", shortName(plan.Target)))
							break
						}
					}
				}
				if inst != nil && plan.Part && plan.Target != "" {
					// A way that acts on a part of the target (its close button)
					// needs the instance that has that part: a program's window,
					// not the icon that stands for it.
					if withPart := r.instanceWithPart(ctx, actOn, plan); withPart != nil {
						inst = withPart
					}
				}
				if inst != nil && plan.Primitive == "act.run" && plan.Target != "" {
					// the run dialog is acted on, not the program
				} else if inst != nil && (plan.Primitive == "act.key" || plan.Primitive == "act.type") && !r.s.graph.IsA(actOn, "desktop.window") && r.s.graph.HasPartTo(actOn, "desktop.window") {
					// Keys go to whatever has focus: a program that is not itself
					// a window can only receive them through its window, so a
					// keyboard way needs that window on screen.
					windowPlan := plan
					windowPlan.Target, windowPlan.Scope = "", "desktop.window"
					if withPart := r.instanceWithPart(ctx, actOn, windowPlan); withPart == nil {
						r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s skipped: the %s has no window on screen to receive keys", r.describePlan(plan), res.ConceptName))
						notes = append(notes, fmt.Sprintf("no window of the %s on screen for %s", res.ConceptName, plan.Primitive[4:]))
						break
					} else {
						inst = withPart
					}
				}
				if inst != nil && plan.Primitive != "act.run" && plan.Scope != "" && !r.s.graph.IsA(actOn, plan.Scope) && r.s.graph.HasPartTo(actOn, plan.Scope) {
					// The way is written for a part of the target (a program's
					// window) and reached through composition: it can only be
					// done while that part exists. Acting on the icon instead
					// would send a window's keystroke to whatever has focus.
					if withPart := r.instanceWithPart(ctx, actOn, plan); withPart == nil {
						if c, ok := r.s.graph.Get(plan.Scope); ok {
							notes = append(notes, fmt.Sprintf("no %s of the %s on screen, so it cannot be %sd that way", c.Name, res.ConceptName, plan.Goal[4:]))
						}
						r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s skipped: the %s has no %s on screen", r.describePlan(plan), res.ConceptName, shortName(plan.Scope)))
						break
					} else {
						inst = withPart
					}
				}
				if inst == nil && plan.Primitive == "act.run" && plan.Target == "" {
					// Running a command needs nothing on screen: the command is about
					// the concept (its name is what the program is called).
					screen := obsRectSize(r)
					inst = &Instance{ID: "concept", ConceptID: actOn, ConceptName: res.ConceptName, Rect: screen, Prior: 1, Posterior: 1, Identified: true, EvaluatedAt: time.Now()}
				}
				if inst == nil {
					r.subtask(2, fmt.Sprintf("No instance of %s identified", res.ConceptName), false, nil)
					if len(notes) == 0 {
						notes = append(notes, fmt.Sprintf("no instance of %q on screen (%s)", res.ConceptName, r.bestReason))
					}
					break
				}
				r.rep = rep
				if plan.Primitive == "act.drag" {
					inst = r.restoreIfMaximized(ctx, res, inst)
				}
				ok, att := r.actAndVerify(ctx, res, plan, inst, attempt)
				r.rep = nil
				ep.Attempts = append(ep.Attempts, att)

				r.setPhase(PhaseLearn)
				r.subtask(5, "Learn from the outcome", true, nil)
				r.learn(inst, att)
				if err := r.s.Flush(); err != nil {
					logf("flush failed: %v", err)
				}
				r.subtask(5, fmt.Sprintf("Learned from %s outcome", att.Outcome), false, nil)
				if ok {
					r.learnPatterns(res, plan, inst, rep, ep.Expectations)
					return r.finish(executionengine.StatusCompleted, fmt.Sprintf("%s: %s, %s confirmed after %s", ep.Request, r.describePlan(plan), r.expectedName(), r.actualDur()))
				}
				if ctx.Err() != nil {
					return r.cancel(ctx)
				}
				if att.Note != "" {
					notes = append(notes, att.Note)
				}
				logf("way %d attempt %d on %s failed: %s", pi+1, attempt, res.ConceptName, att.Note)
				if att.Outcome == "error" {
					break // nothing was done: the way itself is not usable, the instance is not at fault
				}
				r.failed = append(r.failed, inst.Rect)
				// A menu or dialog the way opened is closed before the next way.
				r.closeAfter(ctx, plan)
				if plan.Primitive == "act.run" && n+1 < len(cmds) {
					notes = append(notes, fmt.Sprintf("%s did not start anything", cmds[n]))
				}
			}
		}
		// Fast-fail if we tried to open a known program that has no installed
		// binary or .desktop entry on this machine (no point retrying 4 rounds).
		if round == 0 && res.ActionID == "act.open" && r.s.graph.IsA(actOn, "program") && !r.anyCommandInstalled(actOn) {
			msg := fmt.Sprintf("%s is not installed on this computer (no matching command or desktop entry found)", res.ConceptName)
			r.s.Memory().SetFact("installed:"+strings.ToLower(res.ConceptName), actOn, false, 1.0, "probe", 2*time.Minute)
			r.event("judge", actOn, "env.installed", msg)
			return r.fail(ctx, msg)
		}
	}
	if len(notes) == 0 {
		notes = append(notes, "no usable way")
	}
	if timedOut() {
		notes = append(notes, fmt.Sprintf("gave up after %s of trying", r.deps.MaxTime.Round(time.Second)))
	}
	return r.fail(ctx, fmt.Sprintf("%s did not succeed: %s", goal, strings.Join(uniqStrings(notes), "; ")))
}

// describePlan is the text form of a way: the goal, the primitive action
// that performs it and what it acts on, named as the graph names them.
func (r *Runner) describePlan(p Plan) string {
	name := func(id string) string {
		if c, ok := r.s.graph.Get(id); ok && c.Name != "" {
			return c.Name
		}
		return shortName(id)
	}
	if p.Goal == p.Primitive {
		return name(p.Primitive)
	}
	text := fmt.Sprintf("%s by %s", name(p.Goal), name(p.Primitive))
	if p.Target != "" {
		text += " on " + name(p.Target)
	}
	if key, _ := p.Params["key"].(string); key != "" {
		text += " (key " + key + ")"
	}
	if cmd, _ := p.Params["cmd"].(string); cmd != "" {
		text += " (" + cmd + ")"
	}
	if p.Params["where"] == "outside" {
		text += " (outside)"
	}
	return text
}

// shortName strips a concept namespace: act.close → close.
func shortName(id string) string {
	if i := strings.LastIndex(id, "."); i >= 0 && i < len(id)-1 {
		return id[i+1:]
	}
	return id
}

func uniqStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// recognizeRepresentative finds the target concept on something that
// represents it (an icon or a launcher known to be the target).
func (r *Runner) recognizeRepresentative(ctx context.Context, res *Resolution, plan Plan) (*Instance, *Instance) {
	for i := 0; i < r.deps.RecognizeAttempts; i++ {
		obs := r.observe(ctx, true)
		if obs == nil {
			return nil, nil
		}
		pairs := r.s.Representatives(ctx, obs, res.ConceptID, plan.Target)
		// The representative whose pattern matched best is tried first.
		sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].Target.Anchor.Conf > pairs[j].Target.Anchor.Conf })
		for _, pair := range pairs {
			if r.wasFailed(pair.Target.Rect) {
				continue
			}
			r.recogRef = obs
			r.ep.Instances = []*Instance{pair.Target}
			r.ep.Chain = pair.Target.Chain
			r.subtask(2, fmt.Sprintf("%s found on a %s at %s (way: %s)", res.ConceptName, pair.Representative.ConceptName, fmtRect(pair.Representative.Rect), r.describePlan(plan)), true, nil)
			return pair.Target, pair.Representative
		}
		if i < r.deps.RecognizeAttempts-1 {
			select {
			case <-ctx.Done():
				return nil, nil
			case <-time.After(r.deps.RetryDelay):
			}
		}
	}
	return nil, nil
}

// unknownRepresentative explains, without guessing, why a representative
// way could not be used: which representatives were seen and that none is
// known to be the target. It also asks the user to show it once: while the
// request is pending the engine learns which representative is the target
// from the user's own action.
func (r *Runner) unknownRepresentative(ctx context.Context, res *Resolution, plan Plan) []string {
	if !r.s.hasPrototypeProber(res.ConceptID) {
		return []string{fmt.Sprintf("no %s on screen to act on", res.ConceptName)}
	}
	repName := plan.Target
	if c, ok := r.s.graph.Get(plan.Target); ok {
		repName = c.Name
	}
	// Candidates are everything the probers proposed for the representative
	// concept (dock items, icons), not only fully identified instances: a
	// launcher's identification is marginal and changes under the cursor.
	candidates := r.representativeRects(plan.Target)
	var windows []Rect
	for _, inst := range r.ep.OnScreen {
		if inst.Identified && inst.ConceptID == CWindow {
			windows = append(windows, inst.Rect)
		}
	}
	if len(candidates) == 0 {
		return []string{fmt.Sprintf("no %s on screen to act on", repName)}
	}
	return []string{fmt.Sprintf("none of the %d %s(s) on screen is known to be the %s", len(candidates), repName, res.ConceptName)}
}

// representativeRects lists the rects probers proposed for a concept on the
// latest frame (its own probers and those of the concepts it borrows).
func (r *Runner) representativeRects(conceptID string) []Rect {
	obs := r.s.LatestFrame()
	if obs == nil {
		return nil
	}
	var out []Rect
	seen := map[Rect]bool{}
	add := func(rc Rect) {
		if rc.Area() > 0 && !seen[rc] {
			seen[rc] = true
			out = append(out, rc)
		}
	}
	for _, cid := range append([]string{conceptID}, r.s.graph.AnchorConcepts(conceptID)...) {
		for _, e := range obs.Evidence(cid) {
			if e.Conf >= 0.3 {
				add(e.Rect)
			}
		}
	}
	return out
}

func (r *Runner) hasPrototypeProber(conceptID string) bool { return r.s.hasPrototypeProber(conceptID) }

// learnPatterns stores what a success taught: the pixel pattern of the
// representative that stood for the target and of the result it produced.
// learnPatterns keeps what a success showed: the pixel pattern of the thing
// that was acted on (a button, an icon) and of the result it produced (the
// program's window), so both are found again later. This is memory, not
// training: nothing is adjusted when a task fails.
func (r *Runner) learnPatterns(res *Resolution, plan Plan, inst, rep *Instance, exps []*ExpectationState) {
	if r.recogRef == nil {
		return
	}
	px := &Pixels{obs: r.recogRef, prober: "pixel.prototype"}
	target := inst
	if rep != nil {
		target = rep
	}
	owner := res.ActOn
	if !r.s.hasPrototypeProber(owner) {
		owner = res.ConceptID
	}
	if r.s.hasPrototypeProber(owner) && target.Anchor != nil {
		if cr, ok := rectFromDetails(target.Anchor.Details); ok && cr.Area() > 0 {
			if added, err := r.s.CapturePrototype(owner, px, cr); err == nil && added {
				r.event("learn", owner, "pixel.prototype", fmt.Sprintf("pattern of the %s captured (%s)", target.ConceptName, res.ConceptName))
			}
		}
	}
	// The result (the program's window) is how the target is found later.
	if r.s.hasPrototypeProber(res.ConceptID) {
		if f := r.s.LatestFrame(); f != nil {
			pxf := &Pixels{obs: f, prober: "pixel.prototype"}
			for _, e := range exps {
				if e.Status == "met" && !e.Gone && e.Rect.Area() >= 8000 {
					if added, err := r.s.CapturePrototype(res.ConceptID, pxf, e.Rect); err == nil && added {
						r.event("learn", res.ConceptID, "pixel.prototype", fmt.Sprintf("pattern of the resulting %s captured for %s", e.ConceptName, res.ConceptName))
					}
				}
			}
		}
	}
}

// usablePlans filters the ways that can be tried now: a way that needs a
// concept on screen is dropped (with an event) while that concept is absent,
// and so is a way that needs knowledge the engine does not have (a command).
// openRequirements opens what the ways need and what is not on screen: for
// every requirement that the concept space knows a program command for, the
// program is started and looked for. It reports whether anything was opened.
func (r *Runner) openRequirements(ctx context.Context, plans []Plan, res *Resolution, actOn string) bool {
	opened, tried := false, map[string]bool{}
	for _, p := range plans {
		req := p.Requires
		if req == "" || tried[req] || req == res.ConceptID || req == actOn || r.onScreen(req) || len(r.s.Plans("act.open", req)) == 0 {
			continue
		}
		tried[req] = true
		c, ok := r.s.graph.Get(req)
		if !ok {
			continue
		}
		cands := r.commandsFor(&Resolution{ConceptID: req, ActOn: req, ActionID: "act.open", ConceptName: c.Name}, Plan{Command: true})
		if len(cands) == 0 {
			continue
		}
		r.event("plan", res.ConceptID, "", fmt.Sprintf("%s is needed first and not on screen: starting it (%s)", c.Name, cands[0]))
		r.subtask(2, fmt.Sprintf("Open the %s (needed to %s)", strings.ToLower(c.Name), res.ActionName), true, nil)
		if r.deps.Actuator == nil {
			return false
		}
		if err := r.deps.Actuator.Run(ctx, cands[0]); err != nil {
			r.event("plan", req, "", fmt.Sprintf("could not start %s: %v", c.Name, err))
			continue
		}
		for i := 0; i < 6 && !r.onScreen(req); i++ { // a program takes a moment to show its window
			sleepCtx(ctx, 500*time.Millisecond)
			if ctx.Err() != nil {
				return opened
			}
			r.observe(ctx, false)
		}
		if r.onScreen(req) {
			opened = true
			r.event("met", req, "", fmt.Sprintf("the %s is on screen now", strings.ToLower(c.Name)))
		}
	}
	return opened
}

func (r *Runner) usablePlans(all []Plan, res *Resolution, actOn string) []Plan {
	var out []Plan
	for _, p := range all {
		if p.Command && len(r.commandsFor(res, p)) == 0 {
			r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s skipped: no command for %s is known", r.describePlan(p), res.ConceptName))
			continue
		}
		if p.Requires != "" && !r.onScreen(p.Requires) && p.Requires != res.ConceptID && p.Requires != actOn {
			r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s skipped: needs %s on screen", r.describePlan(p), p.Requires))
			continue
		}
		out = append(out, p)
	}
	return out
}

// ObserveOnce performs a single full observation (used by the debug endpoint).
func (r *Runner) ObserveOnce(ctx context.Context, conceptID string) error {
	obs := r.observe(ctx, true)
	if obs == nil {
		return fmt.Errorf("capture failed")
	}
	if conceptID != "" {
		r.evaluateTarget(obs, conceptID)
	}
	r.emit(true)
	return nil
}

// resolve maps the request to a concept and action, locally first.
func (r *Runner) resolve(ctx context.Context) *Resolution {
	res := ResolveLocal(r.s.graph, r.deps.Request)
	if res != nil {
		res.By = "local"
		r.event("resolve", res.ConceptID, "", "local tokenizer: "+strings.Join(res.Tokens, " "))
		r.emit(true)
		return res
	}
	if r.deps.LLM == nil || !r.s.LLMAllowed() {
		return nil
	}
	r.ep.LLMRequests++
	if r.deps.LLMRequests != nil {
		r.deps.LLMRequests(1)
	}
	llmCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	res = ResolveWithLLM(llmCtx, r.deps.LLM, r.deps.Provider, r.deps.Model, r.deps.Thinking, r.s.graph, r.deps.Request)
	if res != nil {
		res.By = "llm"
	} else if llmCtx.Err() != nil {
		r.s.RecordLLMFailure(llmCtx.Err())
	}
	return res
}

// taskableNames lists the concepts a request can target.
func (r *Runner) taskableNames() []string {
	var out []string
	for _, c := range r.s.graph.Concepts() {
		if c.Taskable {
			out = append(out, c.Name)
		}
	}
	return out
}

// observe captures a frame and, on full observations, evaluates every
// salient concept so the UI shows what currently exists on the screen.
// observe captures a frame. Light observations (verification polls) may reuse
// the sentinel's frame, but only one captured after notBefore: a frame from
// before the action would show the world the action was meant to change.
func (r *Runner) observe(ctx context.Context, full bool, notBefore ...time.Time) *Observation {
	if r.deps.Capture == nil || ctx.Err() != nil {
		return nil
	}
	t0 := time.Now()
	var img image.Image
	var err error
	if !full {
		// A sentinel frame is reused only if it is newer than everything
		// seen so far in this episode: polling the same frame twice would
		// keep showing the world before the action.
		if f := r.s.SentinelFrame(); f != nil && (len(notBefore) == 0 || f.At.After(notBefore[0])) && f.At.After(r.lastLightAt) && time.Since(f.At) < 2*time.Second {
			img = f.Img // the sentinel already captured the screen moments ago
		}
	}
	r.lastLightAt = time.Now()
	if img == nil {
		if r.deps.Capture == nil {
			return nil
		}
		img, err = r.deps.Capture(ctx)
		if err != nil {
			logf("capture failed: %v", err)
			return nil
		}
	}
	latency := time.Since(t0)
	windows := ""
	if r.deps.Windows != nil {
		var w string
		var err error
		for try := 0; try < 3; try++ { // the X connection may not be up yet
			w, err = r.deps.Windows(ctx)
			if err == nil && w != "" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if err == nil {
			windows = w
		} else {
			logf("x11 windows unavailable: %v", err)
		}
	}
	var cur image.Point
	hasCursor := false
	if r.deps.Cursor != nil {
		cur, hasCursor = r.deps.Cursor()
	}
	obs := r.s.NewObservation(img, windows, cur, hasCursor, latency)
	obs.ReadText = full // text is read on full observations, not on every verification poll
	if !full && r.recogRef != nil {
		obs.DiffRef = r.recogRef // verify against the frame before the action
	}
	if env := fmt.Sprintf("%dx%d", obs.W, obs.H); r.s.Env() != env {
		if err := r.s.SetEnv(env); err != nil {
			logf("set env failed: %v", err)
		}
	}
	if full {
		r.evaluateSalient(obs)
	}
	r.ep.Frame = infoOf(obs)
	r.event("observe", "", "", fmt.Sprintf("frame %d: %s, entropy %.3f, %d px probed (%.2f%%)", obs.ID, latency.Round(time.Millisecond), obs.Entropy(), obs.PixelsProbed(), 100*float64(obs.PixelsProbed())/float64(max(1, obs.W*obs.H))))
	r.emit(false)
	return obs
}

// evaluateSalient evaluates every salient concept on the observation — unless
// the screen did not change since the last full observation: identified
// concepts persist through time and are only revalidated when the sentinel
// reports an entropy spike (something actually changed).
func (r *Runner) evaluateSalient(obs *Observation) {
	entropy := obs.Entropy()
	// Something changed when the samples moved (entropy) or when the colors
	// of the screen changed their distribution (a recolored background, a
	// window taking focus) — the latter keeps the structure and is not
	// entropy.
	spike := entropy >= r.s.config.EntropySpike || obs.ColorShift >= 0.08
	if !spike && len(r.ep.OnScreen) > 0 {
		for _, inst := range append(append([]*Instance{}, r.ep.OnScreen...), r.ep.Instances...) {
			inst.LastSeen = obs.At
			inst.Confirmations++
			inst.Posterior = round(inst.Posterior*math.Pow(0.995, float64(obs.At.Sub(inst.FirstSeen))/float64(time.Second)), 3)
		}
		// What the environment is (probed, not seen in pixels) is re-read:
		// the X connection may not have answered on the first frame.
		var kept []*Instance
		for _, inst := range r.ep.OnScreen {
			if c, ok := r.s.graph.Get(inst.ConceptID); ok && c.Kind != KindEnv && !r.envProbed(c) {
				kept = append(kept, inst)
			}
		}
		for _, c := range r.s.graph.Concepts() {
			if !c.Salient || c.Hidden || !r.envProbed(c) {
				continue
			}
			for _, inst := range r.s.NewEvaluator(obs).Evaluate(context.Background(), c.ID, r.s.config.MaxAnchors) {
				if inst.Identified {
					inst.FirstSeen, inst.LastSeen, inst.Confirmations = obs.At, obs.At, 1
					kept = append(kept, inst)
				}
			}
		}
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].Posterior > kept[j].Posterior })
		r.ep.OnScreen = kept
		r.event("persist", "", "", fmt.Sprintf("entropy %.3f below spike %.3f: %d active concepts kept", entropy, r.s.config.EntropySpike, len(r.ep.OnScreen)))
		return
	}
	var onScreen []*Instance
	for _, c := range r.s.graph.Concepts() {
		if !c.Salient || c.Hidden || len(r.s.graph.AnchorConcepts(c.ID)) == 0 {
			continue
		}
		for _, inst := range r.s.NewEvaluator(obs).Evaluate(context.Background(), c.ID, r.s.config.MaxAnchors) {
			if inst.Identified {
				onScreen = append(onScreen, inst)
			}
		}
	}
	sort.SliceStable(onScreen, func(i, j int) bool { return onScreen[i].Posterior > onScreen[j].Posterior })
	// The summary shows the main things on screen; text lines are capped so
	// they never push windows and buttons out of it.
	onScreen = capKind(onScreen, "desktop.label", 4)
	onScreen = capKind(onScreen, "desktop.icon", 6)
	if len(onScreen) > 24 {
		onScreen = onScreen[:24]
	}
	// Environment statistics come from frames whose probers actually ran.
	r.s.ObserveEnv(obs)
	// Instances seen before keep their identity and history.
	for _, inst := range onScreen {
		inst.FirstSeen = obs.At
		inst.LastSeen = obs.At
		inst.Confirmations = 1
		for _, prev := range r.ep.OnScreen {
			if prev.ConceptID == inst.ConceptID && prev.Rect.IoU(inst.Rect) >= 0.7 {
				inst.FirstSeen = prev.FirstSeen
				inst.Confirmations = prev.Confirmations + 1
			}
		}
	}
	r.ep.OnScreen = onScreen
	r.s.Memory().SyncObservation(obs.At, onScreen, r.s.graph)
	if spike {
		r.event("spike", "", "", fmt.Sprintf("entropy %.3f ≥ %.3f: concepts revalidated", entropy, r.s.config.EntropySpike))
	}
	if r.ep.Target != nil {
		r.evaluateTarget(obs, r.ep.Target.ConceptID)
	}
}

// envProbed reports whether a concept is recognized by probing the
// environment (its probers are of the env kind) rather than from pixels.
func (r *Runner) envProbed(c *Concept) bool {
	for _, pid := range c.Probers {
		if p := r.s.registry.Get(pid); p != nil && p.Kind() == "env" {
			return true
		}
	}
	return false
}

// evaluateTarget evaluates the target concept of the episode.
func (r *Runner) evaluateTarget(obs *Observation, conceptID string) {
	instances := r.s.NewEvaluator(obs).Evaluate(context.Background(), conceptID, r.s.config.MaxAnchors)
	if len(instances) > 6 {
		instances = instances[:6]
	}
	r.ep.Instances = instances
	if len(instances) > 0 {
		r.ep.Chain = instances[0].Chain
		if instances[0].Posterior > r.bestPost {
			r.bestPost = instances[0].Posterior
			r.bestChain = instances[0].Chain
			for _, item := range instances[0].Chain {
				if item.Status == StatusFailed {
					r.bestReason = fmt.Sprintf("best candidate failed %q (%s)", item.ConceptName, item.Note)
					break
				}
			}
			if r.bestReason == "" && !instances[0].Identified {
				r.bestReason = fmt.Sprintf("best candidate p=%.2f below threshold %.2f", instances[0].Posterior, r.s.config.IdentifyThreshold)
			}
		}
	}
}

// recognize observes until an instance of the concept is identified: the
// best identified one, or for the background the largest.
func (r *Runner) recognize(ctx context.Context, conceptID string) *Instance {
	if conceptID == "desktop" {
		if inst := r.backgroundInstance(conceptID); inst != nil {
			return inst
		}
	}
	if conceptID == "display" {
		// The whole display is the target of object-less requests; nothing to recognize.
		screen := obsRectSize(r)
		c, _ := r.s.graph.Get("display")
		name := "display"
		if c != nil {
			name = c.Name
		}
		inst := &Instance{ID: "display", ConceptID: conceptID, ConceptName: name, Rect: screen, Prior: 1, Posterior: 1, Identified: true, EvaluatedAt: time.Now()}
		r.ep.Instances = []*Instance{inst}
		return inst
	}
	for i := 0; i < r.deps.RecognizeAttempts; i++ {
		obs := r.observe(ctx, true)
		if obs == nil {
			return nil
		}
		var best *Instance
		where := ""
		if r.ep.Target != nil {
			where, _ = r.ep.Target.Params["where"].(string)
		}
		better := func(a, b *Instance) bool {
			if b == nil {
				return true
			}
			// The instance where the request says it is comes first.
			if ka, kb := cornerScore(where, a.Rect, obs), cornerScore(where, b.Rect, obs); ka != kb {
				return ka > kb
			}
			// Then what was named or learned over what merely looks the part.
			if ta, tb := anchorTrust(a.Anchor), anchorTrust(b.Anchor); ta != tb {
				return ta > tb
			}
			return a.Posterior > b.Posterior
		}
		for _, inst := range r.s.NewEvaluator(obs).Evaluate(ctx, conceptID, r.s.config.MaxAnchors) {
			if !inst.Identified || r.wasFailed(inst.Rect) {
				continue
			}
			if conceptID == "background" {
				if best == nil || inst.Rect.Area() > best.Rect.Area() {
					best = inst
				}
				continue
			}
			// Something the way is to bring on screen is taken fresh when
			// it can be: what existed before is not the dialog a key opened.
			stale := r.before != nil && r.existedBefore(inst.Rect)
			bestStale := best != nil && r.existedBefore(best.Rect)
			if best == nil || (stale != bestStale && !stale) || (stale == bestStale && better(inst, best)) {
				best = inst
			}
		}
		if best != nil {
			r.ep.Instances = []*Instance{best}
			r.recogRef = obs
			return best
		}
		if i < r.deps.RecognizeAttempts-1 {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(r.deps.RetryDelay):
			}
		}
	}
	return nil
}

// anchorTrust ranks what proposed an instance: a name read on screen or a
// learned pattern is specific; a generic shape prober proposes many things.
func anchorTrust(a *Evidence) int {
	if a == nil {
		return 0
	}
	switch a.ProberID {
	case "pixel.letters", "pixel.prototype":
		return 3
	case "pixel.cover":
		return 2
	case "pixel.panel-items", "pixel.popup", "pixel.frame", "pixel.regions":
		return 1
	}
	return 1
}

// cornerScore grades how well a rect lies in the screen region a request
// named (1 when nothing was named).
func cornerScore(where string, r Rect, obs *Observation) float64 {
	if where == "" || r.Area() == 0 {
		return 1
	}
	cx, cy := r.Center()
	fx, fy := float64(cx)/float64(max(1, obs.W)), float64(cy)/float64(max(1, obs.H))
	switch where {
	case "top-left":
		return 1 - (fx+fy)/2
	case "top-right":
		return 1 - ((1-fx)+fy)/2
	case "bottom-left":
		return 1 - (fx+(1-fy))/2
	case "bottom-right":
		return 1 - ((1-fx)+(1-fy))/2
	case "top":
		return 1 - fy
	case "bottom":
		return fy
	case "left":
		return 1 - fx
	case "right":
		return fx
	case "middle", "center":
		return 1 - (math.Abs(fx-0.5) + math.Abs(fy-0.5))
	}
	return 1
}

// backgroundInstance is a spot of desktop background not covered by any
// identified concept: where "right click the desktop" happens.
func (r *Runner) backgroundInstance(conceptID string) *Instance {
	screen := obsRectSize(r)
	covered := func(x, y int) bool {
		for _, inst := range r.ep.OnScreen {
			if inst.ConceptID == "desktop.cursor" || inst.ConceptID == conceptID {
				continue
			}
			if inst.Rect.Pad(24).ContainsPoint(x, y) {
				return true
			}
		}
		return false
	}
	cx, cy := screen.Center()
	c, _ := r.s.graph.Get(conceptID)
	name := conceptID
	if c != nil {
		name = c.Name
	}
	for _, p := range [][2]int{{cx, cy}, {screen.X0 + screen.W()/5, cy}, {screen.X1 - screen.W()/5, cy}, {cx, screen.Y0 + screen.H()/4}, {cx, screen.Y1 - screen.H()/4}, {screen.X0 + screen.W()/3, screen.Y0 + screen.H()/3}, {screen.X1 - screen.W()/3, screen.Y1 - screen.H()/3}} {
		if !covered(p[0], p[1]) {
			inst := &Instance{ID: "desktop", ConceptID: conceptID, ConceptName: name, Rect: Rect{X0: p[0] - 20, Y0: p[1] - 20, X1: p[0] + 20, Y1: p[1] + 20}, Prior: 1, Posterior: 1, Identified: true, EvaluatedAt: time.Now()}
			r.ep.Instances = []*Instance{inst}
			return inst
		}
	}
	return nil
}

// instanceWithPart returns, among the identified instances of a concept on
// the recognition frame, one that contains an instance of the part the way
// acts on (nil when none does).
func (r *Runner) instanceWithPart(ctx context.Context, conceptID string, plan Plan) *Instance {
	part := plan.Target
	if part == "" {
		part = plan.Scope
	}
	if r.recogRef == nil || part == "" {
		return nil
	}
	var best *Instance
	cands := r.s.NewEvaluator(r.recogRef).Evaluate(ctx, conceptID, 12)
	for _, inst := range cands {
		if !inst.Identified || r.wasFailed(inst.Rect) {
			continue
		}
		if r.s.findInside(ctx, r.recogRef, part, r.s.ExtentOn(ctx, r.recogRef, inst)) != nil {
			if best == nil || inst.Rect.Area() > best.Rect.Area() {
				best = inst
			}
		}
	}
	return best
}

func (r *Runner) wasFailed(rect Rect) bool {
	for _, f := range r.failed {
		if f.IoU(rect) >= 0.5 {
			return true
		}
	}
	return false
}

// actAndVerify performs one plan on an instance and verifies the expected
// consequence within its time window.
func (r *Runner) actAndVerify(ctx context.Context, res *Resolution, plan Plan, inst *Instance, attempt int) (bool, Attempt) {
	r.setPhase(PhaseAct)
	att := Attempt{Index: attempt, InstanceID: inst.ID, Rect: inst.Rect, Posterior: round(inst.Posterior, 3), ActionID: plan.Primitive, At: time.Now(), Chain: inst.Chain}
	cx, cy := inst.Rect.Center()
	sub := (*Instance)(nil)
	r.plan = plan
	r.before = r.windowsBefore()
	if r.rep != nil && plan.Target != "" {
		// The way acts on the representative (icon/launcher) of the target.
		// A target found inside what represents it (a menu entry naming the
		// program, inside the menu) is acted on where it is, not in the
		// middle of the menu.
		if !(r.rep.Rect.Pad(6).ContainsPoint(cx, cy) && inst.Rect.Area() < r.rep.Rect.Area()/2) {
			sub = r.rep
			cx, cy = sub.Rect.Center()
		}
	} else if tgt := plan.Target; tgt != "" && tgt != res.ConceptID {
		// The way acts on a part of the target (e.g. the close button of a window).
		sub = r.s.findInside(ctx, r.recogRef, tgt, r.s.ExtentOn(ctx, r.recogRef, inst))
		if sub == nil {
			att.Outcome = "error"
			if c, ok := r.s.graph.Get(tgt); ok {
				att.Note = fmt.Sprintf("no %s found inside the %s", c.Name, res.ConceptName)
			} else {
				att.Note = "no " + tgt + " found inside the " + res.ConceptName
			}
			r.event("act", tgt, "", att.Note)
			return false, att
		}
		cx, cy = sub.Rect.Center()
	}
	// If the acted instance (or its sub-target, e.g. fm.working-area) probed a
	// specific empty clickRect, aim there instead of the bounding-box center.
	acted := inst
	if sub != nil {
		acted = sub
	}
	if acted != nil && acted.Anchor != nil && acted.Anchor.Details != nil {
		if v, ok := acted.Anchor.Details["clickRect"].(map[string]int); ok {
			cr := Rect{X0: v["x0"], Y0: v["y0"], X1: v["x1"], Y1: v["y1"]}
			if !cr.Empty() {
				cx, cy = cr.Center()
			}
		}
	}
	if plan.Params["where"] == "outside" {
		cx, cy = outsidePoint(inst.Rect, obsRectSize(r))
	}
	r.subtask(3, fmt.Sprintf("%s: %s at (%d,%d)", plan.Goal, plan.Primitive, cx, cy), true, nil)
	actStart := time.Now()
	params := plan.Params
	if params == nil {
		params = map[string]any{}
	}
	var actErr error
	var payload map[string]interface{}
	switch plan.Primitive {
	case "act.move":
		actErr = r.deps.Actuator.MoveTo(ctx, cx, cy)
		payload = map[string]interface{}{"action": "mouseMove", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	case "act.double-click":
		actErr = r.deps.Actuator.DoubleClick(ctx, cx, cy)
		payload = map[string]interface{}{"action": "mouseClickLeftDouble", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	case "act.right-click":
		actErr = r.deps.Actuator.RightClick(ctx, cx, cy)
		payload = map[string]interface{}{"action": "mouseClickRight", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	case "act.scroll":
		amount := -3
		if dir, _ := res.Params["direction"].(string); dir == "up" {
			amount = 3
		}
		actErr = r.deps.Actuator.Scroll(ctx, cx, cy, amount)
		payload = map[string]interface{}{"action": "scrollSmooth", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}, "duration": amount}
	case "act.drag":
		gx, gy, tx, ty, derr := r.dragGeometry(res, plan, inst)
		if derr != nil {
			actErr = derr
		} else {
			cx, cy = gx, gy
			actErr = r.deps.Actuator.DragTo(ctx, gx, gy, tx, ty)
		}
		payload = map[string]interface{}{"action": "dragSmooth", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	case "act.run":
		cmd, _ := params["cmd"].(string)
		var ferr error
		if cmd, ferr = r.fillCommand(res, cmd); ferr != nil {
			actErr = ferr
		} else if cmd == "" {
			actErr = fmt.Errorf("no command to run")
		} else if host, _ := params["host"].(bool); host {
			if params["verify"] == "exit" {
				actErr = r.deps.Actuator.RunSync(ctx, cmd)
			} else {
				actErr = r.deps.Actuator.Run(ctx, cmd)
			}
		} else {
			// Typed where the desktop runs commands: its field has the focus.
			if actErr = r.deps.Actuator.TypeText(ctx, cmd); actErr == nil {
				actErr = r.deps.Actuator.TapKey(ctx, "enter", nil)
			}
		}
		payload = map[string]interface{}{"action": "runCommand", "actionSequenceId": 3, "inputString": cmd}
		if params["verify"] == "exit" {
			payload["exitOk"] = actErr == nil
		}
	case "act.type":
		text, _ := res.Params["text"].(string)
		if t, _ := params["text"].(string); t != "" {
			text = t
		}
		if name, _ := res.Params["name"].(string); name != "" && text == "" {
			text = name // the name of the thing being created
		}
		if text == "" {
			actErr = fmt.Errorf("nothing to type was said")
		} else if key, _ := params["key"].(string); key != "" {
			// A way that opens a field with a key (Ctrl+Shift+N), then types:
			// ensure the target window has keyboard focus before sending the key!
			r.ensureFocused(ctx, inst)
			if k, m, ok := normalizeKey(key); ok {
				actErr = r.deps.Actuator.TapKey(ctx, k, m)
			} else {
				actErr = fmt.Errorf("unknown key %q", key)
			}
			if actErr == nil {
				sleepCtx(ctx, 350*time.Millisecond)
				if actErr = r.deps.Actuator.TypeText(ctx, text); actErr == nil {
					if enter, _ := params["enter"].(bool); enter {
						actErr = r.deps.Actuator.TapKey(ctx, "enter", nil)
					}
				}
			}
		} else if err := r.deps.Actuator.Click(ctx, cx, cy); err == nil {
			actErr = r.deps.Actuator.TypeText(ctx, text)
		} else {
			actErr = err
		}
		payload = map[string]interface{}{"action": "printString", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}, "inputString": text}
	case "act.key":
		key, _ := params["key"].(string)
		var mods []string
		if k, m, ok := normalizeKey(key); ok && len(m) > 0 {
			// A way may name a combination ("ctrl+q", "alt+f4").
			key, mods = k, m
		}
		if key == "" {
			key, _ = res.Params["key"].(string)
		}
		if m, ok := params["mods"].([]string); ok && len(mods) == 0 {
			mods = m
		}
		if m, ok := res.Params["mods"].([]string); ok && len(mods) == 0 {
			mods = m
		}
		if key == "" {
			actErr = fmt.Errorf("no key was named")
		} else {
			// Keys go to whichever window has focus: focus the target window
			// first when acting on a specific window/program (skip Escape on
			// menus/dialogs or bare display key taps).
			if key != "esc" {
				r.ensureFocused(ctx, inst)
			}
			actErr = r.deps.Actuator.TapKey(ctx, key, mods)
		}
		payload = map[string]interface{}{"action": "keyTap", "actionSequenceId": 3, "keyTapString": strings.Join(append(mods, key), "+")}
	case "act.wait":
		payload = map[string]interface{}{"action": "wait", "actionSequenceId": 3, "duration": 0.3}
		sleepCtx(ctx, 300*time.Millisecond)
	default:
		actErr = r.deps.Actuator.Click(ctx, cx, cy)
		if actErr == nil && inst != nil && !inst.Rect.Empty() {
			r.s.Memory().SetFact("focused.rect", inst.ConceptID, inst.Rect, 0.9, "action", 30*time.Second)
		}
		payload = map[string]interface{}{"action": "mouseClickLeft", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	}
	r.reportAction(3, payload)
	if payload["keyTapString"] != nil {
		desc := fmt.Sprintf("%s: %s", plan.Goal, payload["keyTapString"])
		r.event("act", inst.ConceptID, "", desc)
		r.s.Memory().RecordAction(inst.ConceptID, inst.ConceptName, desc)
	} else if plan.Primitive == "act.run" {
		desc := fmt.Sprintf("%s: %s", plan.Goal, payload["inputString"])
		r.event("act", inst.ConceptID, "", desc)
		r.s.Memory().RecordAction(inst.ConceptID, inst.ConceptName, desc)
	} else {
		desc := fmt.Sprintf("%s: %s at (%d,%d)", plan.Goal, plan.Primitive, cx, cy)
		r.event("act", inst.ConceptID, "", desc)
		r.s.Memory().RecordAction(inst.ConceptID, inst.ConceptName, desc)
	}
	if actErr == nil && plan.Params["thenClick"] == "fm.new-folder-entry" {
		// A second click follows the first: the entry its menu offers (the
		// context menu's Create Folder), found by its name, where it opened.
		sleepCtx(ctx, 700*time.Millisecond)
		if obs := r.observe(ctx, false, actStart); obs != nil && ctx.Err() == nil {
			if entry := r.recognize(ctx, "fm.new-folder-entry"); entry != nil && r.deps.Actuator != nil {
				ex, ey := entry.Rect.Center()
				actErr = r.deps.Actuator.Click(ctx, ex, ey)
				r.event("act", entry.ConceptID, "", fmt.Sprintf("%s: %s chosen at (%d,%d)", plan.Goal, entry.ConceptName, ex, ey))
			} else {
				actErr = fmt.Errorf("no Create Folder entry in the context menu")
			}
		}
	}
	if actErr == nil && (plan.Params["thenType"] == "name" || plan.Params["thenType"] == "password") {
		// A control that opens a name field (New Folder): the name goes in. A
		// lock screen: the desktop's password, if it has one, then confirm.
		text, _ := res.Params["name"].(string)
		if plan.Params["thenType"] == "password" {
			text = desktopPassword()
		} else if text == "" {
			text = "New Folder"
		}
		sleepCtx(ctx, 350*time.Millisecond)
		if text != "" {
			actErr = r.deps.Actuator.TypeText(ctx, text)
		}
		if actErr == nil {
			actErr = r.deps.Actuator.TapKey(ctx, "enter", nil)
		}
	}
	if actErr != nil {
		att.Outcome = "error"
		att.Note = actErr.Error()
		r.subtask(3, fmt.Sprintf("%s failed: %v", plan.Goal, actErr), false, nil)
		return false, att
	}
	actDur := time.Since(actStart)
	r.subtask(3, fmt.Sprintf("%s done in %s", plan.Primitive, actDur.Round(time.Millisecond)), false, nil)
	// The expectation clock starts when the action is done: moving the mouse
	// to the target can itself take a while.
	actStart = time.Now()

	exps := r.expectations(res, plan, inst)
	exitVerified := plan.Primitive == "act.run" && plan.Params["verify"] == "exit"
	if exitVerified {
		// The command's exit status is the confirmation: nothing to wait for.
		name := "command exited 0"
		if c, ok := r.s.graph.Get("change"); ok {
			name = c.Name + " (command exited 0)"
		}
		e := &ExpectationState{ConceptID: "change", ConceptName: name, MinMs: 0, MaxMs: 500, Status: "met", ActualMs: time.Since(actStart).Milliseconds(), Posterior: 1}
		r.event("met", e.ConceptID, "", name, e.MinMs, e.MaxMs, e.ActualMs)
		exps = []*ExpectationState{e}
	}
	r.ep.Expectations = exps
	r.setPhase(PhaseVerify)
	var names []string
	for i := range exps {
		exps[i].Status = "waiting"
		what := exps[i].ConceptName
		if exps[i].Gone {
			what = exps[i].ConceptName + " gone"
		}
		names = append(names, fmt.Sprintf("%s in %.1f–%.1fs", what, float64(exps[i].MinMs)/1000, float64(exps[i].MaxMs)/1000))
		r.event("expect", exps[i].ConceptID, "", what, exps[i].MinMs, exps[i].MaxMs, 0)
	}
	r.subtask(4, "Verify "+strings.Join(names, ", "), true, nil)
	met := exitVerified || r.verify(ctx, res, exps, inst, actStart)
	if met {
		att.Outcome = "met"
		for _, e := range exps {
			if e.Status == "met" {
				att.LatencyMs = e.ActualMs
				break
			}
		}
		r.s.Memory().RecordEvent("goal-met", res.ConceptID, res.ConceptName, fmt.Sprintf("%s %s confirmed", res.ActionName, res.ConceptName), att.LatencyMs)
		if res.ActionID == "act.open" && res.ConceptID != "display" {
			r.s.Memory().SetFact("last.opened", res.ConceptID, res.ConceptName, 0.95, "action", 0)
		}
		if res.ActionID == "act.create" {
			if name, _ := res.Params["name"].(string); name != "" {
				r.s.Memory().SetFact("last.created", res.ConceptID, name, 0.95, "action", 0)
			}
		}
		r.subtask(4, fmt.Sprintf("Expected %s observed after %dms", strings.Join(names, ", "), att.LatencyMs), false, nil)
	} else {
		att.Outcome = "missed"
		var notes []string
		for _, e := range exps {
			if e.Status == "missed" {
				notes = append(notes, fmt.Sprintf("%s not confirmed within %.1fs", e.ConceptName, float64(e.MaxMs)/1000))
			}
		}
		att.Note = strings.Join(notes, "; ")
		if att.Note == "" {
			att.Note = "canceled"
		}
		r.s.Memory().RecordEvent("goal-missed", res.ConceptID, res.ConceptName, att.Note, time.Since(actStart).Milliseconds())
		r.subtask(4, att.Note, false, nil)
	}
	return met, att
}

func intParam(params map[string]any, key string) int {
	switch v := params[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// expectations derives the expected consequences of the goal (or of the
// primitive that performs it) from the target concept's lineage. Without any,
// the screen must merely change.
func (r *Runner) expectations(res *Resolution, plan Plan, inst *Instance) []*ExpectationState {
	var out []*ExpectationState
	seen := map[string]bool{}
	lineage := r.s.graph.Lineage(res.ConceptID)
	for _, cid := range r.s.graph.Lineage(res.ActOn) {
		if cid != res.ConceptID && !r.s.graph.IsA(res.ConceptID, cid) {
			lineage = append(lineage, cid)
		}
	}
	// Acting on a target through one of its parts (a program through its
	// window) also brings the expectations of that part.
	if plan.Scope != "" && r.s.graph.HasPartTo(res.ActOn, plan.Scope) {
		lineage = append(lineage, plan.Scope)
	}
	for _, cid := range lineage {
		for _, e := range r.s.graph.Out(cid, RelExpect) {
			after := false
			for _, a := range e.MetaStrings("after") {
				if a == res.ActionID || a == plan.Primitive {
					after = true
				}
			}
			gone := e.MetaBool("gone") || e.To == "not-exist"
			key := e.To + "|" + fmt.Sprint(gone) + "|" + e.MetaString("spatial")
			if !after || seen[key] {
				continue
			}
			seen[key] = true
			c, _ := r.s.graph.Get(e.To)
			state := &ExpectationState{ConceptID: e.To, Relation: e.MetaString("spatial"), Gone: gone, MinMs: int64(e.MetaFloat("minMs")), MaxMs: int64(e.MetaFloat("maxMs"))}
			if c != nil {
				state.ConceptName = c.Name
			}
			if gone {
				state.ConceptID = res.ConceptID
				state.ConceptName = res.ConceptName
				state.Relation = ""
			}
			if state.MaxMs <= 0 {
				state.MaxMs = 3000
			}
			if state.MinMs < 0 {
				state.MinMs = 0
			}
			// Nothing is instant: the window of the look is at least as long
			// as the thing takes to appear (a menu a moment, a browser seconds).
			if dmin, dmax, ok := r.s.DurationMs(state.ConceptID); ok {
				if state.MinMs < dmin {
					state.MinMs = dmin
				}
				if state.MaxMs < dmax {
					state.MaxMs = dmax
				}
			}
			out = append(out, state)
		}
	}
	if res.ActionID == "act.set" {
		// Setting a property: the value (a color, a state) must be observed
		// on the thing that was set, whatever way did it.
		if v, ok := res.Params["value"].(string); ok && v != "" && v != res.ConceptID {
			if c, ok := r.s.graph.Get(v); ok {
				minMs, maxMs := int64(300), int64(6000)
				if host, _ := plan.Params["host"].(bool); host {
					minMs, maxMs = 500, 8000
				}
				out = append(out, &ExpectationState{ConceptID: v, ConceptName: c.Name, Relation: "on-target", MinMs: minMs, MaxMs: maxMs})
			}
		}
	}
	if plan.Primitive == "act.drag" {
		if exp := r.dragExpectation(res, plan, inst); exp != nil {
			out = append(out, exp)
		}
	}
	// Maximizing is confirmed by the window filling the screen — not by any
	// change (clicking the wrong button changes the screen too); minimizing
	// by the window no longer being shown.
	if plan.Primitive == "act.click" && plan.Target == "desktop.window-button.maximize" {
		out = append(out, &ExpectationState{ConceptID: CWindow, ConceptName: res.ConceptName + " filling the screen", Relation: "fills-screen", MinMs: 200, MaxMs: 3000})
	}
	if plan.Primitive == "act.click" && plan.Target == "desktop.window-button.minimize" {
		out = append(out, &ExpectationState{ConceptID: CWindow, ConceptName: res.ConceptName, Gone: true, MinMs: 100, MaxMs: 2500})
	}
	if plan.Primitive == "act.move" && len(out) == 0 {
		aboutCursor := r.s.graph.IsA(res.ActOn, "desktop.cursor")
		for _, w := range res.Tokens {
			if w == "mouse" || w == "cursor" || w == "pointer" {
				aboutCursor = true
			}
		}
		if aboutCursor {
			if c, ok := r.s.graph.Get("desktop.cursor"); ok {
				out = append(out, &ExpectationState{ConceptID: "desktop.cursor", ConceptName: c.Name + " at " + res.ConceptName, Relation: "cursor-on-acted", MinMs: 0, MaxMs: 1000})
			}
		} else if exp := r.dragExpectation(res, plan, inst); exp != nil {
			// Moving the cursor is not moving the window: what must be seen
			// is the thing where the request wanted it.
			exp.MinMs, exp.MaxMs = 200, 2500
			out = append(out, exp)
		}
	}
	if len(out) == 0 {
		if c, ok := r.s.graph.Get("change"); ok {
			out = append(out, &ExpectationState{ConceptID: "change", ConceptName: c.Name, MinMs: 50, MaxMs: 1500})
		}
	}
	return out
}

// verify watches the screen until every expectation is met or its time
// window ends. It does not re-probe the whole screen: the sentinel keeps
// sampling in the background, each poll looks only where the expected
// concept is supposed to appear, and a sequential test inside the prober
// decides how much confirmation is enough.
func (r *Runner) verify(ctx context.Context, res *Resolution, exps []*ExpectationState, inst *Instance, actStart time.Time) bool {
	poll := r.deps.PollBase
	for {
		meetAlternatives(exps)
		pending := pendingExpectations(exps)
		if len(pending) == 0 {
			return allMet(exps)
		}
		if ctx.Err() != nil {
			for _, e := range pending {
				e.Status = "missed"
			}
			return false
		}
		elapsed := time.Since(actStart)
		deadline := time.Duration(math.MaxInt64)
		for _, e := range pending {
			if d := time.Duration(e.MaxMs) * time.Millisecond; d < deadline {
				deadline = d
			}
		}
		if elapsed >= deadline {
			for _, e := range pending {
				if time.Duration(e.MaxMs)*time.Millisecond <= elapsed {
					e.Status = "missed"
					r.event("missed", e.ConceptID, "", fmt.Sprintf("%s not seen within %.1fs", e.ConceptName, float64(e.MaxMs)/1000), e.MinMs, e.MaxMs, elapsed.Milliseconds())
				}
			}
			continue
		}
		// Where to look: the area around the acted instance where the
		// expectation is supposed to show up (below a button for a menu).
		// Every place the expected thing may show up in (above a bottom
		// panel, below a top one, near) — the union, so the look for it is
		// not narrowed to the first alternative.
		var hint Rect
		for _, e := range pending {
			if h := expectedArea(e.Relation, inst.Rect, obsRectSize(r)); !h.Empty() {
				if hint.Empty() {
					hint = h
				} else {
					hint = Rect{X0: min(hint.X0, h.X0), Y0: min(hint.Y0, h.Y0), X1: max(hint.X1, h.X1), Y1: max(hint.Y1, h.Y1)}
				}
			}
		}
		sleep := min(poll, deadline-elapsed)
		if !sleepCtx(ctx, sleep) {
			for _, e := range pending {
				e.Status = "missed"
			}
			return false
		}
		poll = min(time.Duration(float64(poll)*1.5), r.deps.PollMax)
		obs := r.observe(ctx, false, actStart)
		if obs == nil {
			return false
		}
		obs.Hint = hint
		ev := r.s.NewEvaluator(obs)
		for pass := 0; pass < 2; pass++ {
			if pass == 1 {
				// The places the thing was looked for were a focus, not a
				// limit: when nothing turned up there, the whole screen is
				// looked at once more (the thing may open somewhere else).
				if hint.Empty() || len(pendingExpectations(exps)) == 0 {
					break
				}
				obs.Hint = Rect{}
				for _, pid := range []string{"pixel.menu", "pixel.popup", "pixel.frame", "pixel.cover", "pixel.delta-window", "pixel.regions"} {
					obs.Rerun(pid)
				}
				ev = r.s.NewEvaluator(obs)
				pending = pendingExpectations(exps)
				r.event("explore", "", "", "not seen where it was expected: looking over the whole screen")
			}
			for _, e := range pending {
				if e.ConceptID == "change" {
					if frameChanged(obs) || rectChanged(obs, inst.Rect) {
						e.Status = "met"
						e.ActualMs = time.Since(actStart).Milliseconds()
						e.Posterior = 1
						r.event("met", e.ConceptID, "", "screen changed", e.MinMs, e.MaxMs, e.ActualMs)
					}
					continue
				}
				if e.Relation == "cursor-on-acted" {
					// Moving: the cursor itself must now be on the target.
					if obs.HasCursor && inst.Rect.ContainsPoint(obs.CursorX, obs.CursorY) {
						e.Status = "met"
						e.ActualMs = time.Since(actStart).Milliseconds()
						e.Posterior = 1
						e.Rect = Rect{X0: obs.CursorX - 8, Y0: obs.CursorY - 8, X1: obs.CursorX + 8, Y1: obs.CursorY + 8}
						r.event("met", e.ConceptID, "", fmt.Sprintf("cursor at (%d,%d)", obs.CursorX, obs.CursorY), e.MinMs, e.MaxMs, e.ActualMs)
					}
					continue
				}
				if e.Relation == "on-target" {
					// The value (a color) is observed on the thing that was set.
					for _, cand := range ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors) {
						if !cand.Identified {
							continue
						}
						if cand.Rect.Overlaps(inst.Rect) || inst.Rect.ContainmentOf(cand.Rect) >= 0.5 || cand.Rect.ContainmentOf(inst.Rect) >= 0.5 {
							e.Status = "met"
							e.ActualMs = time.Since(actStart).Milliseconds()
							e.Posterior = round(cand.Posterior, 3)
							e.Rect = cand.Rect
							r.ep.Chain = append(r.ep.Chain, cand.Chain...)
							r.event("met", e.ConceptID, "", fmt.Sprintf("%s observed on the %s (p=%.2f)", e.ConceptName, res.ConceptName, cand.Posterior), e.MinMs, e.MaxMs, e.ActualMs)
							break
						}
					}
					continue
				}
				if e.Relation == "fills-screen" {
					// A window that covers (almost) the whole screen is a
					// maximized one; a window of the desktop's color that merely
					// changed does not count, nor does the desktop itself.
					screen := obsRectSize(r)
					for _, cand := range ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors) {
						if !cand.Identified || r.looksLikeMenu(ev, cand.Rect) {
							continue
						}
						if cand.Rect.Area() >= screen.Area()*85/100 && cand.Rect.W() >= screen.W()*95/100 && cand.Rect.H() >= screen.H()*85/100 {
							e.Status = "met"
							e.ActualMs = time.Since(actStart).Milliseconds()
							e.Posterior = round(cand.Posterior, 3)
							e.Rect = cand.Rect
							r.ep.Chain = append(r.ep.Chain, cand.Chain...)
							r.event("met", e.ConceptID, "", fmt.Sprintf("%s fills the screen at (%d,%d) p=%.2f", e.ConceptName, cand.Rect.X0, cand.Rect.Y0, cand.Posterior), e.MinMs, e.MaxMs, e.ActualMs)
							break
						}
					}
					continue
				}
				if e.Relation == "at-rect" {
					// The window now is where it was moved to (or snapped/tiled
					// to the target edge), and actually moved from its old rect.
					for _, cand := range ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors) {
						if !cand.Identified {
							continue
						}
						moved := abs64(cand.Rect.X0-inst.Rect.X0) > 25 || abs64(cand.Rect.Y0-inst.Rect.Y0) > 25
						nearTarget := cand.Rect.IoU(e.Rect) >= 0.35 ||
							(abs64(cand.Rect.X0-e.Rect.X0) <= 60 && abs64(cand.Rect.Y0-e.Rect.Y0) <= 80)
						snappedSide := moved && ((e.Rect.X0 <= 40 && cand.Rect.X0 <= 60) ||
							(e.Rect.X1 >= obs.W-40 && cand.Rect.X1 >= obs.W-60))
						if nearTarget || snappedSide {
							e.Status = "met"
							e.ActualMs = time.Since(actStart).Milliseconds()
							e.Posterior = round(cand.Posterior, 3)
							e.Rect = cand.Rect
							r.ep.Chain = append(r.ep.Chain, cand.Chain...)
							r.event("met", e.ConceptID, "", fmt.Sprintf("%s at (%d,%d) p=%.2f", e.ConceptName, cand.Rect.X0, cand.Rect.Y0, cand.Posterior), e.MinMs, e.MaxMs, e.ActualMs)
							break
						}
					}
					continue
				}
				if e.Gone {
					// The concept must have disappeared: nothing identified there
					// any more (static probers only: a change is not a menu) and
					// the pixels of the acted instance must have changed.
					obs.StaticOnly = true
					still := false
					for _, cand := range ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors) {
						if cand.Identified && cand.Rect.IoU(inst.Rect) >= 0.3 {
							still = true
						}
					}
					obs.StaticOnly = false
					elapsed := time.Since(actStart)
					// The concept was identified before the action (the instance was
					// acted on) and is not identified any more: it is gone. Pixel
					// change is not required — a window of the desktop's color
					// barely changes the pixels when it closes.
					// When windows are stacked at overlapping rects, closing the
					// frontmost window reveals the one underneath at a similar
					// rect. Never false-positive on hover/focus/caret changes:
					// if X11 window list is available, trust window-count drop;
					// otherwise require the window's interior to be largely replaced.
					stackedClosed := false
					if still && (e.ConceptID == CWindow || r.s.graph.IsA(e.ConceptID, CWindow)) {
						ref := obs.DiffRef
						if ref == nil {
							ref = obs.Prev()
						}
						if ref != nil {
							nNow, nBefore := x11WindowCount(obs), x11WindowCount(ref)
							if nNow >= 0 && nBefore >= 0 {
								if nNow < nBefore {
									stackedClosed = true
								}
							} else if interiorReplaced(obs, ref, inst.Rect) {
								stackedClosed = true
							}
						}
					}
					if (!still || stackedClosed) && elapsed >= time.Duration(e.MinMs)*time.Millisecond {
						e.Status = "met"
						e.ActualMs = elapsed.Milliseconds()
						e.Rect = inst.Rect
						note := e.ConceptName + " gone"
						if stackedClosed {
							note = e.ConceptName + " closed (stacked window revealed)"
						}
						r.event("met", e.ConceptID, "", note, e.MinMs, e.MaxMs, e.ActualMs)
					}
					continue
				}
				candidates := ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors)
				// What a way brings on screen (a program's window, a run dialog)
				// is new: windows that existed before the action do not count.
				// What an action brings on screen is new: a window it opened, a menu
				// it popped up. Structures that were there before (a tray that
				// happens to look like a menu) do not confirm anything.
				fresh := (r.s.graph.IsA(e.ConceptID, CWindow) || r.s.graph.IsA(e.ConceptID, CMenu)) && !e.Gone
				if fresh && e.Polls < 2 {
					var desc []string
					for _, c := range candidates {
						desc = append(desc, fmt.Sprintf("%+v p=%.2f id=%v menu=%v before=%v", c.Rect, c.Posterior, c.Identified, r.looksLikeMenu(ev, c.Rect), r.existedBefore(c.Rect)))
					}
					logf("verify window: %d candidates %s", len(candidates), strings.Join(desc, " | "))
				}
				for _, cand := range candidates {
					if !cand.Identified {
						continue
					}
					if e.Relation != "" && spatialConf(e.Relation, cand.Rect, inst.Rect) < 0.5 {
						continue
					}
					if fresh && r.existedBefore(cand.Rect) {
						continue
					}
					if fresh && r.s.graph.IsA(e.ConceptID, CWindow) && !r.s.graph.IsA(e.ConceptID, CMenu) && r.looksLikeMenu(ev, cand.Rect) {
						continue // a submenu that opened is not the program's window
					}
					e.Status = "met"
					e.ActualMs = time.Since(actStart).Milliseconds()
					e.Posterior = round(cand.Posterior, 3)
					e.Rect = cand.Rect
					// How much probing confirmed it (the sequential test of
					// whichever prober saw it, on any candidate).
					for _, other := range candidates {
						for _, item := range other.Chain {
							for _, evd := range item.Evidence {
								if tv, ok := evd.Details["test"].(TestView); ok {
									tvCopy := tv
									e.Test = &tvCopy
								}
							}
						}
					}
					r.ep.Chain = append(r.ep.Chain, cand.Chain...)
					r.event("met", e.ConceptID, "", fmt.Sprintf("%s at (%d,%d) p=%.2f", e.ConceptName, cand.Rect.X0, cand.Rect.Y0, cand.Posterior), e.MinMs, e.MaxMs, e.ActualMs)
					break
				}
			}
			for _, e := range pending {
				e.Polls++
			}
			r.ep.Frame = infoOf(obs)
			r.emit(false)
		}
	}
}

// looksLikeMenu reports whether a window candidate is a menu (a submenu
// that opened where the entry was): a menu has no header of its own and is
// recognized as one by the menu probers.
func (r *Runner) looksLikeMenu(ev *Evaluator, rect Rect) bool {
	// A large application window (e.g. file manager, terminal, browser) is not
	// a context menu or submenu, even if its body contains regular text lines.
	if rect.W() >= 480 && rect.H() >= 360 {
		return false
	}
	for _, m := range ev.Evaluate(context.Background(), CMenu, 12) {
		if !m.Identified {
			continue
		}
		// The thing must BE the menu, not merely hold a menu-shaped part
		// (a window's list of settings rows looks like a menu's lines).
		if m.Rect.IoU(rect) >= 0.5 || m.Rect.ContainmentOf(rect) >= 0.7 {
			return true
		}
	}
	return false
}

// restoreIfMaximized takes a window out of a maximized state before it is
// dragged: a maximized window has nowhere to go, and dragging it would
// only un-maximize it somewhere unintended. The desktop's own way of
// toggling maximization (its maximize button) is used, then the window is
// looked at again.
func (r *Runner) restoreIfMaximized(ctx context.Context, res *Resolution, inst *Instance) *Instance {
	if inst == nil {
		return nil
	}
	screen := obsRectSize(r)
	if inst.Rect.Area() < screen.Area()*85/100 {
		return inst
	}
	for _, p := range r.s.Plans("act.maximize", CWindow) {
		if p.Primitive != "act.click" {
			continue
		}
		r.event("reach", CWindow, "", "the window fills the screen: its maximize button is pressed to let it move")
		r.rep = nil
		syn := &Resolution{ConceptID: CWindow, ConceptName: inst.ConceptName, ActionID: "act.maximize", ActionName: "maximize", ActOn: CWindow, Params: map[string]any{}}
		r.plan = p
		r.actAndVerify(ctx, syn, p, inst, 0)
		sleepCtx(ctx, 400*time.Millisecond)
		r.observe(ctx, true)
		if again := r.recognize(ctx, CWindow); again != nil && again.Rect.Area() < screen.Area()*85/100 {
			return again
		}
		return inst
	}
	return inst
}

// resetScreen puts the desktop back in order between rounds of trying:
// menus and dialogs are dismissed (Escape, which every menu and dialog
// honors), and the cursor is moved off what was being tried, so hover
// states do not color the next look.
func (r *Runner) resetScreen(ctx context.Context) {
	// Only what is open is dismissed: Escape on a bare desktop reaches
	// nothing, but it is still a key sent for no reason.
	if !r.onScreen(CMenu) && !r.onScreen("desktop.dialog") && !r.onScreen("desktop.context-menu") {
		screen := obsRectSize(r)
		if r.deps.Actuator != nil {
			_ = r.deps.Actuator.MoveTo(ctx, screen.X1-4, screen.Y1-4)
		}
		return
	}
	for i := 0; i < 2; i++ {
		if ctx.Err() != nil {
			return
		}
		_ = r.deps.Actuator.TapKey(ctx, "esc", nil)
		sleepCtx(ctx, 250*time.Millisecond)
	}
	screen := obsRectSize(r)
	if r.deps.Actuator != nil {
		_ = r.deps.Actuator.MoveTo(ctx, screen.X1-4, screen.Y1-4)
	}
	r.event("explore", "", "", "screen reset: menus dismissed, cursor moved aside")
}

// ensureFocused gives keyboard focus to inst before sending a key or typing,
// unless ConceptMemory already knows this window/rect was just focused.
func (r *Runner) ensureFocused(ctx context.Context, inst *Instance) {
	if inst == nil || r.deps.Actuator == nil || inst.Rect.Empty() {
		return
	}
	// Bare display, desktop, menus, dialogs, or synthetic concept instances
	// don't need a focus click (clicking a menu would dismiss or activate it).
	switch inst.ConceptID {
	case "display", "desktop", CMenu, "desktop.applications-menu", "desktop.context-menu", "desktop.dialog", "de.lock-screen":
		return
	}
	if inst.ID == "concept" || inst.ID == "display" {
		return
	}
	if f, ok := r.s.Memory().GetFact("focused.rect"); ok {
		if prev, ok := f.Value.(Rect); ok && prev.IoU(inst.Rect) >= 0.7 {
			return
		}
	}
	// Click a safe focus point: top-left/third of the window's header (away
	// from right-side close/max/min buttons), or center for small controls.
	fx, fy := inst.Rect.Center()
	if inst.Rect.W() >= 140 && inst.Rect.H() >= 80 {
		fx = inst.Rect.X0 + max(24, inst.Rect.W()/3)
		fy = inst.Rect.Y0 + min(16, max(6, inst.Rect.H()/12))
	}
	if err := r.deps.Actuator.Click(ctx, fx, fy); err == nil {
		r.s.Memory().SetFact("focused.rect", inst.ConceptID, inst.Rect, 0.95, "action", 30*time.Second)
		r.event("act", inst.ConceptID, "focus", fmt.Sprintf("focused %s at (%d,%d)", inst.ConceptName, fx, fy))
		sleepCtx(ctx, 100*time.Millisecond)
	}
}

// desktopPassword is the password of the desktop's account, when it has one
// (DESKTOP_PASSWORD): what a lock screen takes.
func desktopPassword() string { return strings.TrimSpace(os.Getenv("DESKTOP_PASSWORD")) }

// unlockIfLocked gets past a lock screen before anything else is tried.
func (r *Runner) unlockIfLocked(ctx context.Context) {
	if !r.onScreen("de.lock-screen") {
		return
	}
	_ = r.unlockScreen(ctx)
}

// unlockScreen wakes the lock screen, focuses the password input (trying both
// center and lower-center greeter positions), types DESKTOP_PASSWORD if set +
// Enter, and falls back to standard Linux session-unlock commands when needed.
// Returns true only when the lock screen is confirmed gone.
func (r *Runner) unlockScreen(ctx context.Context) bool {
	screen := obsRectSize(r)
	spots := [][2]int{
		{screen.X0 + screen.W()/2, screen.Y0 + screen.H()/2},
		{screen.X0 + screen.W()/2, screen.Y0 + screen.H()*2/3},
	}
	if f := r.s.LatestFrame(); f != nil {
		for _, tf := range f.Evidence("desktop.text-field") {
			spots = append([][2]int{{tf.Rect.X0 + tf.Rect.W()/2, tf.Rect.Y0 + tf.Rect.H()/2}}, spots...)
			break
		}
	}
	for attempt, pt := range spots {
		if ctx.Err() != nil {
			return false
		}
		r.event("explore", "de.lock-screen", "", fmt.Sprintf("unlocking lock screen (attempt %d at %d,%d)", attempt+1, pt[0], pt[1]))
		if r.deps.Actuator != nil {
			_ = r.deps.Actuator.Click(ctx, pt[0], pt[1])
			sleepCtx(ctx, 400*time.Millisecond)
			if pw := desktopPassword(); pw != "" {
				_ = r.deps.Actuator.TypeText(ctx, pw)
			}
			_ = r.deps.Actuator.TapKey(ctx, "enter", nil)
		}
		sleepCtx(ctx, 900*time.Millisecond)
		r.observe(ctx, true)
		if ctx.Err() != nil {
			return false
		}
		if !r.onScreen("de.lock-screen") {
			r.event("met", "de.lock-screen", "", "the lock screen is gone")
			return true
		}
	}
	// Fallback: try standard Linux screen-locker unlock commands (only those installed).
	if r.deps.Actuator != nil {
		unlockCmds := []string{
			"loginctl unlock-sessions",
			"xfce4-screensaver-command -d",
			"xscreensaver-command -deactivate",
			"qdbus6 org.freedesktop.ScreenSaver /ScreenSaver SetActive false",
			"qdbus org.freedesktop.ScreenSaver /ScreenSaver SetActive false",
		}
		for _, cmd := range unlockCmds {
			if ctx.Err() != nil {
				return false
			}
			bin := commandBinary(cmd)
			if bin == "" || !toolAvailable(bin) {
				continue
			}
			_ = r.deps.Actuator.Run(ctx, cmd)
			sleepCtx(ctx, 600*time.Millisecond)
			r.observe(ctx, true)
			if !r.onScreen("de.lock-screen") {
				r.event("met", "de.lock-screen", "", "unlocked via "+bin)
				return true
			}
		}
	}
	return !r.onScreen("de.lock-screen")
}

// meetAlternatives: expectations of one concept in alternative relations (a
// menu below a top panel, above a bottom one) are one expectation with more
// than one possible place — met when any of them is.
func meetAlternatives(exps []*ExpectationState) {
	for _, a := range exps {
		if a.Status != "met" || a.Gone {
			continue
		}
		for _, b := range exps {
			if b != a && b.Status == "waiting" && !b.Gone && b.ConceptID == a.ConceptID {
				b.Status, b.ActualMs, b.Posterior = "met", a.ActualMs, a.Posterior
			}
		}
	}
}

// expectedArea returns the screen area where a concept expected in the given
// spatial relation to a rect is looked for.
func expectedArea(relation string, ref Rect, screen Rect) Rect {
	switch relation {
	case "rel.below":
		return Rect{X0: ref.X0 - 400, Y0: ref.Y1 - 4, X1: ref.X1 + 700, Y1: ref.Y1 + 700}.Clamp(screen.X1, screen.Y1)
	case "rel.above":
		return Rect{X0: ref.X0 - 400, Y0: ref.Y0 - 700, X1: ref.X1 + 700, Y1: ref.Y0 + 4}.Clamp(screen.X1, screen.Y1)
	case "rel.near":
		return ref.Pad(250).Clamp(screen.X1, screen.Y1)
	}
	return Rect{}
}

func obsRectSize(r *Runner) Rect {
	if f := r.s.LatestFrame(); f != nil {
		return Rect{X0: 0, Y0: 0, X1: f.W, Y1: f.H}
	}
	return Rect{X0: 0, Y0: 0, X1: 1920, Y1: 1080}
}

// regionChanged reports whether the pixels of a rect differ from the
// reference frame (a sparse sample).
func regionChanged(obs, ref *Observation, r Rect) bool {
	if obs == nil || ref == nil || ref.W != obs.W || ref.H != obs.H || r.Area() == 0 {
		return false
	}
	r = r.Clamp(obs.W, obs.H)
	px := &Pixels{obs: obs, prober: "verify"}
	test := NewSeqTest(0.05, 0.6, 2.5)
	for i := 0; i < 60 && test.Status() == "continue"; i++ {
		x, y := r.X0+px.RNG().Intn(r.W()), r.Y0+px.RNG().Intn(r.H())
		test.Add(dist(px.At(x, y), ref.Pix[y*obs.W+x]) > 40)
	}
	return test.Status() == "confirmed"
}

// frameChanged reports whether anything notable changed between the frame
// and its reference, from a sparse sample.
func frameChanged(obs *Observation) bool {
	ref := obs.Prev()
	if ref == nil || ref.W != obs.W || ref.H != obs.H {
		return false
	}
	a, b := obs.Sentinel(), ref.Sentinel()
	changed := 0
	for i := range a {
		if dist(a[i], b[i]) > 40 {
			changed++
		}
	}
	return changed >= 6
}

// rectChanged reports whether pixels inside r (e.g. a selected icon, checkbox,
// or focused button) changed relative to the pre-action reference frame.
func rectChanged(obs *Observation, r Rect) bool {
	if obs == nil || r.Empty() {
		return false
	}
	ref := obs.DiffRef
	if ref == nil {
		ref = obs.Prev()
	}
	if ref == nil || ref.W != obs.W || ref.H != obs.H {
		return false
	}
	box := r.Pad(8).Clamp(obs.W, obs.H)
	if box.W() < 4 || box.H() < 4 {
		return false
	}
	const grid = 5
	pxA := &Pixels{obs: obs, prober: "pixel.verify"}
	pxB := &Pixels{obs: ref, prober: "pixel.verify"}
	changed, total := 0, 0
	for gy := 0; gy < grid; gy++ {
		y := box.Y0 + (gy*2+1)*box.H()/(grid*2)
		for gx := 0; gx < grid; gx++ {
			x := box.X0 + (gx*2+1)*box.W()/(grid*2)
			total++
			if dist(pxA.At(x, y), pxB.At(x, y)) > 24 {
				changed++
			}
		}
	}
	return total > 0 && changed*100 >= total*15
}

// interiorReplaced reports whether the bulk (>=60%) of a window's interior
// pixels changed strongly (>40 per channel), indicating a stacked window
// underneath was revealed rather than a minor hover/focus/caret change.
func interiorReplaced(obs, ref *Observation, r Rect) bool {
	if obs == nil || ref == nil || ref.W != obs.W || ref.H != obs.H || r.W() < 40 || r.H() < 40 {
		return false
	}
	insetX, insetY := r.W()/8, max(36, r.H()/8)
	box := Rect{X0: r.X0 + insetX, Y0: r.Y0 + insetY, X1: r.X1 - insetX, Y1: r.Y1 - insetY}.Clamp(obs.W, obs.H)
	if box.W() < 20 || box.H() < 20 {
		return false
	}
	const grid = 6
	pxA := &Pixels{obs: obs, prober: "pixel.verify"}
	pxB := &Pixels{obs: ref, prober: "pixel.verify"}
	changed, total := 0, 0
	for gy := 0; gy < grid; gy++ {
		y := box.Y0 + (gy*2+1)*box.H()/(grid*2)
		for gx := 0; gx < grid; gx++ {
			x := box.X0 + (gx*2+1)*box.W()/(grid*2)
			total++
			if dist(pxA.At(x, y), pxB.At(x, y)) > 40 {
				changed++
			}
		}
	}
	return total > 0 && changed*100 >= total*60
}

// x11WindowCount returns the number of windows reported in obs.Windows JSON,
// or -1 when unavailable.
func x11WindowCount(obs *Observation) int {
	if obs == nil || obs.Windows == "" {
		return -1
	}
	var snap struct {
		Windows []json.RawMessage `json:"windows"`
	}
	if err := json.Unmarshal([]byte(obs.Windows), &snap); err != nil {
		return -1
	}
	return len(snap.Windows)
}

func pendingExpectations(exps []*ExpectationState) []*ExpectationState {
	var out []*ExpectationState
	for _, e := range exps {
		if e.Status == "waiting" {
			out = append(out, e)
		}
	}
	return out
}

func allMet(exps []*ExpectationState) bool {
	for _, e := range exps {
		if e.Status != "met" {
			return false
		}
	}
	return true
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// learn records the outcome of a way: whether this way of reaching the
// goal worked here. Only ways (means edges) and their commands learn —
// recognition is not trained per task.
func (r *Runner) learn(inst *Instance, att Attempt) {
	hit := att.Outcome == "met"
	learned := 0
	// A way learns from whether it worked. A command learns only from its
	// own failure (not installed, exited with an error): when the command
	// ran but the expected result was not confirmed in time, the command is
	// not at fault — the window may have been slow — and it keeps its place.
	if e, ok := r.s.graph.EdgeByID(r.plan.EdgeID); ok && (e.Relation == RelMeans || e.Relation == RelDoneBy) {
		r.s.Learn(e, "", hit)
		learned++
	}
	if cmd, _ := r.plan.Params["cmd"].(string); cmd != "" {
		cmdHit := hit
		if !hit && att.Outcome != "error" {
			cmdHit = true
		}
		for _, cid := range append([]string{r.ep.Target.ActOn}, r.s.graph.Lineage(r.ep.Target.ActOn)...) {
			for _, e := range r.s.graph.Out(cid, RelDoneBy) {
				if e.MetaString("cmd") == cmd {
					r.s.Learn(e, "", cmdHit)
					learned++
				}
			}
		}
	}
	for _, item := range inst.Chain {
		for _, ev := range item.Evidence {
			r.s.RecordOutcome(ev.ProberID, ev.ConceptID, hit)
		}
	}
	r.event("learn", inst.ConceptID, "", fmt.Sprintf("outcome %s → %d way(s) %s", att.Outcome, learned, map[bool]string{true: "reinforced", false: "weakened"}[hit]))
}

// ---- reporting helpers ------------------------------------------------------

func (r *Runner) setPhase(phase string) {
	r.ep.Phase = phase
	r.ep.UpdatedAt = time.Now()
}

func (r *Runner) subtask(id int, desc string, active bool, action map[string]interface{}) {
	if r.deps.Reporter == nil {
		return
	}
	var actions []map[string]interface{}
	if action != nil {
		actions = append(actions, action)
	}
	r.deps.Reporter.UpdateSubtask(r.deps.TaskID, id, desc, active, actions)
}

func (r *Runner) reportAction(subtaskID int, action map[string]interface{}) {
	if r.deps.Reporter != nil {
		r.deps.Reporter.UpdateAction(r.deps.TaskID, subtaskID, 0, action)
	}
}

func (r *Runner) event(typ, concept, prober, note string, nums ...int64) {
	r.seq++
	ev := TimelineEvent{Seq: r.seq, At: time.Now(), OffsetMs: time.Since(r.ep.StartedAt).Milliseconds(), Type: typ, Concept: concept, Prober: prober, Note: note}
	if len(nums) >= 2 {
		ev.ExpectMinMs, ev.ExpectMaxMs = nums[0], nums[1]
	}
	if len(nums) >= 3 {
		ev.ActualMs = nums[2]
	}
	r.ep.Timeline = append(r.ep.Timeline, ev)
	if len(r.ep.Timeline) > 200 {
		r.ep.Timeline = r.ep.Timeline[len(r.ep.Timeline)-200:]
	}
	r.ep.UpdatedAt = time.Now()
}

// emit publishes a snapshot (rate limited unless forced).
func (r *Runner) emit(force bool) {
	if r.deps.Emit == nil {
		return
	}
	if !force && time.Since(r.lastEmit) < 120*time.Millisecond {
		return
	}
	r.lastEmit = time.Now()
	r.deps.Emit(r.s.Snapshot(r.ep))
}

// lastProbeCount returns the pixels probed to confirm the last expectation.
func (r *Runner) lastProbeCount() int {
	if f := r.s.LatestFrame(); f != nil {
		return f.PixelsProbed()
	}
	return 0
}

func (r *Runner) expectedName() string {
	if len(r.ep.Expectations) > 0 {
		return r.ep.Expectations[0].ConceptName
	}
	return "the expected outcome"
}

func (r *Runner) actualDur() string {
	for _, e := range r.ep.Expectations {
		if e.Status == "met" {
			return fmt.Sprintf("%dms", e.ActualMs)
		}
	}
	return "a moment"
}

func (r *Runner) finish(status, msg string) error {
	r.setPhase(PhaseDone)
	r.ep.Outcome = status
	r.ep.Summary = msg
	r.event(status, "", "", msg)
	detail, _ := json.Marshal(r.ep)
	// Everything the engine saw, thought and did during this task is kept
	// as one file, so the whole execution can be replayed and studied later.
	r.s.WriteTaskLog(r.ep, detail)
	r.s.SelfHeal()
	r.s.AppendEpisode(EpisodeRecord{ID: r.ep.ID, TaskID: r.ep.TaskID, Target: conceptOr(r.ep.Target), Action: actionOr(r.ep.Target), Status: status,
		Attempts: len(r.ep.Attempts), StartedAt: r.ep.StartedAt, EndedAt: time.Now(), Duration: time.Since(r.ep.StartedAt), Detail: detail})
	r.emit(true)
	if r.deps.Reporter != nil {
		r.deps.Reporter.UpdateTaskStatus(r.deps.TaskID, status, msg)
	}
	return nil
}

func conceptOr(res *Resolution) string {
	if res != nil {
		return res.ConceptID
	}
	return ""
}

func actionOr(res *Resolution) string {
	if res != nil {
		return res.ActionID
	}
	return ""
}

func (r *Runner) fail(ctx context.Context, msg string) error {
	if ctx.Err() != nil {
		return r.cancel(ctx)
	}
	return r.finish(executionengine.StatusBroken, msg)
}

func (r *Runner) cancel(ctx context.Context) error {
	return r.finish(executionengine.StatusCanceled, "Task canceled")
}

func infoOf(obs *Observation) *FrameInfo {
	i := obs.Info()
	return &i
}

// AppendEpisode records a finished episode and keeps it for the UI.
func (s *Space) AppendEpisode(ep EpisodeRecord) {
	s.mu.Lock()
	s.episodes = append([]EpisodeRecord{ep}, s.episodes...)
	if len(s.episodes) > 50 {
		s.episodes = s.episodes[:50]
	}
	s.mu.Unlock()
	if s.store != nil {
		if err := s.store.AppendEpisode(ep); err != nil {
			log.Printf("[concept-space] append episode: %v", err)
		}
	}
}

// SetCurrentEpisode makes an episode the live one shown by the UI.
func (s *Space) SetCurrentEpisode(ep *Episode) {
	s.mu.Lock()
	s.current = ep
	s.mu.Unlock()
}

// CurrentEpisode returns the live episode (nil when idle).
func (s *Space) CurrentEpisode() *Episode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// RecentEpisodes returns the most recent episode records.
func (s *Space) RecentEpisodes(limit int) []EpisodeRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]EpisodeRecord(nil), s.episodes...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Snapshot builds the live UI state around an episode.
func (s *Space) Snapshot(ep *Episode) *Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap := &Snapshot{Engine: EngineInfo{Name: EngineName, FullName: EngineFullName, Version: EngineVersion}, Env: s.env, Phase: PhaseIdle, UpdatedAt: time.Now(),
		Concepts: s.graph.ConceptCount(), Edges: len(s.graph.Edges()), Probers: []ProberView{}, Beliefs: []BeliefView{}, Memory: s.memory.Snapshot()}
	snap.Thresholds.Identify = s.config.IdentifyThreshold
	snap.Thresholds.Hard = s.config.HardThreshold
	if ep == nil {
		ep = s.current
	}
	if ep != nil {
		snap.Phase = ep.Phase
		snap.Task = ep
		snap.Frame = ep.Frame
		snap.OnScreen = ep.OnScreen
		if snap.Frame == nil && len(s.frames) > 0 {
			f := s.frames[len(s.frames)-1].Info()
			snap.Frame = &f
		}
	}
	for _, p := range s.registry.List() {
		v := ProberView{ID: p.ID(), Kind: p.Kind(), Description: p.Desc(), Concepts: s.graph.ProberConcepts(p.ID())}
		for _, cid := range v.Concepts {
			if sc := s.runtime[scoreKey(p.ID(), cid, "runtime")]; sc != nil {
				v.Runs += sc.Runs
				v.Hits += sc.Samples
				if sc.TP > 0 || sc.FP > 0 {
					v.Runtime = scoreView(sc)
				}
			}
			if sc, ok := s.scores[scoreKey(p.ID(), cid, "benchmark")]; ok {
				v.Benchmark = scoreView(&sc)
			}
		}
		for _, run := range s.runsFor(p.ID()) {
			v.Runs++
			if run.Hits > 0 {
				v.Hits++
			}
		}
		snap.Probers = append(snap.Probers, v)
	}
	for key, l := range s.learned {
		if l.Count() == 0 {
			continue
		}
		e, ok := s.graph.EdgeByID(edgeKeyOf(key))
		if !ok {
			continue
		}
		snap.Beliefs = append(snap.Beliefs, BeliefView{Kind: "edge", Key: key, From: e.From, To: e.To, Relation: e.Relation, P: round(s.edgeProb(e), 3), PBase: e.P, Successes: l.Successes, Failures: l.Failures})
	}
	for key, v := range s.envStats {
		if strings.HasPrefix(key, "edge:") {
			if e, ok := s.graph.EdgeByID(strings.TrimPrefix(key, "edge:")); ok {
				snap.Beliefs = append(snap.Beliefs, BeliefView{Kind: "stat", Key: key, From: e.From, To: e.To, Relation: e.Relation, P: round(v, 3), PBase: e.P})
			}
			continue
		}
		if !strings.HasPrefix(key, "fpr:") && !strings.HasPrefix(key, "prior:") {
			snap.Beliefs = append(snap.Beliefs, BeliefView{Kind: "stat", Key: key, P: round(v, 3)})
		}
	}
	sort.SliceStable(snap.Beliefs, func(i, j int) bool {
		return math.Abs(snap.Beliefs[i].P-snap.Beliefs[i].PBase) > math.Abs(snap.Beliefs[j].P-snap.Beliefs[j].PBase)
	})
	for _, list := range s.prototypes {
		snap.Prototypes += len(list)
	}
	snap.Foci = []Focus{}
	if sent := s.sentinel; sent != nil {
		if latest := sent.Latest(); latest != nil {
			cp := *latest
			snap.Entropy = &cp
		}
		snap.Foci = sent.Foci()
	}
	return snap
}

// runsFor returns the prober runs of the current frames.
func (s *Space) runsFor(proberID string) []ProberRun {
	var out []ProberRun
	for _, f := range s.frames {
		for _, run := range f.Runs() {
			if run.ProberID == proberID {
				out = append(out, run)
			}
		}
	}
	return out
}

func edgeKeyOf(learnedKey string) string {
	if i := strings.Index(learnedKey, "@"); i >= 0 {
		return learnedKey[:i]
	}
	return learnedKey
}

// EdgeView is an edge with its effective probability and learned counts.
type EdgeView struct {
	*Edge
	PEffective float64 `json:"pEffective"`
	Successes  float64 `json:"successes"`
	Failures   float64 `json:"failures"`
}

// ConceptDetail is the full state of one concept for the UI.
type ConceptDetail struct {
	Concept      *Concept    `json:"concept"`
	Out          []*EdgeView `json:"out"`
	In           []*EdgeView `json:"in"`
	Requirements []*EdgeView `json:"requirements"`
	Anchors      []string    `json:"anchors"`
	Instances    []*Instance `json:"instances"`
	Salient      bool        `json:"salient"`
}

func (s *Space) edgeView(e *Edge) *EdgeView {
	v := &EdgeView{Edge: e, PEffective: round(s.edgeProb(e), 3)}
	if l, ok := s.learned[e.ID]; ok {
		v.Successes, v.Failures = l.Successes, l.Failures
	}
	return v
}

// AllView is the whole concept space as the catalogue the Execution engines
// view lists: every concept and every relation, with all their metainfo.
// DurationMs is how long a concept typically takes to appear or disappear
// (the most specific "duration" edge on it or on its kind), in milliseconds.
func (s *Space) DurationMs(conceptID string) (int64, int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, cid := range append([]string{conceptID}, s.graph.Ancestors(conceptID)...) {
		for _, e := range s.graph.Out(cid, RelDuration) {
			if mx := e.MetaFloat("maxMs"); mx > 0 {
				return int64(e.MetaFloat("minMs")), int64(mx), true
			}
		}
	}
	return 0, 0, false
}

func (s *Space) AllView() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	concepts := make([]map[string]interface{}, 0, s.graph.ConceptCount())
	for _, c := range s.graph.Concepts() {
		concepts = append(concepts, map[string]interface{}{
			"id": c.ID, "name": c.Name, "description": c.Description, "kind": c.Kind, "aliases": c.Aliases,
			"probers": c.Probers, "prior": round(c.Prior, 3), "falsePositive": round(c.FalsePositive, 3), "assumed": round(c.Assumed, 3),
			"salient": c.Salient, "taskable": c.Taskable, "passive": c.Passive, "hidden": c.Hidden, "attributes": c.Attributes,
			"p": round(s.edgeProbPrior(c.Prior), 3),
		})
	}
	edges := make([]map[string]interface{}, 0, len(s.graph.Edges()))
	for _, e := range s.graph.Edges() {
		edges = append(edges, map[string]interface{}{
			"id": e.ID, "from": e.From, "to": e.To, "relation": e.Relation, "p": round(s.edgeProb(e), 3), "pPrior": round(e.P, 3),
			"optional": e.Optional, "meta": e.Meta,
		})
	}
	return map[string]interface{}{"concepts": concepts, "edges": edges}
}

func (s *Space) edgeProbPrior(p float64) float64 { return p }

// GraphView returns the neighborhood of a concept (default: the target of the
// current episode, else the applications button).
func (s *Space) GraphView(conceptID string, depth int) map[string]interface{} {
	if conceptID == "" {
		if ep := s.CurrentEpisode(); ep != nil && ep.Target != nil {
			conceptID = ep.Target.ConceptID
		} else {
			conceptID = CApplicationsButton
		}
	}
	if depth <= 0 || depth > 4 {
		depth = 2
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.graph.Get(conceptID); !ok {
		conceptID = CApplicationsButton
	}
	nodes, edges := s.graph.Neighborhood(conceptID, depth)
	views := make([]*EdgeView, 0, len(edges))
	for _, e := range edges {
		views = append(views, s.edgeView(e))
	}
	return map[string]interface{}{"root": conceptID, "nodes": nodes, "edges": views}
}

// ConceptDetail returns the full state of a concept.
func (s *Space) ConceptDetail(conceptID string) *ConceptDetail {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.graph.Get(conceptID)
	if !ok {
		return nil
	}
	d := &ConceptDetail{Concept: c, Anchors: s.graph.AnchorConcepts(conceptID), Salient: c.Salient, Instances: []*Instance{}}
	for _, e := range s.graph.Out(conceptID, "") {
		d.Out = append(d.Out, s.edgeView(e))
	}
	for _, e := range s.graph.In(conceptID, "") {
		d.In = append(d.In, s.edgeView(e))
	}
	for _, e := range s.graph.Requirements(conceptID) {
		d.Requirements = append(d.Requirements, s.edgeView(e))
	}
	seen := map[string]bool{}
	if s.current != nil {
		for _, list := range [][]*Instance{s.current.OnScreen, s.current.Instances} {
			for _, inst := range list {
				if inst.ConceptID == conceptID && !seen[inst.ID] {
					seen[inst.ID] = true
					d.Instances = append(d.Instances, inst)
				}
			}
		}
	}
	return d
}

// fmtRect is the compact text form of a rect.
func fmtRect(r Rect) string { return fmt.Sprintf("(%d,%d) %dx%d", r.X0, r.Y0, r.W(), r.H()) }

// capKind keeps at most n instances of a concept in an on-screen summary.
func capKind(list []*Instance, conceptID string, n int) []*Instance {
	out := make([]*Instance, 0, len(list))
	count := 0
	for _, inst := range list {
		if inst.ConceptID == conceptID {
			count++
			if count > n {
				continue
			}
		}
		out = append(out, inst)
	}
	return out
}
