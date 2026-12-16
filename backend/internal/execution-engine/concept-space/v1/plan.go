package conceptspace

import (
	"context"
	"sort"
)

// primitives are the actions the engine can perform directly; every other
// action is a goal reached through `means` edges of the concept graph.
var primitives = map[string]bool{
	"act.click": true, "act.double-click": true, "act.right-click": true, "act.key": true,
	"act.type": true, "act.move": true, "act.scroll": true, "act.drag": true, "act.wait": true,
}

// IsPrimitive reports whether an action can be performed directly.
func IsPrimitive(actionID string) bool { return primitives[actionID] }

// Plan is one way of pursuing a goal on a concept: which primitive action
// performs it, with which parameters, and how probable that way is.
type Plan struct {
	Goal      string         `json:"goal"`
	Primitive string         `json:"primitive"`
	Params    map[string]any `json:"params,omitempty"`
	P         float64        `json:"p"`
	Note      string         `json:"note,omitempty"`
	Requires  string         `json:"requires,omitempty"` // concept that must exist on screen for this way
	Scope     string         `json:"scope,omitempty"`    // kind of target this way is for ("" = any)
}

// Plans lists the ways of reaching a goal on a target, most promising first:
// methods written for the target's kind come before generic ones, then by
// probability. A primitive goal is its own single plan. Nothing here is
// specific to a concept: it all comes from `means` edges of the graph.
func (s *Space) Plans(goal, target string) []Plan {
	if primitives[goal] {
		return []Plan{{Goal: goal, Primitive: goal, P: 1}}
	}
	var plans []Plan
	for _, e := range s.graph.Out(goal, RelMeans) {
		if !primitives[e.To] {
			continue
		}
		scope := e.MetaString("scope")
		if scope != "" && !s.graph.IsA(target, scope) {
			continue
		}
		params := map[string]any{}
		for k, v := range e.Meta {
			if k != "scope" && k != "requires" && k != "note" {
				params[k] = v
			}
		}
		plans = append(plans, Plan{Goal: goal, Primitive: e.To, Params: params, P: round(s.EdgeProb(e), 3),
			Note: e.MetaString("note"), Requires: e.MetaString("requires"), Scope: scope})
	}
	sort.SliceStable(plans, func(i, j int) bool {
		if (plans[i].Scope != "") != (plans[j].Scope != "") {
			return plans[i].Scope != ""
		}
		return plans[i].P > plans[j].P
	})
	return plans
}

// ExtentWithParts returns the rect an instance acts on: its own rect grown
// by the parts confirmed on it that touch it (a window's header above its
// body, found by the regions prober as a separate area).
func ExtentWithParts(inst *Instance) Rect {
	r := inst.Rect
	for _, item := range inst.Chain {
		if item.Status != StatusSatisfied || (item.Relation != RelHasPart && item.Relation != RelLocated) {
			continue
		}
		for _, ev := range item.Evidence {
			e := ev.Rect
			touching := abs64(e.Y1-r.Y0) <= 4 || abs64(r.Y1-e.Y0) <= 4 || abs64(e.X1-r.X0) <= 4 || abs64(r.X1-e.X0) <= 4 || r.Overlaps(e)
			if !touching {
				continue
			}
			// Only parts of comparable width/height are merged (not a whole
			// panel behind a small button).
			if e.W() >= r.W()*50/100 && e.H() <= r.H()+80 || e.H() >= r.H()*50/100 && e.W() <= r.W()+80 {
				r = Rect{X0: min(r.X0, e.X0), Y0: min(r.Y0, e.Y0), X1: max(r.X1, e.X1), Y1: max(r.Y1, e.Y1)}
			}
		}
	}
	return r
}

// findInside returns the identified instance of a concept that lies inside a
// region on an observation (e.g. the close button inside a window).
func (s *Space) findInside(ctx context.Context, obs *Observation, conceptID string, within Rect) *Instance {
	if obs == nil {
		return nil
	}
	for _, inst := range s.NewEvaluator(obs).Evaluate(ctx, conceptID, 8) {
		if inst.Identified && within.Pad(3).ContainsRect(inst.Rect) {
			return inst
		}
	}
	return nil
}

// outsidePoint returns a screen point next to a rectangle (to click outside it).
func outsidePoint(r Rect, screen Rect) (int, int) {
	x, y := r.X1+80, r.Y0+r.H()/3
	if x >= screen.X1 {
		x = r.X0 - 80
	}
	if x < 0 {
		x, _ = r.Center()
		y = r.Y1 + 60
		if y >= screen.Y1 {
			y = r.Y0 - 60
		}
	}
	if y < 0 {
		y = 0
	}
	return x, y
}

// onScreen reports whether any identified instance of a concept is currently
// known (from the last full observation).
func (r *Runner) onScreen(conceptID string) bool {
	for _, inst := range r.ep.OnScreen {
		if inst.Identified && (inst.ConceptID == conceptID || r.s.graph.IsA(inst.ConceptID, conceptID)) {
			return true
		}
	}
	return false
}
