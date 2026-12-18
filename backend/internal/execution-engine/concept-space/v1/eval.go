package conceptspace

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"
)

// Chain item statuses.
const (
	StatusAssumed   = "assumed"
	StatusSatisfied = "satisfied"
	StatusFailed    = "failed"
	StatusSkipped   = "skipped"
	StatusPending   = "pending"
)

// ChainItem is the evaluation of one requirement edge for one instance.
type ChainItem struct {
	Order        int         `json:"order"`
	EdgeID       string      `json:"edgeId"`
	Relation     string      `json:"relation"`
	ConceptID    string      `json:"concept"`
	ConceptName  string      `json:"conceptName"`
	P            float64     `json:"p"`     // effective probability (learned)
	PBase        float64     `json:"pBase"` // seeded probability
	Optional     bool        `json:"optional"`
	Status       string      `json:"status"`
	Conf         float64     `json:"conf"`
	Contribution float64     `json:"contribution"`
	Evidence     []*Evidence `json:"evidence,omitempty"`
	Note         string      `json:"note,omitempty"`
}

// Instance is one candidate occurrence of a concept on screen.
type Instance struct {
	ID            string       `json:"id"`
	ConceptID     string       `json:"concept"`
	ConceptName   string       `json:"conceptName"`
	Rect          Rect         `json:"rect"`
	Anchor        *Evidence    `json:"anchor"`
	Prior         float64      `json:"prior"`
	LogOdds       float64      `json:"logOdds"`
	Posterior     float64      `json:"posterior"`
	Identified    bool         `json:"identified"`
	Rejected      bool         `json:"rejected"`
	RejectReason  string       `json:"rejectReason,omitempty"`
	Chain         []*ChainItem `json:"chain"`
	EvaluatedAt   time.Time    `json:"evaluatedAt"`
	FirstSeen     time.Time    `json:"firstSeen"` // when the concept started existing on screen
	LastSeen      time.Time    `json:"lastSeen"`  // last time it was confirmed
	Confirmations int          `json:"confirmations"`
}

// Evaluator runs the requirement chain of concepts against one observation.
type Evaluator struct {
	s   *Space
	obs *Observation
	seq int
}

// NewEvaluator creates an evaluator for an observation.
func (s *Space) NewEvaluator(obs *Observation) *Evaluator {
	return &Evaluator{s: s, obs: obs}
}

// Evaluate recognizes instances of a concept: probers propose candidates
// (anchors), each candidate runs the probability-ordered requirement chain,
// and the posterior combines the evidence. Hard requirements that are not
// confirmed reject the instance.
func (ev *Evaluator) Evaluate(ctx context.Context, conceptID string, maxAnchors int) []*Instance {
	g := ev.s.graph
	c, ok := g.Get(conceptID)
	if !ok {
		return nil
	}
	if maxAnchors <= 0 {
		maxAnchors = ev.s.config.MaxAnchors
	}
	var anchors []*Evidence
	// Evidence offered for the concept itself (a label naming it, a header
	// button prober saying "this is the maximize button") is what it is;
	// only without any does what its ancestors' probers propose count (the
	// maximize button would otherwise be any window button at the right).
	if err := ev.s.ensureEvidence(ctx, ev.obs, conceptID, 0); err != nil && ctx.Err() != nil {
		return nil
	}
	anchors = append(anchors, ev.obs.Evidence(conceptID)...)
	if len(anchors) == 0 {
		for _, aid := range g.AnchorConcepts(conceptID) {
			if err := ev.s.ensureEvidence(ctx, ev.obs, aid, 0); err != nil && ctx.Err() != nil {
				return nil
			}
			anchors = append(anchors, ev.obs.Evidence(aid)...)
		}
	}
	anchors = topEvidence(anchors, maxAnchors, 0.2)
	anchors = dedupeAnchors(anchors)

	reqs := g.Requirements(conceptID)
	prior := ev.s.Prior(c)
	out := make([]*Instance, 0, len(anchors))
	for _, a := range anchors {
		inst := &Instance{
			ID:          fmt.Sprintf("i%d", ev.seq+1),
			ConceptID:   conceptID,
			ConceptName: c.Name,
			Rect:        a.Rect,
			Anchor:      a,
			Prior:       prior,
			EvaluatedAt: time.Now(),
		}
		ev.seq++
		ev.runChain(ctx, inst, reqs)
		out = append(out, inst)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Identified != out[j].Identified {
			return out[i].Identified
		}
		return out[i].Posterior > out[j].Posterior
	})
	return out
}

