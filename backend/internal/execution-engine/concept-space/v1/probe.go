package conceptspace

import (
	"math"
	"math/rand"
	"sort"
)

// Pixels is the instrumented pixel reader handed to probers. Every read is
// counted per prober so the UI can show how much of the screen was actually
// probed; probers never touch the frame buffer directly.
type Pixels struct {
	obs    *Observation
	prober string
	reads  int
}

// At returns the color at (x,y); reads outside the frame are black.
func (p *Pixels) At(x, y int) rgb {
	if x < 0 || y < 0 || x >= p.obs.W || y >= p.obs.H {
		return rgb{}
	}
	p.reads++
	return p.obs.Pix[y*p.obs.W+x]
}

// Reads returns the number of pixels read so far.
func (p *Pixels) Reads() int { return p.reads }

// Size returns the frame dimensions.
func (p *Pixels) Size() (int, int) { return p.obs.W, p.obs.H }

// RNG returns the observation's deterministic random source.
func (p *Pixels) RNG() *rand.Rand { return p.obs.rng }

// ColorShare is a dominant color and the share of samples near it.
type ColorShare struct {
	Color rgb
	Share float64
	N     int
}

// dominantOf clusters samples by tolerance and returns the most common color.
func dominantOf(samples []rgb, tol int) ColorShare {
	if len(samples) == 0 {
		return ColorShare{}
	}
	best, bestN := samples[0], 0
	for _, c := range samples {
		n := 0
		for _, o := range samples {
			if similar(c, o, tol) {
				n++
			}
		}
		if n > bestN {
			best, bestN = c, n
		}
	}
	return ColorShare{Color: best, Share: float64(bestN) / float64(len(samples)), N: len(samples)}
}

// RowEstimate samples n evenly spaced pixels of a row.
func (p *Pixels) RowEstimate(y, n, tol int) ColorShare {
	n = max(1, min(n, p.obs.W))
	samples := make([]rgb, 0, n)
	for i := 0; i < n; i++ {
		samples = append(samples, p.At((i*2+1)*p.obs.W/(n*2), y))
	}
	return dominantOf(samples, tol)
}

// LineEstimate samples n evenly spaced pixels of a column.
func (p *Pixels) LineEstimate(x, n, tol int) ColorShare {
	n = max(1, min(n, p.obs.H))
	samples := make([]rgb, 0, n)
	for i := 0; i < n; i++ {
		samples = append(samples, p.At(x, (i*2+1)*p.obs.H/(n*2)))
	}
	return dominantOf(samples, tol)
}

// RowShare returns the fraction of n evenly spaced pixels of a row within tol of c.
func (p *Pixels) RowShare(y int, n int, c rgb, tol int) float64 {
	n = max(1, min(n, p.obs.W))
	hits := 0
	for i := 0; i < n; i++ {
		if similar(p.At((i*2+1)*p.obs.W/(n*2), y), c, tol) {
			hits++
		}
	}
	return float64(hits) / float64(n)
}

// SimilarShare returns the fraction of n jittered pixels of r within tol of c.
func (p *Pixels) SimilarShare(r Rect, n int, c rgb, tol int) float64 {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 || n <= 0 {
		return 0
	}
	hits := 0
	for i := 0; i < n; i++ {
		if similar(p.At(r.X0+p.obs.rng.Intn(r.W()), r.Y0+p.obs.rng.Intn(r.H())), c, tol) {
			hits++
		}
	}
	return float64(hits) / float64(n)
}

// GridShare returns the fraction of an evenly spaced 8×4 grid of samples of
// r within tol of c: deterministic, for checks that must not flicker.
func (p *Pixels) GridShare(r Rect, c rgb, tol int) float64 {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 {
		return 0
	}
	hits, n := 0, 0
	for gy := 0; gy < 4; gy++ {
		for gx := 0; gx < 8; gx++ {
			x := r.X0 + (2*gx+1)*r.W()/16
			y := r.Y0 + (2*gy+1)*r.H()/8
			n++
			if similar(p.At(x, y), c, tol) {
				hits++
			}
		}
	}
	return float64(hits) / float64(n)
}

