package conceptspace

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// SubgoalStep is one concrete or abstract step on a backward-chained path
// from the current desktop state to the target goal state.
type SubgoalStep struct {
	Goal       string  `json:"goal"`
	Target     string  `json:"target"`
	Plan       Plan    `json:"plan"`
	P          float64 `json:"p"`
	ApproxCost float64 `json:"approxCost"` // rough time/effort cost in seconds
	Risk       float64 `json:"risk"`       // 0..1
	Why        string  `json:"why,omitempty"`
}

// GoalPlan is a complete ranked candidate path from current state to target
// goal, produced by reverse search in the concept graph.
type GoalPlan struct {
	Feasible  bool          `json:"feasible"`
	Blocker   string        `json:"blocker,omitempty"`
	Steps     []SubgoalStep `json:"steps"`
	TotalP    float64       `json:"totalP"`
	TotalCost float64       `json:"totalCost"`
	Risk      float64       `json:"risk"`
	Utility   float64       `json:"utility"`
	Primary   Plan          `json:"primary"`
}

// BackwardPlan performs fast probabilistic reverse search from the target
// (res.ActionID, res.ActOn) back to the current world state (onScreen +
// ConceptMemory + local tool availability). It checks critical blockers first,
// expands prerequisites up to depth 2, estimates approximate cost/risk from
// graph durations & criticality, and ranks candidate paths by expected utility.
func (s *Space) BackwardPlan(res *Resolution, onScreen func(string) bool, activeDE string) []GoalPlan {
	if s == nil || res == nil {
		return nil
	}
	target := res.ActOn
	if target == "" {
		target = res.ConceptID
	}
	rawPlans := s.Plans(res.ActionID, target)
	if len(rawPlans) == 0 {
		return nil
	}

	var out []GoalPlan
	for _, p := range rawPlans {
		gp := s.evaluatePlanBackward(res, target, p, onScreen, activeDE, 0)
		if gp.Feasible {
			out = append(out, gp)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if math.Abs(out[i].Utility-out[j].Utility) > 1e-4 {
			return out[i].Utility > out[j].Utility
		}
		return out[i].TotalP > out[j].TotalP
	})
	// Beam cap: keep the top 8 most promising paths.
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func (s *Space) evaluatePlanBackward(res *Resolution, target string, p Plan, onScreen func(string) bool, activeDE string, depth int) GoalPlan {
	gp := GoalPlan{Feasible: true, Primary: p, TotalP: clamp(p.P, 0.05, 0.99)}
	cost := s.approxStepCost(target, p)
	risk := s.approxStepRisk(p)

	var prereqs []SubgoalStep

	// 1. Check command availability if this way runs a command.
	if p.Command {
		hasInstalled := s.hasInstalledCommand(target, res.ActionID, activeDE)
		if !hasInstalled {
			// Heavily demote ways whose commands aren't installed here.
			gp.TotalP *= 0.15
			cost += 4.0
		} else {
			// Locally installed commands are fast and reliable.
			gp.TotalP = min(0.96, gp.TotalP*1.15)
			cost *= 0.7
		}
	}

	// 2. Backward-chain explicit prerequisite (p.Requires) if not already on screen.
	if p.Requires != "" && p.Requires != target && p.Requires != res.ConceptID && (onScreen == nil || !onScreen(p.Requires)) {
		if depth < 2 {
			subPlans := s.Plans("act.open", p.Requires)
			if len(subPlans) > 0 {
				// Pick highest-probability way to bring the prerequisite on screen.
				bestSub := subPlans[0]
				subCost := s.approxStepCost(p.Requires, bestSub)
				if bestSub.Command && s.hasInstalledCommand(p.Requires, "act.open", activeDE) {
					subCost *= 0.7
				}
				prereqs = append(prereqs, SubgoalStep{
					Goal: "act.open", Target: p.Requires, Plan: bestSub,
					P: clamp(bestSub.P, 0.1, 0.95), ApproxCost: subCost,
					Why: fmt.Sprintf("prerequisite: bring %s on screen first", shortName(p.Requires)),
				})
				gp.TotalP *= clamp(bestSub.P, 0.2, 0.95)
				cost += subCost
			} else {
				// Prerequisite has no known way to open: low feasibility.
				gp.TotalP *= 0.2
				cost += 5.0
			}
		}
	}

	// 3. Backward-chain producer of a non-part target (e.g. applications-menu
	// produced by clicking applications-button) when not currently on screen.
	if p.Target != "" && !p.Part && p.Primitive != "act.run" && (onScreen == nil || !onScreen(p.Target)) {
		if prodFrom, prodAct, prodP := s.bestProducer(p.Target, onScreen); prodFrom != "" {
			prodCost := 0.8
			prereqs = append(prereqs, SubgoalStep{
				Goal: prodAct, Target: prodFrom,
				Plan: Plan{Goal: prodAct, Primitive: prodAct, P: prodP},
				P:    prodP, ApproxCost: prodCost,
				Why: fmt.Sprintf("produce %s via %s on %s", shortName(p.Target), shortName(prodAct), shortName(prodFrom)),
			})
			gp.TotalP *= clamp(prodP, 0.2, 0.95)
			cost += prodCost
		} else {
			cost += 1.5
		}
	}

	mainStep := SubgoalStep{
		Goal: p.Goal, Target: target, Plan: p,
		P: clamp(p.P, 0.05, 0.99), ApproxCost: cost, Risk: risk,
		Why: p.Note,
	}
	gp.Steps = append(prereqs, mainStep)
	gp.TotalCost = round(cost, 2)
	gp.Risk = round(risk, 2)
	gp.TotalP = round(gp.TotalP, 3)
	// Expected utility: favor high probability, low latency/cost, low risk.
	gp.Utility = round(gp.TotalP/(0.35+gp.TotalCost*0.18+gp.Risk*2.0), 4)
	return gp
}

// approxStepCost estimates step effort in seconds using graph duration
// metadata and primitive type.
func (s *Space) approxStepCost(target string, p Plan) float64 {
	base := 1.0
	switch p.Primitive {
	case "act.key":
		base = 0.35
	case "act.click", "act.double-click", "act.right-click":
		base = 0.65
	case "act.type":
		base = 0.85
	case "act.run":
		base = 0.75
	case "act.drag":
		base = 1.4
	}
	if _, maxMs, ok := s.DurationMs(target); ok && maxMs > 0 {
		// Approximate expected wait ~ 25% of max duration.
		base += float64(maxMs) * 0.00025
	}
	return base
}

// approxStepRisk maps criticality metadata to a 0..1 risk score.
func (s *Space) approxStepRisk(p Plan) float64 {
	if l, _ := p.Params["criticality"].(string); l != "" {
		return float64(criticalRank(l)) * 0.25
	}
	if a, ok := s.graph.Get(p.Primitive); ok {
		if l, _ := a.Attributes["criticality"].(string); l != "" {
			return float64(criticalRank(l)) * 0.25
		}
	}
	return 0.05
}

// hasInstalledCommand checks quickly whether at least one done-by command for
// target/action is installed on this computer (with DE awareness).
func (s *Space) hasInstalledCommand(target, actionID, activeDE string) bool {
	sources := append([]string{target}, s.graph.Lineage(target)...)
	if actionID != "" {
		sources = append(sources, actionID)
	}
	for _, cid := range sources {
		for _, e := range s.graph.Out(cid, RelDoneBy) {
			cmd := e.MetaString("cmd")
			if cmd == "" {
				continue
			}
			if ea := e.MetaString("action"); ea != "" && actionID != "" && ea != actionID {
				continue
			}
			req := strings.ToLower(e.MetaString("requires"))
			if req != "" && req != "none" && activeDE != "" && req != activeDE &&
				(req == "xfce" || req == "kde" || req == "gnome" || req == "mate" || req == "cinnamon") {
				continue
			}
			fields := strings.Fields(cmd)
			if len(fields) == 0 {
				continue
			}
			if strings.HasPrefix(fields[0], "{") || toolAvailable(fields[0]) {
				return true
			}
		}
	}
	return false
}

// bestProducer finds the highest-probability concept currently available on
// screen that produces `need` via a RelExpect edge.
func (s *Space) bestProducer(need string, onScreen func(string) bool) (string, string, float64) {
	sources := []string{need}
	for _, e := range s.graph.In(need, RelHasPart) {
		sources = append(sources, e.From)
	}
	bestFrom, bestAct, bestP := "", "", 0.0
	for _, cid := range uniqStrings(sources) {
		for _, e := range s.graph.In(cid, RelExpect) {
			if e.From == need {
				continue
			}
			if e.From != "desktop" && e.From != "display" && onScreen != nil && !onScreen(e.From) {
				continue
			}
			p := s.EdgeProb(e)
			for _, a := range e.MetaStrings("after") {
				if p > bestP {
					bestFrom, bestAct, bestP = e.From, a, p
				}
			}
		}
	}
	return bestFrom, bestAct, bestP
}
