package conceptspace

import (
	"context"
	"math"
	"strings"
	"time"
)

// visualHypothesis is built on the fly from the concept graph for any concept
// the engine wants to recognize: where it lives (container + region), what
// shape/size it has, and what content pattern proves or disproves it.
type visualHypothesis struct {
	ConceptID   string
	ContainerID string // e.g. desktop.panel, desktop.window, or "" (whole screen)
	Region      string // right | left | center | top | bottom | ""
	Shape       string // rectangle | square | circle | ""
	Pattern     string // time | text | icon | uniform | ""
	MinW, MaxW  int
	MinH, MaxH  int
	Prior       float64
}

// synthesizeHypothesis reads the concept's own relations and lineage in the
// graph to construct an approximate geometric and visual prober on demand.
func synthesizeHypothesis(g *Graph, conceptID, de string) visualHypothesis {
	h := visualHypothesis{ConceptID: conceptID, MinW: 12, MaxW: 1600, MinH: 8, MaxH: 1000, Prior: 0.35}
	c, ok := g.Get(conceptID)
	if !ok {
		return h
	}
	if c.Prior > 0 {
		h.Prior = clamp(c.Prior, 0.15, 0.85)
	}
	// Read container & region from RelLocated or incoming RelHasPart.
	for _, cid := range g.Lineage(conceptID) {
		for _, e := range g.Out(cid, RelLocated) {
			if of := e.MetaString("of"); of != "" && h.ContainerID == "" {
				h.ContainerID = of
			}
			if w := e.MetaString("where"); w != "" && h.Region == "" {
				h.Region = w
			}
		}
		for _, e := range g.Out(cid, RelHasShape) {
			if h.Shape == "" {
				h.Shape = shortName(e.To)
			}
		}
		for _, e := range g.Out(cid, RelShows) {
			if e.To == "time" && h.Pattern == "" {
				h.Pattern = "time"
			}
		}
		if h.Pattern == "" {
			if cc, ok := g.Get(cid); ok && cc.Attributes != nil {
				if pat, _ := cc.Attributes["pattern"].(string); pat != "" {
					h.Pattern = pat
				}
			}
		}
	}
	// Context-aware defaults for panel items / clocks / icons.
	if h.Pattern == "time" {
		if h.ContainerID == "" {
			h.ContainerID = CPanel
		}
		if h.Region == "" {
			if strings.ToLower(de) == "gnome" {
				h.Region = "center"
			} else {
				h.Region = "right"
			}
		}
		h.MinW, h.MaxW, h.MinH, h.MaxH = 24, 240, 8, 64
	} else if g.IsA(conceptID, CIcon) {
		h.Pattern = "icon"
		h.Shape = "square"
		h.MinW, h.MaxW, h.MinH, h.MaxH = 16, 128, 16, 128
	} else if g.IsA(conceptID, "desktop.label") || g.IsA(conceptID, "desktop.menu-entry") {
		h.Pattern = "text"
		h.MinW, h.MaxW, h.MinH, h.MaxH = 16, 480, 8, 48
	}
	return h
}

// synthProber ("pixel.synth") builds a lightweight, real-time visual prober
// from the concept graph for any concept:
//  1. Find the expected container (e.g. panel) and subregion (e.g. right side).
//  2. Sample sparse pixels to estimate the dominant background color.
//  3. Spot anomalous foreground pixels (salience attention).
//  4. Probe outward to approximate the bounding box.
//  5. Actively prove or disprove using concept-specific visual structure
//     (e.g. for a clock: digits -> two vertical colon dots -> digits),
//     updating log-odds step by step.
type synthProber struct{}

func (synthProber) ID() string   { return "pixel.synth" }
func (synthProber) Kind() string { return "pixel" }
func (synthProber) Desc() string {
	return "Real-time concept-driven prober: derives container, shape, and prove/disprove ink patterns (e.g. HH:MM digits+colon) directly from the concept graph."
}
func (synthProber) Needs() []string { return nil }