// dedupeAnchors keeps one anchor per region (the most confident), so a
// candidate proposed by several probers (structure and a learned prototype)
// is evaluated once.
func dedupeAnchors(anchors []*Evidence) []*Evidence {
	var out []*Evidence
	for _, a := range anchors {
		dup := false
		for _, b := range out {
			if a.Rect.IoU(b.Rect) >= 0.8 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}

// runChain walks the requirement chain in probability order. The prober that
// proposed the candidate is the first piece of evidence (linked through the
// is-a path when the candidate comes from a more general concept).
func (ev *Evaluator) runChain(ctx context.Context, inst *Instance, reqs []*Edge) {
	L := logit(inst.Prior)
	rejected := false
	if inst.Anchor != nil {
		p := ev.s.graph.IsAProbability(inst.ConceptID, inst.Anchor.ConceptID, ev.s.EdgeProb)
		item := &ChainItem{Order: 0, EdgeID: "anchor:" + inst.Anchor.ID, Relation: "candidate", ConceptID: inst.Anchor.ConceptID,
			P: round(p, 3), PBase: p, Status: StatusSatisfied, Conf: inst.Anchor.Conf, Evidence: []*Evidence{inst.Anchor}, Note: "proposed by " + inst.Anchor.ProberID}
		if c, ok := ev.s.graph.Get(inst.Anchor.ConceptID); ok {
			item.ConceptName = c.Name
		}
		item.Contribution = logLR(inst.Anchor.Conf, p, ev.s.FalsePositive(inst.Anchor.ConceptID))
		L += item.Contribution
		inst.Chain = append(inst.Chain, item)
	}
	for i, e := range reqs {
		item := &ChainItem{Order: i + 1, EdgeID: e.ID, Relation: e.Relation, ConceptID: e.To, P: ev.s.EdgeProb(e), PBase: e.P, Optional: e.Optional, Status: StatusPending}
		if c, ok := ev.s.graph.Get(e.To); ok {
			item.ConceptName = c.Name
		}
		if rejected {
			item.Status = StatusSkipped
			item.Note = "chain stopped: hard requirement failed"
			inst.Chain = append(inst.Chain, item)
			continue
		}
		conf, evids, note := ev.check(ctx, inst, e)
		item.Conf = conf
		item.Note = note
		item.Evidence = append(item.Evidence, evids...)
		switch {
		case note == StatusAssumed || note == "structural":
			item.Status = StatusAssumed
		case conf >= ev.s.config.HardThreshold:
			item.Status = StatusSatisfied
		default:
			item.Status = StatusFailed
			if !e.Optional {
				rejected = true
				inst.Rejected = true
				inst.RejectReason = fmt.Sprintf("hard requirement not confirmed: %s", item.ConceptName)
			}
		}
		if item.Status != StatusAssumed {
			item.Contribution = ev.contribution(e, conf, evids)
		}
		L += item.Contribution
		inst.Chain = append(inst.Chain, item)
	}
	inst.LogOdds = L
	inst.Posterior = sigmoid(L)
	inst.Identified = !rejected && inst.Posterior >= ev.s.config.IdentifyThreshold
}

// logLR is the log-likelihood ratio of evidence with confidence c for a
// requirement that holds with probability p and has false-positive rate f.
func logLR(c, p, f float64) float64 {
	num := c*p + (1-c)*(1-p)
	den := c*f + (1-c)*(1-f)
	return math.Log(max(num, 1e-9) / max(den, 1e-9))
}

// contribution is the weighted log-likelihood ratio of a requirement result.
// A constraint on evidence details (e.g. the label text) makes the evidence
// far more specific, so its false-positive rate shrinks accordingly.
func (ev *Evaluator) contribution(e *Edge, conf float64, evids []*Evidence) float64 {
	p := ev.s.EdgeProb(e)
	f := ev.s.FalsePositive(e.To)
	for range e.MetaWhere() {
		f *= 0.1
	}
	return ev.s.Reliability(e, evids) * logLR(conf, p, clamp(f, 0.005, 0.99))
}

// check evaluates one requirement edge for an instance and returns the
// confidence that the required concept holds, plus the supporting evidence.
func (ev *Evaluator) check(ctx context.Context, inst *Instance, e *Edge) (float64, []*Evidence, string) {
	g := ev.s.graph
	target, ok := g.Get(e.To)
	if !ok {
		return 0.5, nil, "unknown concept"
	}
	if target.Assumed > 0 {
		return target.Assumed, nil, StatusAssumed
	}
	// A link to a concept that cannot be observed (no prober can propose it,
	// e.g. "object requires exist" or a window's content area) is structural:
	// having no evidence for it neither confirms nor refutes the instance.
	if len(ev.s.graph.AnchorConcepts(target.ID)) == 0 && e.Relation != RelLocated {
		return 0.5, nil, "structural"
	}
	conf := 0.0
	var evids []*Evidence
	note := ""
	if e.Relation == RelLocated && target.Kind == KindRelation {
		ref, ok := ev.referenceRect(e.MetaString("of"), inst)
		if !ok {
			// A reference that cannot be observed (a workspace, the whole
			// display) neither confirms nor refutes the instance.
			if of := e.MetaString("of"); of != "" && len(g.AnchorConcepts(of)) == 0 && len(ev.obs.Evidence(of)) == 0 {
				return 0.5, nil, "structural"
			}
			return 0.02, nil, "no reference instance of " + e.MetaString("of")
		}
		conf = spatialConf(e.To, inst.Rect, ref)
		note = fmt.Sprintf("%s of %s", target.Name, e.MetaString("of"))
		return conf, nil, note
	}
	// A requirement on a geometric form is confirmed by the shape the
	// candidate's prober attributed to it (a header or a button extent is a
	// rectangle by construction).
	if target.Kind == KindGeo && inst.Anchor != nil && inst.Anchor.DetailString("shape") == target.Name {
		if c := inst.Anchor.DetailFloat("shapeConf"); c > conf {
			conf = c
			evids = append(evids, inst.Anchor)
			note = "shape of candidate"
		}
	}
	if attr := e.MetaString("attr"); attr != "" && inst.Anchor != nil {
		if inst.Anchor.DetailString(attr) == e.MetaString("value") {
			conf = inst.Anchor.DetailFloat(attr + "Conf")
			if conf <= 0 {
				conf = inst.Anchor.Conf * 0.8
			}
			evids = append(evids, inst.Anchor)
			note = "attribute of candidate"
		}
	}
	if err := ev.s.ensureEvidence(ctx, ev.obs, e.To, 0); err != nil && ctx.Err() != nil {
		return conf, evids, note
	}
	best := 0.0
	var bestEv *Evidence
	for _, cand := range ev.obs.Evidence(e.To) {
		if !cand.Matches(e.MetaWhere()) || !spatiallyRelated(e, inst, cand) {
			continue
		}
		if cand.Conf > best {
			best = cand.Conf
			bestEv = cand
		}
	}
	if bestEv != nil {
		evids = append(evids, bestEv)
		if best > conf {
			conf = best
		}
		note = bestEv.ProberID
	}
	if conf == 0 {
		conf = 0.02
		note = "no evidence"
	}
	return conf, evids, note
}

// referenceRect finds the rect of a reference concept (e.g. the panel or
// window that contains the instance, or the body a header sits on).
func (ev *Evaluator) referenceRect(conceptID string, inst *Instance) (Rect, bool) {
	if conceptID == "" {
		return Rect{}, false
	}
	best := Rect{}
	bestScore := 0.0
	for _, cand := range ev.obs.Evidence(conceptID) {
		score := float64(cand.Rect.Intersection(inst.Rect).Area()) / float64(max(1, inst.Rect.Area()))
		if score >= 1 {
			// Fully inside several (a strip within the panel): the largest
			// is the reference — a clock is not at the left end of a strip
			// cut around it, but of the whole panel.
			score = 1 + float64(cand.Rect.Area())/float64(max(1, ev.obs.W*ev.obs.H))
		}
		if score == 0 {
			// Touching: a header on top of its window body, a strip next to it.
			touching := (abs64(cand.Rect.Y1-inst.Rect.Y0) <= 4 || abs64(inst.Rect.Y1-cand.Rect.Y0) <= 4) &&
				min(cand.Rect.X1, inst.Rect.X1)-max(cand.Rect.X0, inst.Rect.X0) >= inst.Rect.W()*60/100
			if touching {
				score = 0.5
			}
		}
		if score > bestScore {
			bestScore = score
			best = cand.Rect
		}
	}
	if bestScore <= 0 {
		return Rect{}, false
	}
	return best, true
}

// spatiallyRelated reports whether evidence of a required concept lies where
// the relation expects it relative to the instance.
func spatiallyRelated(e *Edge, inst *Instance, cand *Evidence) bool {
	switch e.Relation {
	case RelHasPart:
		cx, cy := cand.Rect.Center()
		if inst.Rect.Pad(3).ContainsPoint(cx, cy) || inst.Rect.ContainmentOf(cand.Rect) >= 0.6 {
			return true
		}
		// A part attached to the top edge (a window's header above its body).
		over := min(inst.Rect.X1, cand.Rect.X1) - max(inst.Rect.X0, cand.Rect.X0)
		return cand.Rect.Y1 >= inst.Rect.Y0-2 && cand.Rect.Y1 <= inst.Rect.Y0+4 && over >= inst.Rect.W()*60/100
	case RelHasShape:
		return inst.Rect.IoU(cand.Rect) >= 0.4 || cand.Rect.ContainmentOf(inst.Rect) >= 0.8
	default: // requires: overlapping, or one contains the other
		return inst.Rect.Overlaps(cand.Rect) && (inst.Rect.ContainmentOf(cand.Rect) >= 0.6 || cand.Rect.ContainmentOf(inst.Rect) >= 0.6)
	}
}

// spatialConf grades a spatial relation between a rect and its reference.
func spatialConf(relation string, a, ref Rect) float64 {
	if ref.Area() == 0 || a.Area() == 0 {
		return 0.02
	}
	cx, cy := a.Center()
	rcx, rcy := ref.Center()
	diag := math.Hypot(float64(ref.W()), float64(ref.H()))
	scale := max(150.0, diag)
	switch relation {
	// ---- Containment, overlap & proximity ----
	case "rel.inside":
		return clamp01(ref.ContainmentOf(a) * 1.05)
	case "rel.contains":
		return clamp01(a.ContainmentOf(ref) * 1.05)
	case "rel.outside":
		return clamp01(1 - ref.ContainmentOf(a))
	case "rel.overlaps":
		if a.Overlaps(ref) {
			return clamp01(0.5 + 0.5*a.IoU(ref))
		}
		return 0.02
	case "rel.adjacent", "rel.touching":
		return clamp01(1 - rectDistance(a, ref)/24)
	case "rel.near":
		return clamp01(1 - rectDistance(a, ref)/150)
	case "rel.far":
		return clamp01(rectDistance(a, ref) / max(300.0, diag))

	// ---- Internal regions of ref ----
	case "rel.top", "rel.top-edge":
		t := float64(cy-ref.Y0) / float64(ref.H())
		return clamp01(1 - t/0.35)
	case "rel.bottom", "rel.bottom-edge":
		t := float64(cy-ref.Y0) / float64(ref.H())
		return clamp01(1 - (1-t)/0.35)
	case "rel.left", "rel.left-edge":
		u := float64(cx-ref.X0) / float64(ref.W())
		return clamp01(1 - u/0.35)
	case "rel.right", "rel.right-edge":
		u := float64(cx-ref.X0) / float64(ref.W())
		return clamp01(1 - (1-u)/0.35)
	case "rel.center", "rel.middle":
		dx := math.Abs(float64(cx-rcx)) / float64(max(1, ref.W()/2))
		dy := math.Abs(float64(cy-rcy)) / float64(max(1, ref.H()/2))
		return clamp01(1 - (dx+dy)/2)
	case "rel.top-left":
		return min(spatialConf("rel.top", a, ref), spatialConf("rel.left", a, ref))
	case "rel.top-right":
		return min(spatialConf("rel.top", a, ref), spatialConf("rel.right", a, ref))
	case "rel.bottom-left":
		return min(spatialConf("rel.bottom", a, ref), spatialConf("rel.left", a, ref))
	case "rel.bottom-right":
		return min(spatialConf("rel.bottom", a, ref), spatialConf("rel.right", a, ref))
	case "rel.left-end":
		return clamp01(1 - float64(cx-ref.X0)/(0.15*float64(ref.W())))
	case "rel.right-end":
		return clamp01(1 - float64(ref.X1-cx)/(0.15*float64(ref.W())))

	// ---- External relative directions (all 8 compass axes) ----
	case "rel.above", "rel.above-of":
		if cy >= ref.Y0 || a.X1 <= ref.X0 || a.X0 >= ref.X1 {
			return 0.02
		}
		gap := max(0, ref.Y0-a.Y1)
		return clamp01(1 - float64(gap)/200)
	case "rel.below", "rel.below-of", "rel.under":
		if cy <= ref.Y1 || a.X1 <= ref.X0 || a.X0 >= ref.X1 {
			return 0.02
		}
		gap := max(0, a.Y0-ref.Y1)
		return clamp01(1 - float64(gap)/200)
	case "rel.left-of":
		if cx >= ref.X0 || a.Y1 <= ref.Y0 || a.Y0 >= ref.Y1 {
			return 0.02
		}
		gap := max(0, ref.X0-a.X1)
		return clamp01(1 - float64(gap)/scale)
	case "rel.right-of":
		if cx <= ref.X1 || a.Y1 <= ref.Y0 || a.Y0 >= ref.Y1 {
			return 0.02
		}
		gap := max(0, a.X0-ref.X1)
		return clamp01(1 - float64(gap)/scale)
	case "rel.top-left-of":
		if cx >= rcx || cy >= rcy {
			return 0.02
		}
		return clamp01(1 - rectDistance(a, ref)/scale)
	case "rel.top-right-of":
		if cx <= rcx || cy >= rcy {
			return 0.02
		}
		return clamp01(1 - rectDistance(a, ref)/scale)
	case "rel.bottom-left-of":
		if cx >= rcx || cy <= rcy {
			return 0.02
		}
		return clamp01(1 - rectDistance(a, ref)/scale)
	case "rel.bottom-right-of":
		if cx <= rcx || cy <= rcy {
			return 0.02
		}
		return clamp01(1 - rectDistance(a, ref)/scale)
	case "rel.next-to", "rel.beside":
		horiz := a.Y1 > ref.Y0 && a.Y0 < ref.Y1
		vert := a.X1 > ref.X0 && a.X0 < ref.X1
		if !horiz && !vert {
			return 0.02
		}
		return clamp01(1 - rectDistance(a, ref)/200)
	case "rel.aligned-x", "rel.same-column":
		return clamp01(1 - math.Abs(float64(cx-rcx))/float64(max(40, max(a.W(), ref.W()))))
	case "rel.aligned-y", "rel.same-row":
		return clamp01(1 - math.Abs(float64(cy-rcy))/float64(max(24, max(a.H(), ref.H()))))

	// ---- Relative size & scale dimensions ----
	case "rel.larger-than":
		if a.Area() <= ref.Area() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*min(1.0, float64(a.Area()-ref.Area())/float64(ref.Area())))
	case "rel.smaller-than":
		if a.Area() >= ref.Area() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*float64(ref.Area()-a.Area())/float64(ref.Area()))
	case "rel.wider-than":
		if a.W() <= ref.W() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*min(1.0, float64(a.W()-ref.W())/float64(ref.W())))
	case "rel.narrower-than":
		if a.W() >= ref.W() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*float64(ref.W()-a.W())/float64(ref.W()))
	case "rel.taller-than":
		if a.H() <= ref.H() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*min(1.0, float64(a.H()-ref.H())/float64(ref.H())))
	case "rel.shorter-than":
		if a.H() >= ref.H() {
			return 0.05
		}
		return clamp01(0.5 + 0.5*float64(ref.H()-a.H())/float64(ref.H()))
	case "rel.same-size":
		hi, lo := float64(max(a.Area(), ref.Area())), float64(min(a.Area(), ref.Area()))
		return clamp01(lo / max(1, hi))
	}
	return 0.5
}

// rectDistance is the gap between two rectangles (0 when overlapping).
func rectDistance(a, b Rect) float64 {
	dx := 0
	if a.X1 < b.X0 {
		dx = b.X0 - a.X1
	} else if b.X1 < a.X0 {
		dx = a.X0 - b.X1
	}
	dy := 0
	if a.Y1 < b.Y0 {
		dy = b.Y0 - a.Y1
	} else if b.Y1 < a.Y0 {
		dy = a.Y0 - b.Y1
	}
	return math.Hypot(float64(dx), float64(dy))
}
