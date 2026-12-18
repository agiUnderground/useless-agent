package conceptspace

import (
	"context"
	"sort"
	"strings"
)

// primitives are the actions the engine can perform directly; every other
// action is a goal reached through `means` edges of the concept graph.
var primitives = map[string]bool{
	"act.click": true, "act.double-click": true, "act.right-click": true, "act.key": true,
	"act.type": true, "act.move": true, "act.scroll": true, "act.drag": true, "act.wait": true, "act.run": true,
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
	Target    string         `json:"target,omitempty"`   // the way acts on an instance of this concept that represents the target
	Command   bool           `json:"command,omitempty"`  // the way needs a command text (knowledge about the environment)
	Part      bool           `json:"part,omitempty"`     // the target of the way is a part of the thing acted on (its close button)
	EdgeID    string         `json:"edgeId,omitempty"`   // the graph edge this way comes from (what outcomes teach)
}

// scopeMatches reports whether a way written for a scope applies to a
// target: the target is that kind, or it has it as a part (a program has a
// window, so what can be done to a window can be done to the program).
func (s *Space) scopeMatches(target, scope string) bool {
	return scope == "" || s.graph.IsA(target, scope) || s.graph.HasPartTo(target, scope)
}

// partOf reports whether a concept is a part (directly, or through the
// parts of its parts: a window's header's close button) of a target, or a
// kind of it.
func (s *Space) partOf(whole, part string) bool {
	if s.graph.IsA(whole, part) {
		return true
	}
	// A subkind named under its kind (the close button under the window
	// button) is the part; a menu entry is a label, but not thereby a part
	// of every window that has a label.
	isKind := func(id string) bool { return id == part || strings.HasPrefix(part, id+".") }
	frontier := []string{whole}
	seen := map[string]bool{whole: true}
	for depth := 0; depth < 4 && len(frontier) > 0; depth++ {
		var next []string
		for _, id := range frontier {
			for _, cid := range s.graph.Lineage(id) {
				for _, e := range s.graph.Out(cid, RelHasPart) {
					if isKind(e.To) {
						return true
					}
					if !seen[e.To] {
						seen[e.To] = true
						next = append(next, e.To)
					}
				}
			}
		}
		frontier = next
	}
	return false
}

// Representatives returns the identified instances of the target concept
// that lie on an instance of the representative concept: the icons or
// launchers known (by learned or taught pixel patterns) to be the target.
func (s *Space) Representatives(ctx context.Context, obs *Observation, target, representative string) []struct {
	Target         *Instance
	Representative *Instance
} {
	var out []struct {
		Target         *Instance
		Representative *Instance
	}
	if obs == nil {
		return out
	}
	ev := s.NewEvaluator(obs)
	reps := ev.Evaluate(ctx, representative, 12)
	for _, t := range ev.Evaluate(ctx, target, 12) {
		if !t.Identified {
			continue
		}
		for _, rp := range reps {
			if !rp.Identified {
				continue
			}
			if t.Rect.IoU(rp.Rect) >= 0.3 || t.Rect.ContainmentOf(rp.Rect) >= 0.5 || rp.Rect.ContainmentOf(t.Rect) >= 0.5 {
				out = append(out, struct {
					Target         *Instance
					Representative *Instance
				}{t, rp})
				break
			}
		}
	}
	return out
}

// Plans lists the ways of reaching a goal on a target, most promising first:
// methods written for the target's kind come before generic ones, then by
// probability. A primitive goal is its own single plan. Nothing here is
// specific to a concept: it all comes from `means` edges of the graph.
func (s *Space) Plans(goal, target string) []Plan {
	var plans []Plan
	for _, e := range s.graph.Out(goal, RelMeans) {
		if !primitives[e.To] {
			continue
		}
		scope := e.MetaString("scope")
		if !s.scopeMatches(target, scope) {
			continue
		}
		params := map[string]any{}
		for k, v := range e.Meta {
			if k != "scope" && k != "requires" && k != "note" {
				params[k] = v
			}
		}
		cmd, _ := params["command"].(bool)
		delete(params, "command")
		tgt := e.MetaString("target")
		plans = append(plans, Plan{Goal: goal, Primitive: e.To, Params: params, P: round(s.EdgeProb(e), 3),
			Note: e.MetaString("note"), Requires: e.MetaString("requires"), Scope: scope, Target: tgt, Command: cmd, EdgeID: e.ID,
			Part: tgt != "" && s.partOf(target, tgt)})
	}
	sort.SliceStable(plans, func(i, j int) bool {
		if (plans[i].Scope != "") != (plans[j].Scope != "") {
			return plans[i].Scope != ""
		}
		return plans[i].P > plans[j].P
	})
	if len(plans) > 0 {
		return plans
	}
	// A primitive goal is its own single plan (the cursor's move, a click).
	if primitives[goal] {
		return []Plan{{Goal: goal, Primitive: goal, P: 1}}
	}
	return plans
}