// UniformRect scores a rectangle as one uniform color distinct from its
// surroundings: inside/border similarity to the color and outside dissimilarity.
func (p *Pixels) UniformRect(r Rect, c rgb, tol, n int) RectConfirm {
	var out RectConfirm
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 {
		return out
	}
	inner := Rect{r.X0 + r.W()/5, r.Y0 + r.H()/5, r.X1 - r.W()/5, r.Y1 - r.H()/5}
	if inner.Area() > 0 {
		out.Inside = p.SimilarShare(inner, n, c, tol)
	}
	hits, total := 0, 0
	perEdge := max(2, n/4)
	for i := 0; i < perEdge; i++ {
		t := (float64(i) + 0.5) / float64(perEdge)
		x := r.X0 + int(t*float64(r.W()))
		y := r.Y0 + int(t*float64(r.H()))
		for _, pt := range [][2]int{{r.X0 + 1, y}, {r.X1 - 2, y}, {x, r.Y0 + 1}, {x, r.Y1 - 2}} {
			total++
			if similar(p.At(pt[0], pt[1]), c, tol) {
				hits++
			}
		}
	}
	out.Border = float64(hits) / float64(total)
	// Outside ring sampled directly along the four sides (a ring is thin
	// next to a big rectangle, so rejection sampling would collect too few
	// points and make the estimate flicker).
	pad := max(4, min(10, r.H()/4))
	hits, total = 0, 0
	for i := 0; i < n; i++ {
		along := p.obs.rng.Float64()
		off := 1 + p.obs.rng.Intn(pad)
		var x, y int
		switch p.obs.rng.Intn(4) {
		case 0: // above
			x, y = r.X0+int(along*float64(r.W())), r.Y0-off
		case 1: // below
			x, y = r.X0+int(along*float64(r.W())), r.Y1+off
		case 2: // left
			x, y = r.X0-off, r.Y0+int(along*float64(r.H()))
		default: // right
			x, y = r.X1+off, r.Y0+int(along*float64(r.H()))
		}
		if x < 0 || y < 0 || x >= p.obs.W || y >= p.obs.H || r.ContainsPoint(x, y) {
			continue
		}
		total++
		if similar(p.At(x, y), c, tol) {
			hits++
		}
	}
	out.Outside = float64(hits) / float64(max(1, total))
	return out
}

// RefineRect locates the exact edges of a uniform rectangle near a coarse
// estimate by binary-searching each edge with short line probes: the "probe
// more where it matters" step after a cheap grid pass. Each edge is searched
// within ±span in whichever direction the color ends.
func (p *Pixels) RefineRect(r Rect, c rgb, tol, span int) Rect {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.W() < 8 || r.H() < 8 {
		return r
	}
	// Vertical probes use the middle 60% of the height (and vice versa) so
	// corners and small interior details do not disturb the edge search.
	vInside := func(x int) bool {
		y0, y1 := r.Y0+r.H()/5, r.Y1-r.H()/5
		hits := 0
		for i := 0; i < 8; i++ {
			if similar(p.At(x, y0+(2*i+1)*(y1-y0)/16), c, tol) {
				hits++
			}
		}
		return hits >= 6
	}
	hInside := func(y int) bool {
		x0, x1 := r.X0+r.W()/5, r.X1-r.W()/5
		hits := 0
		for i := 0; i < 8; i++ {
			if similar(p.At(x0+(2*i+1)*(x1-x0)/16, y), c, tol) {
				hits++
			}
		}
		return hits >= 6
	}
	// boundary finds the transition of inside() between lo and hi (lo != hi
	// in inside()); it returns the coordinate of the transition.
	boundary := func(lo, hi int, inside func(int) bool) (int, bool) {
		if hi < lo {
			lo, hi = hi, lo
		}
		a, b := inside(lo), inside(hi)
		if a == b {
			return 0, false
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if inside(mid) == a {
				lo = mid
			} else {
				hi = mid
			}
		}
		return hi, true
	}
	if x, ok := boundary(max(0, r.X0-span), min(p.obs.W-1, r.X0+span), vInside); ok {
		if vInside(x) {
			r.X0 = x
		} else {
			r.X0 = x + 1
		}
	}
	if x, ok := boundary(max(0, r.X1-1-span), min(p.obs.W-1, r.X1-1+span), vInside); ok {
		if vInside(x) {
			r.X1 = x + 1
		} else {
			r.X1 = x
		}
	}
	if y, ok := boundary(max(0, r.Y0-span), min(p.obs.H-1, r.Y0+span), hInside); ok {
		if hInside(y) {
			r.Y0 = y
		} else {
			r.Y0 = y + 1
		}
	}
	if y, ok := boundary(max(0, r.Y1-1-span), min(p.obs.H-1, r.Y1-1+span), hInside); ok {
		if hInside(y) {
			r.Y1 = y + 1
		} else {
			r.Y1 = y
		}
	}
	if r.W() < 8 || r.H() < 8 {
		return Rect{}
	}
	return r
}