func (p synthProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Space == nil || px == nil || scope.ConceptID == "" {
		return nil, nil
	}
	de := scope.Space.graph.DE()
	h := synthesizeHypothesis(scope.Space.graph, scope.ConceptID, de)
	if h.Pattern == "" && h.ContainerID == "" {
		return nil, nil
	}

	// 1. Gather container rects.
	var containers []Rect
	if h.ContainerID != "" {
		_ = scope.Space.ensureEvidence(ctx, obs, h.ContainerID, 1)
		for _, e := range obs.Evidence(h.ContainerID) {
			if r := e.Rect.Clamp(obs.W, obs.H); !r.Empty() {
				containers = append(containers, r)
			}
		}
	}
	if len(containers) == 0 {
		if !scope.Rect.Empty() {
			containers = []Rect{scope.Rect.Clamp(obs.W, obs.H)}
		} else if h.ContainerID == "" {
			containers = []Rect{{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}}
		} else {
			return nil, nil
		}
	}

	var out []*Evidence
	for _, cont := range containers {
		if cont.W() < h.MinW || cont.H() < h.MinH {
			continue
		}
		// 2. Attention-guided background estimation: sample ~20 sparse pixels
		// across the container to identify its dominant background color.
		bg := estimateDominantColor(px, cont, 20)

		// 3. Narrow attention to the expected subregion inside the container.
		sub := focusSubregion(cont, h.Region)
		if sub.W() < h.MinW || sub.H() < h.MinH {
			sub = cont
		}

		// 4. Sparse salience spotter: look for pixels that differ from bg.
		seeds := spotSalientPixels(px, sub, bg, 22)
		if len(seeds) == 0 {
			continue
		}

		// Cluster nearby salient seeds and actively prove/disprove each candidate.
		boxes := clusterSeedsToBoxes(px, sub, bg, seeds, 22, h)
		for _, box := range boxes {
			lo := logit(h.Prior)
			var trace []string

			// Geometric verification.
			if box.W() < h.MinW || box.W() > h.MaxW || box.H() < h.MinH || box.H() > h.MaxH {
				continue
			}
			lo += 0.6
			trace = append(trace, "geometry-ok")
			if h.ContainerID != "" {
				lo += 0.5
				trace = append(trace, "in-"+shortName(h.ContainerID))
			}

			// Active prove/disprove based on concept pattern.
			switch h.Pattern {
			case "time":
				delta, steps := proveTimePattern(px, box, bg, 22)
				lo += delta
				trace = append(trace, steps...)
			case "text":
				delta, steps := proveTextRunPattern(px, box, bg, 22)
				lo += delta
				trace = append(trace, steps...)
			case "icon":
				aspect := box.Aspect()
				if aspect >= 0.55 && aspect <= 1.8 {
					lo += 0.8
					trace = append(trace, "compact-icon-shape")
				} else {
					lo -= 0.9
				}
			}

			post := sigmoid(lo)
			if post < 0.58 {
				continue
			}
			out = append(out, &Evidence{
				ConceptID: scope.ConceptID,
				ProberID:  p.ID(),
				Conf:      round(clamp(post, 0.58, 0.96), 2),
				Rect:      box,
				At:        time.Now(),
				Details: map[string]any{
					"synth":     true,
					"static":    true,
					"bg":        hexColor(bg),
					"pattern":   h.Pattern,
					"shape":     "rectangle",
					"shapeConf": 0.85,
					"steps":     trace,
				},
			})
		}
	}
	return out, nil
}

// estimateDominantColor samples n stratified pixels in r and returns the
// color with the most neighbors within tolerance (robust mode).
func estimateDominantColor(px *Pixels, r Rect, n int) rgb {
	if n < 4 {
		n = 4
	}
	cols := int(math.Ceil(math.Sqrt(float64(n) * float64(max(1, r.W())) / float64(max(1, r.H())))))
	if cols < 2 {
		cols = 2
	}
	if cols > n {
		cols = n
	}
	rows := max(1, n/cols)
	samples := make([]rgb, 0, cols*rows)
	for gy := 0; gy < rows; gy++ {
		y := r.Y0 + (gy*2+1)*r.H()/(rows*2)
		for gx := 0; gx < cols; gx++ {
			x := r.X0 + (gx*2+1)*r.W()/(cols*2)
			samples = append(samples, px.At(x, y))
		}
	}
	best := samples[0]
	bestCount := -1
	for _, a := range samples {
		cnt := 0
		for _, b := range samples {
			if similar(a, b, 16) {
				cnt++
			}
		}
		if cnt > bestCount {
			bestCount = cnt
			best = a
		}
	}
	return best
}

