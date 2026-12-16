package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"log"
	"math"
	"sort"
	"strings"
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
	if deps == nil || deps.Reporter == nil {
		return fmt.Errorf("execution engine dependencies are incomplete: Reporter is required")
	}
	if task == nil {
		return fmt.Errorf("execution engine task is nil")
	}
	s, err := Default()
	if err != nil {
		return fmt.Errorf("open concept space: %w", err)
	}
	r := NewRunner(RunnerDeps{
		Space:    s,
		TaskID:   task.ID,
		Request:  task.Message,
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
	return r.Run(ctx)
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
}

// HostActuator performs primitive actions through robotgo.
type HostActuator struct{}

func mouseTo(x, y int) { robotgo.MoveSmooth(x, y) }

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

// DragTo presses at (x,y), moves and releases at (toX,toY).
func (HostActuator) DragTo(ctx context.Context, x, y, toX, toY int) error {
	mouseTo(x, y)
	return robotgo.DragSmooth(toX, toY)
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
	NoSentinel bool // do not start background entropy probing (tests)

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
	deps       RunnerDeps
	s          *Space
	ep         *Episode
	seq        int
	lastEmit   time.Time
	failed     []Rect       // instances that already failed (skipped by later attempts)
	recogRef   *Observation // frame the recognition of the current attempt used
	bestChain  []*ChainItem
	bestPost   float64
	bestReason string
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
		deps.MaxAttempts = 3
	}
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
	r := &Runner{deps: deps, s: s, ep: ep}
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

	plans := r.s.Plans(res.ActionID, res.ConceptID)
	ep.Plans = plans
	if len(plans) == 0 {
		return r.fail(ctx, fmt.Sprintf("the concept space knows no way to %s", goal))
	}
	for i, p := range plans {
		note := fmt.Sprintf("%s → %s (p=%.2f)", p.Goal, p.Primitive, p.P)
		if p.Scope != "" {
			note += " for " + p.Scope
		}
		if p.Note != "" {
			note += ": " + p.Note
		}
		r.event("plan", res.ConceptID, "", fmt.Sprintf("way %d/%d: %s", i+1, len(plans), note))
	}

	r.setPhase(PhaseObserve)
	attempt := 0
	var notes []string
	for pi, plan := range r.usablePlans(plans, res) {
		if ctx.Err() != nil {
			return r.cancel(ctx)
		}
		for n := 0; n < 2; n++ { // up to two instances per way
			if attempt >= r.deps.MaxAttempts {
				break
			}
			attempt++
			r.subtask(2, fmt.Sprintf("Observe screen and recognize %s (way %d/%d, try %d)", res.ConceptName, pi+1, len(plans), attempt), true, nil)
			inst := r.recognize(ctx, res.ConceptID)
			if inst == nil {
				r.subtask(2, fmt.Sprintf("No instance of %s identified", res.ConceptName), false, nil)
				notes = append(notes, fmt.Sprintf("no instance of %q on screen (%s)", res.ConceptName, r.bestReason))
				break
			}
			ok, att := r.actAndVerify(ctx, res, plan, inst, attempt)
			ep.Attempts = append(ep.Attempts, att)

			r.setPhase(PhaseLearn)
			r.subtask(5, "Learn from the outcome", true, nil)
			r.learn(inst, att)
			if r.recogRef != nil {
				r.s.ObserveEnv(r.recogRef)
			}
			if err := r.s.Flush(); err != nil {
				logf("flush failed: %v", err)
			}
			r.subtask(5, fmt.Sprintf("Learned from %s outcome", att.Outcome), false, nil)
			if ok {
				if f := r.s.LatestFrame(); f != nil && r.recogRef != nil {
					px := &Pixels{obs: r.recogRef, prober: "pixel.prototype"}
					if cr, ok := rectFromDetails(inst.Anchor.Details); ok {
						if err := r.s.CapturePrototype(res.ConceptID, px, cr); err != nil {
							logf("prototype capture: %v", err)
						} else {
							r.event("learn", res.ConceptID, "pixel.prototype", "pixel pattern captured as a prototype")
						}
					}
				}
				how := plan.Primitive
				if plan.Note != "" {
					how += " (" + plan.Note + ")"
				}
				return r.finish(executionengine.StatusCompleted, fmt.Sprintf("%s: %s by %s, %s confirmed after %s", ep.Request, goal, how, r.expectedName(), r.actualDur()))
			}
			if ctx.Err() != nil {
				return r.cancel(ctx)
			}
			r.failed = append(r.failed, inst.Rect)
			if att.Note != "" {
				notes = append(notes, att.Note)
			}
			logf("way %d attempt %d on %s failed: %s", pi+1, attempt, res.ConceptName, att.Note)
		}
	}
	return r.fail(ctx, fmt.Sprintf("%s did not succeed: %s", goal, strings.Join(notes, "; ")))
}