// trimmedBounds returns the bounding box of hits with up to 10% outliers
// dropped per side and the hit density inside it.
func trimmedBounds(xs, ys []int, area int) (Rect, float64) {
	if len(xs) == 0 {
		return Rect{}, 0
	}
	sx := append([]int(nil), xs...)
	sy := append([]int(nil), ys...)
	sort.Ints(sx)
	sort.Ints(sy)
	// Drop a few outliers per side, but never more than a handful of samples
	// (a dense regular grid must not lose whole rows/columns).
	trim := 0
	if len(sx) >= 50 {
		trim = min(3, len(sx)/50)
	}
	if len(sx)-trim*2 < 2 {
		trim = 0
	}
	b := Rect{X0: sx[trim], Y0: sy[trim], X1: sx[len(sx)-1-trim] + 1, Y1: sy[len(sy)-1-trim] + 1}
	in := 0
	for i := range xs {
		if b.ContainsPoint(xs[i], ys[i]) {
			in++
		}
	}
	expected := float64(len(xs)) * float64(max(1, b.Area())) / float64(max(1, area))
	return b, float64(in) / math.Max(1e-9, expected)
}

// RectEstimate samples n jittered pixels of a rectangle.
func (p *Pixels) RectEstimate(r Rect, n, tol int) ColorShare {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 || n <= 0 {
		return ColorShare{}
	}
	samples := make([]rgb, 0, n)
	for i := 0; i < n; i++ {
		samples = append(samples, p.At(r.X0+p.obs.rng.Intn(r.W()), r.Y0+p.obs.rng.Intn(r.H())))
	}
	return dominantOf(samples, tol)
}

// RegionEstimate is the result of sampling a region for foreground pixels.
type RegionEstimate struct {
	N        int
	Hits     int
	Fraction float64 // hits / N
	Bounds   Rect    // trimmed bounding box of the hits
	Density  float64 // hit concentration inside Bounds relative to uniform (1 = uniform)
}

// RegionEstimate samples n jittered pixels of r and counts the ones that
// differ from ref by more than tol. The hits are summarized by a trimmed
// bounding box (outliers dropped) and a density factor: a solid rectangle
// occupying a fraction of the sampled area concentrates its hits there.
func (p *Pixels) RegionEstimate(r Rect, n int, ref rgb, tol int) RegionEstimate {
	r = r.Clamp(p.obs.W, p.obs.H)
	out := RegionEstimate{N: n}
	if r.Area() == 0 || n <= 0 {
		return out
	}
	xs := make([]int, 0, n)
	ys := make([]int, 0, n)
	for i := 0; i < n; i++ {
		x, y := r.X0+p.obs.rng.Intn(r.W()), r.Y0+p.obs.rng.Intn(r.H())
		if dist(p.At(x, y), ref) > tol {
			out.Hits++
			xs = append(xs, x)
			ys = append(ys, y)
		}
	}
	out.Fraction = float64(out.Hits) / float64(n)
	if out.Hits == 0 {
		return out
	}
	out.Bounds, out.Density = trimmedBounds(xs, ys, r.Area())
	return out
}

// RectConfirm scores how rectangular a foreground region is: the share of
// foreground pixels strictly inside, on the border lines, and just outside.
type RectConfirm struct {
	Inside  float64
	Border  float64
	Outside float64
}