func focusSubregion(r Rect, region string) Rect {
	switch region {
	case "right":
		return Rect{X0: r.X0 + r.W()*65/100, Y0: r.Y0, X1: r.X1, Y1: r.Y1}
	case "left":
		return Rect{X0: r.X0, Y0: r.Y0, X1: r.X0 + r.W()*35/100, Y1: r.Y1}
	case "center":
		return Rect{X0: r.X0 + r.W()*32/100, Y0: r.Y0, X1: r.X0 + r.W()*68/100, Y1: r.Y1}
	case "top":
		return Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: r.Y0 + r.H()*35/100}
	case "bottom":
		return Rect{X0: r.X0, Y0: r.Y0 + r.H()*65/100, X1: r.X1, Y1: r.Y1}
	default:
		return r
	}
}

type xyPt struct{ x, y int }

// spotSalientPixels probes a sparse grid inside sub and returns coordinates
// whose color differs from bg by more than tol.
func spotSalientPixels(px *Pixels, sub Rect, bg rgb, tol int) []xyPt {
	stepX := max(4, sub.W()/24)
	stepY := max(3, sub.H()/6)
	var seeds []xyPt
	for y := sub.Y0 + stepY/2; y < sub.Y1; y += stepY {
		for x := sub.X0 + stepX/2; x < sub.X1; x += stepX {
			if !similar(px.At(x, y), bg, tol) {
				seeds = append(seeds, xyPt{x, y})
			}
		}
	}
	return seeds
}