// ExtentWithParts returns the rect an instance acts on: its own rect grown
// by the parts confirmed on it that touch it (a window's header above its
// body). Only the evidence recorded in the instance's own chain is used.
func ExtentWithParts(inst *Instance) Rect {
	r := inst.Rect
	for _, item := range inst.Chain {
		if item.Status != StatusSatisfied || (item.Relation != RelHasPart && item.Relation != RelLocated) {
			continue
		}
		for _, ev := range item.Evidence {
			r = mergePart(r, ev.Rect)
		}
	}
	return r
}

func mergePart(r, e Rect) Rect {
	touching := abs64(e.Y1-r.Y0) <= 4 || abs64(r.Y1-e.Y0) <= 4 || abs64(e.X1-r.X0) <= 4 || abs64(r.X1-e.X0) <= 4 || r.Overlaps(e)
	if !touching {
		return r
	}
	// Only parts of comparable width/height are merged (not a whole panel
	// behind a small button).
	if e.W() >= r.W()*50/100 && e.H() <= r.H()+80 || e.H() >= r.H()*50/100 && e.W() <= r.W()+80 {
		return Rect{X0: min(r.X0, e.X0), Y0: min(r.Y0, e.Y0), X1: max(r.X1, e.X1), Y1: max(r.Y1, e.Y1)}
	}
	return r
}

// ExtentOn computes the acting extent of an instance on an observation,
// including the parts of the concept (and of its own parts, two levels
// down) that were identified there and touch it: a program's window, and
// that window's header above it.
func (s *Space) ExtentOn(ctx context.Context, obs *Observation, inst *Instance) Rect {
	r := ExtentWithParts(inst)
	if obs == nil {
		return r
	}
	concepts := map[string]bool{}
	var parts []string
	var collect func(id string, depth int)
	collect = func(id string, depth int) {
		if depth > 2 {
			return
		}
		for _, cid := range s.graph.Lineage(id) {
			for _, e := range s.graph.Out(cid, RelHasPart) {
				if e.P < 0.5 || concepts[e.To] {
					continue
				}
				concepts[e.To] = true
				parts = append(parts, e.To)
				collect(e.To, depth+1)
			}
		}
	}
	collect(inst.ConceptID, 0)
	for _, part := range parts {
		_ = s.ensureEvidence(ctx, obs, part, 0)
		for _, c := range s.NewEvaluator(obs).Evaluate(ctx, part, 12) {
			if c.Identified {
				r = mergePart(r, c.Rect)
			}
		}
	}
	return r
}

// findInside returns the identified instance of a concept that lies inside a
// region on an observation (e.g. the close button inside a window), or that
// mostly coincides with it.
func (s *Space) findInside(ctx context.Context, obs *Observation, conceptID string, within Rect) *Instance {
	if obs == nil {
		return nil
	}
	var best *Instance
	for _, inst := range s.NewEvaluator(obs).Evaluate(ctx, conceptID, 12) {
		if !inst.Identified {
			continue
		}
		if within.Pad(3).ContainsRect(inst.Rect) {
			return inst
		}
		if within.IoU(inst.Rect) >= 0.5 && (best == nil || within.IoU(inst.Rect) > within.IoU(best.Rect)) {
			best = inst
		}
	}
	return best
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
// known (from the last full observation, or from working memory before the
// first observation of a follow-up clause).
func (r *Runner) onScreen(conceptID string) bool {
	if len(r.ep.OnScreen) > 0 {
		for _, inst := range r.ep.OnScreen {
			if inst.Identified && (inst.ConceptID == conceptID || r.s.graph.IsA(inst.ConceptID, conceptID)) {
				return true
			}
		}
		return false
	}
	return len(r.s.Memory().Present(conceptID, r.s.graph)) > 0
}