// ConfirmRectangle probes inside, along the four edges and in a ring outside.
func (p *Pixels) ConfirmRectangle(r Rect, ref rgb, tol, n int) RectConfirm {
	var out RectConfirm
	inner := r.Clamp(p.obs.W, p.obs.H)
	if inner.Area() == 0 {
		return out
	}
	// Inside (shrunk by 20%): expect foreground.
	ix0 := inner.X0 + inner.W()/5
	iy0 := inner.Y0 + inner.H()/5
	ix1 := inner.X1 - inner.W()/5
	iy1 := inner.Y1 - inner.H()/5
	if ix1 > ix0 && iy1 > iy0 {
		out.Inside = p.foregroundShare(Rect{ix0, iy0, ix1, iy1}, n, ref, tol)
	}
	// Border: points along the four edges, 1px inset.
	hits, total := 0, 0
	perEdge := max(2, n/4)
	for i := 0; i < perEdge; i++ {
		t := (float64(i) + 0.5) / float64(perEdge)
		x := inner.X0 + int(t*float64(inner.W()))
		y := inner.Y0 + int(t*float64(inner.H()))
		for _, pt := range [][2]int{{x, inner.Y0 + 1}, {x, inner.Y1 - 2}, {inner.X0 + 1, y}, {inner.X1 - 2, y}} {
			total++
			if dist(p.At(pt[0], pt[1]), ref) > tol {
				hits++
			}
		}
	}
	out.Border = float64(hits) / float64(total)
	// Outside ring: expect background.
	ring := inner.Pad(max(4, min(10, inner.H()/4))).Clamp(p.obs.W, p.obs.H)
	hits, total = 0, 0
	for i := 0; i < n*2 && total < n; i++ {
		x := ring.X0 + p.obs.rng.Intn(max(1, ring.W()))
		y := ring.Y0 + p.obs.rng.Intn(max(1, ring.H()))
		if inner.ContainsPoint(x, y) {
			continue
		}
		total++
		if dist(p.At(x, y), ref) > tol {
			hits++
		}
	}
	out.Outside = float64(hits) / float64(max(1, total))
	return out
}

func (p *Pixels) foregroundShare(r Rect, n int, ref rgb, tol int) float64 {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 || n <= 0 {
		return 0
	}
	hits := 0
	for i := 0; i < n; i++ {
		if dist(p.At(r.X0+p.obs.rng.Intn(r.W()), r.Y0+p.obs.rng.Intn(r.H())), ref) > tol {
			hits++
		}
	}
	return float64(hits) / float64(n)
}

// SeqTest is a sequential probability ratio test over Bernoulli samples. It
// decides how much confirmation a hypothesis needs: sampling stops as soon as
// the log-likelihood ratio favors H1 (hit rate P1) or H0 (hit rate P0) by the
// configured odds.
type SeqTest struct {
	P0, P1  float64
	Upper   float64 // LLR needed to confirm
	Lower   float64 // LLR needed to refute (negative)
	LLR     float64
	N, Hits int
}

// NewSeqTest creates a test with symmetric thresholds at the given log-odds.
func NewSeqTest(p0, p1, logOdds float64) *SeqTest {
	return &SeqTest{P0: clamp(p0, 0.001, 0.99), P1: clamp(p1, 0.001, 0.999), Upper: logOdds, Lower: -logOdds}
}

// Add records a sample.
func (t *SeqTest) Add(hit bool) {
	t.N++
	if hit {
		t.Hits++
		t.LLR += math.Log(t.P1 / t.P0)
		return
	}
	t.LLR += math.Log((1 - t.P1) / (1 - t.P0))
}

// AddBatch records n samples of which h hit.
func (t *SeqTest) AddBatch(h, n int) {
	for i := 0; i < n; i++ {
		t.Add(i < h)
	}
}

// Status returns "confirmed", "refuted" or "continue".
func (t *SeqTest) Status() string {
	switch {
	case t.LLR >= t.Upper:
		return "confirmed"
	case t.LLR <= t.Lower:
		return "refuted"
	}
	return "continue"
}

// Confidence maps the LLR to a probability with a neutral prior.
func (t *SeqTest) Confidence() float64 { return sigmoid(t.LLR) }

// TestView is the UI form of a sequential test.
type TestView struct {
	Status string  `json:"status"`
	N      int     `json:"n"`
	Hits   int     `json:"hits"`
	LLR    float64 `json:"llr"`
	P      float64 `json:"p"`
}

// View returns the UI form.
func (t *SeqTest) View() TestView {
	return TestView{Status: t.Status(), N: t.N, Hits: t.Hits, LLR: round(t.LLR, 2), P: round(t.Confidence(), 3)}
}

// TextLine is a row of text-like content inside a region.
type TextLine struct {
	Rect Rect
	Ink  float64 // share of samples that differ from the background
}