// usablePlans filters the ways that can be tried now: a way that needs a
// concept on screen is dropped (with an event) while that concept is absent.
func (r *Runner) usablePlans(all []Plan, res *Resolution) []Plan {
	var out []Plan
	for _, p := range all {
		if p.Requires != "" && !r.onScreen(p.Requires) && p.Requires != res.ConceptID {
			r.event("plan", res.ConceptID, "", fmt.Sprintf("way %s → %s skipped: needs %s on screen", p.Goal, p.Primitive, p.Requires))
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
	if r.deps.LLM == nil {
		return nil
	}
	r.ep.LLMRequests++
	if r.deps.LLMRequests != nil {
		r.deps.LLMRequests(1)
	}
	res = ResolveWithLLM(ctx, r.deps.LLM, r.deps.Provider, r.deps.Model, r.deps.Thinking, r.s.graph, r.deps.Request)
	if res != nil {
		res.By = "llm"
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
		if f := r.s.SentinelFrame(); f != nil && (len(notBefore) == 0 || f.At.After(notBefore[0])) && time.Since(f.At) < 2*time.Second {
			img = f.Img // the sentinel already captured the screen moments ago
		}
	}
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
		if w, err := r.deps.Windows(ctx); err == nil {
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
	spike := entropy >= r.s.config.EntropySpike
	if !spike && len(r.ep.OnScreen) > 0 {
		for _, inst := range append(append([]*Instance{}, r.ep.OnScreen...), r.ep.Instances...) {
			inst.LastSeen = obs.At
			inst.Confirmations++
			inst.Posterior = round(inst.Posterior*math.Pow(0.995, float64(obs.At.Sub(inst.FirstSeen))/float64(time.Second)), 3)
		}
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
	if len(onScreen) > 16 {
		onScreen = onScreen[:16]
	}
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
	if spike {
		r.event("spike", "", "", fmt.Sprintf("entropy %.3f ≥ %.3f: concepts revalidated", entropy, r.s.config.EntropySpike))
	}
	if r.ep.Target != nil {
		r.evaluateTarget(obs, r.ep.Target.ConceptID)
	}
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

// recognize observes until an instance of the concept is identified.
func (r *Runner) recognize(ctx context.Context, conceptID string) *Instance {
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
		for _, inst := range r.ep.Instances {
			if inst.Identified && !r.wasFailed(inst.Rect) {
				r.recogRef = obs
				return inst
			}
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
	if tgt, _ := plan.Params["target"].(string); tgt != "" && tgt != res.ConceptID {
		// The way acts on a part of the target (e.g. the close button of a window).
		sub = r.s.findInside(ctx, r.recogRef, tgt, ExtentWithParts(inst))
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
		actErr = r.deps.Actuator.Scroll(ctx, cx, cy, -3)
		payload = map[string]interface{}{"action": "scrollSmooth", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}, "duration": -3}
	case "act.drag":
		if tx, ty, ok := intParam(params, "toX"), intParam(params, "toY"), true; ok && tx != 0 && ty != 0 {
			actErr = r.deps.Actuator.DragTo(ctx, cx, cy, tx, ty)
		} else {
			actErr = fmt.Errorf("dragging needs a destination")
		}
		payload = map[string]interface{}{"action": "dragSmooth", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	case "act.type":
		text, _ := res.Params["text"].(string)
		if t, _ := params["text"].(string); t != "" {
			text = t
		}
		if text == "" {
			actErr = fmt.Errorf("nothing to type was said")
		} else if err := r.deps.Actuator.Click(ctx, cx, cy); err == nil {
			actErr = r.deps.Actuator.TypeText(ctx, text)
		} else {
			actErr = err
		}
		payload = map[string]interface{}{"action": "printString", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}, "inputString": text}
	case "act.key":
		key, _ := params["key"].(string)
		if key == "" {
			key, _ = res.Params["key"].(string)
		}
		mods, _ := params["mods"].([]string)
		if m, ok := res.Params["mods"].([]string); ok && len(mods) == 0 {
			mods = m
		}
		if key == "" {
			actErr = fmt.Errorf("no key was named")
		} else {
			actErr = r.deps.Actuator.TapKey(ctx, key, mods)
		}
		payload = map[string]interface{}{"action": "keyTap", "actionSequenceId": 3, "keyTapString": strings.Join(append(mods, key), "+")}
	case "act.wait":
		payload = map[string]interface{}{"action": "wait", "actionSequenceId": 3, "duration": 0.3}
		sleepCtx(ctx, 300*time.Millisecond)
	default:
		actErr = r.deps.Actuator.Click(ctx, cx, cy)
		payload = map[string]interface{}{"action": "mouseClickLeft", "actionSequenceId": 3, "coordinates": map[string]int{"x": cx, "y": cy}}
	}
	r.reportAction(3, payload)
	if payload["keyTapString"] != nil {
		r.event("act", inst.ConceptID, "", fmt.Sprintf("%s: %s", plan.Goal, payload["keyTapString"]))
	} else {
		r.event("act", inst.ConceptID, "", fmt.Sprintf("%s: %s at (%d,%d)", plan.Goal, plan.Primitive, cx, cy))
	}
	if actErr != nil {
		att.Outcome = "error"
		att.Note = actErr.Error()
		r.subtask(3, fmt.Sprintf("%s failed: %v", plan.Goal, actErr), false, nil)
		return false, att
	}
	actDur := time.Since(actStart)
	r.subtask(3, fmt.Sprintf("%s done in %s", plan.Primitive, actDur.Round(time.Millisecond)), false, nil)

	exps := r.expectations(res, plan, inst)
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
	met := r.verify(ctx, exps, inst, actStart)
	if met {
		att.Outcome = "met"
		for _, e := range exps {
			if e.Status == "met" {
				att.LatencyMs = e.ActualMs
				break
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
	for _, cid := range r.s.graph.Lineage(res.ConceptID) {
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
			out = append(out, state)
		}
	}
	if plan.Primitive == "act.move" && len(out) == 0 {
		if c, ok := r.s.graph.Get("desktop.cursor"); ok {
			out = append(out, &ExpectationState{ConceptID: "desktop.cursor", ConceptName: c.Name + " at " + res.ConceptName, Relation: "cursor-on-acted", MinMs: 0, MaxMs: 1000})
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
func (r *Runner) verify(ctx context.Context, exps []*ExpectationState, inst *Instance, actStart time.Time) bool {
	poll := r.deps.PollBase
	for {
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
		var hint Rect
		for _, e := range pending {
			if h := expectedArea(e.Relation, inst.Rect, obsRectSize(r)); !h.Empty() {
				hint = h
				break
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
		for _, e := range pending {
			if e.ConceptID == "change" {
				if frameChanged(obs) {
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
				if !still && regionChanged(obs, r.recogRef, inst.Rect) && elapsed >= time.Duration(e.MinMs)*time.Millisecond {
					e.Status = "met"
					e.ActualMs = elapsed.Milliseconds()
					e.Rect = inst.Rect
					r.event("met", e.ConceptID, "", e.ConceptName+" gone", e.MinMs, e.MaxMs, e.ActualMs)
				}
				continue
			}
			for _, cand := range ev.Evaluate(ctx, e.ConceptID, r.s.config.MaxAnchors) {
				if !cand.Identified {
					continue
				}
				if e.Relation != "" && spatialConf(e.Relation, cand.Rect, inst.Rect) < 0.5 {
					continue
				}
				e.Status = "met"
				e.ActualMs = time.Since(actStart).Milliseconds()
				e.Posterior = round(cand.Posterior, 3)
				e.Rect = cand.Rect
				for _, item := range cand.Chain {
					for _, evd := range item.Evidence {
						if tv, ok := evd.Details["test"].(TestView); ok {
							tvCopy := tv
							e.Test = &tvCopy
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

// learn reinforces or weakens the evidence that supported the instance,
// depending on whether the expected outcome followed. Only desktop-specific
// links learn from outcomes: generic structure (a button is a rectangle, the
// desktop environment exists) says nothing about why an attempt failed.
func (r *Runner) learn(inst *Instance, att Attempt) {
	hit := att.Outcome == "met"
	learned := 0
	for _, item := range inst.Chain {
		for _, ev := range item.Evidence {
			r.s.RecordOutcome(ev.ProberID, ev.ConceptID, hit)
			if item.Status != StatusSatisfied || strings.HasPrefix(item.EdgeID, "anchor:") {
				continue
			}
			e, ok := r.s.graph.EdgeByID(item.EdgeID)
			if !ok {
				continue
			}
			if to, ok := r.s.graph.Get(e.To); !ok || to.Assumed > 0 || to.Kind != KindDesktop {
				continue
			}
			r.s.Learn(e, ev.ProberID, hit)
			learned++
		}
	}
	r.event("learn", inst.ConceptID, "", fmt.Sprintf("outcome %s → %d evidence links %s", att.Outcome, learned, map[bool]string{true: "reinforced", false: "weakened"}[hit]))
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
		Concepts: s.graph.ConceptCount(), Edges: len(s.graph.Edges()), Probers: []ProberView{}, Beliefs: []BeliefView{}}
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