// clusterSeedsToBoxes expands each spotted salient seed outward horizontally
// and vertically (bridging small inter-character gaps up to 12px) until clean
// background returns, then merges overlapping candidate boxes.
func clusterSeedsToBoxes(px *Pixels, sub Rect, bg rgb, seeds []xyPt, tol int, h visualHypothesis) []Rect {
	if len(seeds) == 0 {
		return nil
	}
	colHasInk := func(x, y0, y1 int) bool {
		step := max(1, (y1-y0)/8)
		for y := y0; y < y1; y += step {
			if !similar(px.At(x, y), bg, tol) {
				return true
			}
		}
		return false
	}
	var boxes []Rect
	for _, seed := range seeds {
		// Skip seeds already inside a discovered box.
		covered := false
		for _, b := range boxes {
			if b.Pad(4).ContainsPoint(seed.x, seed.y) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		// Scan left & right from seed.x across inter-glyph gaps <= 12px.
		y0, y1 := sub.Y0+1, sub.Y1-1
		if y1 <= y0 {
			y0, y1 = sub.Y0, sub.Y1
		}
		lx := seed.x
		gap := 0
		for x := seed.x - 1; x >= sub.X0 && gap <= 12; x-- {
			if colHasInk(x, y0, y1) {
				lx = x
				gap = 0
			} else {
				gap++
			}
		}
		rx := seed.x
		gap = 0
		for x := seed.x + 1; x < sub.X1 && gap <= 12; x++ {
			if colHasInk(x, y0, y1) {
				rx = x
				gap = 0
			} else {
				gap++
			}
		}
		// Tighten top & bottom inside [lx..rx].
		ty, by := y1, y0
		stepX := max(1, (rx-lx)/24)
		for y := y0; y < y1; y++ {
			for x := lx; x <= rx; x += stepX {
				if !similar(px.At(x, y), bg, tol) {
					if y < ty {
						ty = y
					}
					if y > by {
						by = y
					}
					break
				}
			}
		}
		if by < ty {
			continue
		}
		box := Rect{X0: max(sub.X0, lx-2), Y0: max(sub.Y0, ty-2), X1: min(sub.X1, rx+3), Y1: min(sub.Y1, by+3)}
		if box.W() >= h.MinW && box.H() >= h.MinH {
			boxes = append(boxes, box)
		}
	}
	return boxes
}

// proveTimePattern actively tests whether a candidate box contains a time
// value ("HH:MM"): horizontal glyph runs (digits) separated by a narrow
// two-vertical-dot colon (:) followed by more digit runs.
func proveTimePattern(px *Pixels, box Rect, bg rgb, tol int) (float64, []string) {
	w, h := box.W(), box.H()
	if w < 18 || h < 7 {
		return -1.0, []string{"too-small-for-time"}
	}
	// Build a compact column ink profile (sample every 1px horizontally, up to
	// 12 rows vertically inside the box).
	stepY := max(1, h/12)
	colInk := make([]int, w)
	colTop := make([]int, w)
	colBot := make([]int, w)
	colMid := make([]bool, w)
	midY := box.Y0 + h/2

	for dx := 0; dx < w; dx++ {
		x := box.X0 + dx
		top, bot := h, -1
		for y := box.Y0; y < box.Y1; y += stepY {
			if !similar(px.At(x, y), bg, tol) {
				colInk[dx]++
				ry := y - box.Y0
				if ry < top {
					top = ry
				}
				if ry > bot {
					bot = ry
				}
				if abs64(y-midY) <= max(1, stepY) {
					colMid[dx] = true
				}
			}
		}
		colTop[dx], colBot[dx] = top, bot
	}

	// Segment contiguous ink columns into glyph runs.
	type run struct {
		x0, x1   int
		inkCols  int
		hasMid   bool
		spanH    int
		hasGapAt bool // vertical gap in middle (two dots of a colon)
	}
	var runs []run
	for dx := 0; dx < w; dx++ {
		if colInk[dx] == 0 {
			continue
		}
		x0 := dx
		hasMid := false
		minT, maxB := h, -1
		for dx < w && colInk[dx] > 0 {
			if colMid[dx] {
				hasMid = true
			}
			if colTop[dx] < minT {
				minT = colTop[dx]
			}
			if colBot[dx] > maxB {
				maxB = colBot[dx]
			}
			dx++
		}
		x1 := dx - 1
		rw := x1 - x0 + 1
		spanH := max(0, maxB-minT)
		// A colon is narrow (1..4px wide), has ink above and below center, and
		// a clear background gap right at midY!
		isColon := rw <= 4 && spanH >= max(3, h/4) && !hasMid
		runs = append(runs, run{x0: x0, x1: x1, inkCols: rw, hasMid: hasMid, spanH: spanH, hasGapAt: isColon})
	}

	delta := 0.0
	var trace []string
	if len(runs) >= 3 {
		delta += 0.7
		trace = append(trace, "digit-runs")
	} else {
		return -0.8, []string{"too-few-glyphs"}
	}

	// Look for digit(s) -> colon (2 vertical dots) -> digit(s).
	for i := 1; i < len(runs)-1; i++ {
		if runs[i].hasGapAt {
			delta += 1.4
			trace = append(trace, "colon-2dots")
			if i+1 < len(runs) && runs[i+1].inkCols >= 2 {
				delta += 1.0
				trace = append(trace, "digits-after-colon")
			}
			return delta, trace
		}
	}
	return delta, trace
}

// proveTextRunPattern checks for >=3 horizontal glyph runs with consistent
// height inside a candidate box.
func proveTextRunPattern(px *Pixels, box Rect, bg rgb, tol int) (float64, []string) {
	w, h := box.W(), box.H()
	if w < 16 || h < 6 {
		return -0.8, []string{"too-small-for-text"}
	}
	stepX := max(1, w/60)
	stepY := max(1, h/8)
	runs := 0
	inRun := false
	for dx := 0; dx < w; dx += stepX {
		x := box.X0 + dx
		has := false
		for y := box.Y0; y < box.Y1; y += stepY {
			if !similar(px.At(x, y), bg, tol) {
				has = true
				break
			}
		}
		if has && !inRun {
			runs++
			inRun = true
		} else if !has {
			inRun = false
		}
	}
	if runs >= 3 {
		return 0.9, []string{"text-glyph-rhythm"}
	}
	return -0.5, []string{"no-text-rhythm"}
}