// TextLines finds rows of text-like content in a region by sampling a row
// profile every few pixels: rows in which a small share of the samples
// differ from the region's background, grouped into bands of a few pixels.
func (p *Pixels) TextLines(r Rect, step int) (rgb, []TextLine) {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.Area() == 0 {
		return rgb{}, nil
	}
	bg := p.RectEstimate(r, 32, 24).Color
	if step < 1 {
		step = 3
	}
	const n = 24
	type row struct {
		y   int
		ink float64
	}
	var rows []row
	for y := r.Y0 + 2; y < r.Y1-2; y += step {
		hits := 0
		for i := 0; i < n; i++ {
			x := r.X0 + (2*i+1)*r.W()/(2*n)
			if dist(p.At(x, y), bg) > 48 {
				hits++
			}
		}
		rows = append(rows, row{y, float64(hits) / float64(n)})
	}
	var lines []TextLine
	start, last, inkSum, inkN := -1, -1, 0.0, 0
	flush := func() {
		if start < 0 {
			return
		}
		if h := last - start + step; h >= 5 && h <= 45 {
			lines = append(lines, TextLine{Rect: Rect{X0: r.X0 + 4, Y0: start, X1: r.X1 - 4, Y1: last + 1}, Ink: inkSum / float64(max(1, inkN))})
		}
		start = -1
	}
	for i, rw := range rows {
		if rw.ink >= 0.06 {
			if start < 0 {
				start, inkSum, inkN = rw.y, 0, 0
			}
			last = rw.y
			inkSum += rw.ink
			inkN++
		} else if start >= 0 {
			if i+1 < len(rows) && rows[i+1].ink >= 0.06 {
				continue // a single gap row does not end a line
			}
			flush()
		}
	}
	flush()
	return bg, lines
}

// LineRegularity returns how evenly lines are spaced (0 = perfectly regular).
func LineRegularity(lines []TextLine) float64 {
	if len(lines) < 3 {
		return 1
	}
	var pitches []float64
	for i := 1; i < len(lines); i++ {
		pitches = append(pitches, float64(lines[i].Rect.Y0-lines[i-1].Rect.Y0))
	}
	mean := 0.0
	for _, v := range pitches {
		mean += v
	}
	mean /= float64(len(pitches))
	if mean <= 0 {
		return 1
	}
	variance := 0.0
	for _, v := range pitches {
		variance += (v - mean) * (v - mean)
	}
	variance /= float64(len(pitches))
	return sqrt(variance) / mean
}

// RefineForeground narrows a coarse foreground region to where the
// foreground actually ends on each side (binary search with row/column
// probes against the background color).
func (p *Pixels) RefineForeground(r Rect, bg rgb, span int) Rect {
	r = r.Clamp(p.obs.W, p.obs.H)
	if r.W() < 16 || r.H() < 16 {
		return r
	}
	fgRow := func(y int) bool {
		hits, n := 0, 0
		for i := 0; i < 12; i++ {
			x := r.X0 + (2*i+1)*r.W()/24
			n++
			if dist(p.At(x, y), bg) > 40 {
				hits++
			}
		}
		return hits*2 >= n
	}
	fgCol := func(x int) bool {
		hits, n := 0, 0
		for i := 0; i < 12; i++ {
			y := r.Y0 + (2*i+1)*r.H()/24
			n++
			if dist(p.At(x, y), bg) > 40 {
				hits++
			}
		}
		return hits*2 >= n
	}
	search := func(lo, hi int, inside func(int) bool, vertical bool) (int, bool) {
		if hi < lo {
			lo, hi = hi, lo
		}
		if inside(lo) == inside(hi) {
			return 0, false
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if inside(mid) == inside(lo) {
				lo = mid
			} else {
				hi = mid
			}
		}
		return hi, true
	}
	in := fgRow
	if v, ok := search(max(0, r.Y0-span), min(p.obs.H-1, r.Y0+span), in, true); ok && fgRow(v) {
		r.Y0 = v
	} else if ok {
		r.Y0 = v + 1
	}
	if v, ok := search(max(0, r.Y1-1-span), min(p.obs.H-1, r.Y1-1+span), in, true); ok && !fgRow(v) {
		r.Y1 = v
	} else if ok {
		r.Y1 = v + 1
	}
	in = fgCol
	if v, ok := search(max(0, r.X0-span), min(p.obs.W-1, r.X0+span), in, false); ok && fgCol(v) {
		r.X0 = v
	} else if ok {
		r.X0 = v + 1
	}
	if v, ok := search(max(0, r.X1-1-span), min(p.obs.W-1, r.X1-1+span), in, false); ok && !fgCol(v) {
		r.X1 = v
	} else if ok {
		r.X1 = v + 1
	}
	if r.W() < 16 || r.H() < 16 {
		return Rect{}
	}
	return r
}
