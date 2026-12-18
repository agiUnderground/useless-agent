package conceptspace

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// registerProbers installs the built-in probers. All of them derive concepts
// from raw pixels only: no OCR, no window-manager hints.
func registerProbers(s *Space) {
	r := s.registry
	r.Register(&panelProber{})
	r.Register(&panelItemsProber{})
	r.Register(&iconProber{})
	r.Register(&textProber{})
	r.Register(&regionsProber{})
	r.Register(&menuProber{})
	r.Register(&cursorProber{})
	r.Register(&prototypeProber{})
	r.Register(&popupProber{})
	r.Register(&headerProber{})
	r.Register(&headerButtonsProber{})
	r.Register(&desktopIconProber{})
	r.Register(&colorProber{})
	r.Register(&frameProber{})
	r.Register(&buttonProber{})
	r.Register(&lettersProber{})
	r.Register(&envProber{})
	r.Register(&backgroundProber{})
	r.Register(&screenProber{})
	r.Register(&coverProber{})
	r.Register(&lockScreenProber{})
	r.Register(&workingAreaProber{})
	r.Register(&launcherProber{})
	r.Register(&panelClockProber{})
	r.Register(&synthProber{})
	r.Register(&deltaWindowProber{})
}

// lettersProber reads the text of every label from its pixels (geometric
// letter forms, see letters.go) and tells which named concepts the text
// mentions: a thing named on screen is that thing — a menu entry reading
// "Terminal" is the terminal, as far as opening it goes.
type lettersProber struct{}

func (lettersProber) ID() string   { return "pixel.letters" }
func (lettersProber) Kind() string { return "pixel" }
func (lettersProber) Fanout() int  { return 48 }
func (lettersProber) Desc() string {
	return "Reads labels as geometric letter forms (no templates, no OCR) and names the concepts the text mentions."
}
func (lettersProber) Needs() []string { return []string{"desktop.label"} }

// NameMatch is a concept a label names, with how well its alias fits the letters.
type NameMatch struct {
	ConceptID string
	Alias     string
	Score     float64
}

// matchNames tells which concepts the words of a reading name: every word
// of one of the concept's aliases must be read in one of the label's words.
func matchNames(words [][]glyphItem, g *Graph) []NameMatch {
	var out []NameMatch
	for _, c := range g.Concepts() {
		if c.Hidden || c.Kind == KindAction || c.Kind == KindRelation || c.Kind == KindTime || len(c.Aliases) == 0 {
			continue
		}
		best, bestAlias := 0.0, ""
		for _, alias := range c.Aliases {
			tokens := Tokenize(alias)
			if len(tokens) == 0 || len(tokens) > len(words) {
				continue
			}
			total, ok := 0.0, true
			for _, tok := range tokens {
				runes := []rune(tok)
				// The token is looked for in each word of the label and in each
				// pair of adjacent words (a capital may be cut off its word).
				bestTok, bestLen := 0.0, 0
				consider := func(w []glyphItem) {
					if abs64(len(w)-len(runes)) > 1 && len(runes) > 2 {
						return
					}
					if sc := alignScore(w, runes); sc > bestTok {
						bestTok, bestLen = sc, len(w)
					}
				}
				for i, w := range words {
					consider(w)
					if i+1 < len(words) {
						consider(append(append([]glyphItem{}, w...), words[i+1]...))
					}
				}
				// A short word is easily read into garbage; a word read with
				// another length must fit all the better.
				need := 0.64
				if len(runes) > 5 {
					need = 0.6
				}
				if bestLen != len(runes) {
					need = max(need, 0.68)
				}
				if bestTok < need {
					ok = false
					break
				}
				total += bestTok
			}
			if ok {
				sc := total / float64(len(tokens))
				if sc > best {
					best, bestAlias = sc, alias
				}
			}
		}
		if best > 0 {
			out = append(out, NameMatch{ConceptID: c.ID, Alias: bestAlias, Score: round(best, 3)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

func (p lettersProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Anchor == nil || !obs.ReadText {
		return nil, nil
	}
	r := scope.Anchor.Rect.Clamp(obs.W, obs.H)
	if r.W() < 6 || r.H() < 5 {
		return nil, nil
	}
	key := "pixel.letters|read|" + scope.Anchor.ID
	if obs.Ran(key) {
		return nil, nil
	}
	obs.MarkRan(key, ProberRun{ProberID: p.ID(), ConceptID: "desktop.label", Scope: scope.Anchor.ID, At: time.Now()})
	var vocab map[string]bool
	if scope.Space != nil {
		vocab = scope.Space.words()
	}
	rd := readLine(px, r, vocab)
	if rd.Text == "" {
		return nil, nil
	}
	scope.Anchor.Details["text"] = rd.Text
	scope.Anchor.Details["textConf"] = round(rd.Score, 2)
	if scope.Space == nil {
		return nil, nil
	}
	var out []*Evidence
	// A label names the thing it is part of: the button it sits on, the
	// icon above it. The smallest thing that holds the label is what the
	// name is evidence for (a program named in a menu entry is the entry).
	holders := func(label Rect) *Evidence {
		var best *Evidence
		for _, cid := range []string{"desktop.panel-button", CApplicationsButton, "desktop.launcher", CIcon, "desktop.window-header", "desktop.button"} {
			for _, h := range obs.Evidence(cid) {
				if h.Rect.ContainsRect(label) && h.Rect.Area() >= label.Area() && h.Rect.Area() <= label.Area()*40 && (best == nil || h.Rect.Area() < best.Rect.Area()) {
					best = h
				}
			}
		}
		return best
	}
	for _, m := range matchNames(rd.Words, scope.Space.graph) {
		c, ok := scope.Space.graph.Get(m.ConceptID)
		if !ok {
			continue
		}
		// A name read on screen is specific evidence (its false-positive
		// rate is low), so a good reading of the word is strong confidence.
		conf := round(clamp(0.55+0.5*m.Score, 0, 0.98), 2)
		rect, details := r, map[string]any{"static": true, "text": rd.Text, "alias": m.Alias, "match": m.Score, "named": true, "contentRect": rectDetails(r)}
		if h := holders(r); h != nil {
			// The thing named is the holder: it keeps the holder's form
			// (its shape is a rectangle, as the holder's prober saw it).
			rect = h.Rect
			conf = round(conf*0.95, 2)
			for _, k := range []string{"shape", "shapeConf", "color", "glyphs"} {
				if v, ok := h.Details[k]; ok {
					details[k] = v
				}
			}
			details["contentRect"] = rectDetails(rect)
		}
		out = append(out, &Evidence{ConceptID: c.ID, ProberID: p.ID(), Conf: conf, Rect: rect, At: time.Now(), Details: details})
	}
	return out, nil
}

// desktopColor is the color of the empty desktop: the one remembered from
// frames where the desktop was mostly empty when known (a big window or an
// open menu would otherwise make the frame's dominant color the "desktop",
// and the desktop itself a "window"), else the frame's dominant color.
func desktopColor(px *Pixels, scope Scope) rgb {
	if scope.Space != nil {
		if c, ok := scope.Space.DesktopColor(); ok {
			return c
		}
	}
	// Prefer consensus of screen corners/edges (inset past panels): if a large
	// window covers >50% of the screen, whole-screen mode would mistake the
	// window's body for the desktop background!
	if cbg, ok := cornerDesktopColor(px, px.obs); ok {
		return cbg
	}
	return px.RectEstimate(Rect{X0: 0, Y0: 0, X1: px.obs.W, Y1: px.obs.H}, 64, 24).Color
}

// isBackground says whether the pixel at (x, y) looks like the empty desktop:
// like the desktop image remembered at that very place (a wallpaper), else
// like desktop, the desktop's color (computed once by the caller).
func isBackground(px *Pixels, scope Scope, desktop rgb, x, y int) bool {
	c := px.At(x, y)
	if scope.Space != nil {
		if f, ok := scope.Space.backgroundAt(x, y); ok {
			return dist(c, f) <= bgTolerance
		}
	}
	return dist(c, desktop) <= 40
}

func hexColor(c rgb) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func parseHexColor(s string) (rgb, bool) {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "#")
	if len(s) != 6 {
		return rgb{}, false
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return rgb{}, false
	}
	return rgb{b[0], b[1], b[2]}, true
}

func round(v float64, digits float64) float64 {
	p := 1.0
	for i := 0; i < int(digits); i++ {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
}

func rectDetails(r Rect) map[string]int {
	return map[string]int{"x0": r.X0, "y0": r.Y0, "x1": r.X1, "y1": r.Y1}
}

func rectFromDetails(m map[string]any) (Rect, bool) {
	v, ok := m["contentRect"].(map[string]int)
	if !ok {
		return Rect{}, false
	}
	return Rect{X0: v["x0"], Y0: v["y0"], X1: v["x1"], Y1: v["y1"]}, true
}

// stripProfile is a sparse column profile of a horizontal strip (a panel or
// one of its items): how many content pixels each sampled column has on a few
// sampled rows. It is computed once per strip and rectangle and shared by
// the panel-item, icon and text probers.
type stripProfile struct {
	Rect   Rect
	Stride int
	Tol    int // color distance from the background that counts as content
	Rows   []int
	Cols   int
	Count  []int
	YMin   []int
	YMax   []int
	Bg     rgb
	Line   map[int]bool
}

// stripProfile returns the cached sparse profile of a strip.
func (px *Pixels) stripProfile(r Rect) *stripProfile { return px.stripProfileTol(r, 48) }

// stripProfileTol is stripProfile with an explicit content tolerance.
func (px *Pixels) stripProfileTol(r Rect, tol int) *stripProfile {
	r = r.Clamp(px.obs.W, px.obs.H)
	key := fmt.Sprintf("%d,%d,%d,%d,%d", r.X0, r.Y0, r.X1, r.Y1, tol)
	if sp := px.obs.profile(key); sp != nil {
		return sp
	}
	stride := 3
	if r.W() <= 160 {
		stride = 1
	}
	sp := &stripProfile{Rect: r, Stride: stride, Tol: tol, Line: map[int]bool{}}
	sp.Cols = (r.W() + stride - 1) / stride
	step := max(1, r.H()/6)
	for y := r.Y0; y < r.Y1-1; y += step {
		sp.Rows = append(sp.Rows, y)
	}
	if len(sp.Rows) == 0 || sp.Rows[len(sp.Rows)-1] != r.Y1-2 {
		sp.Rows = append(sp.Rows, r.Y1-2)
	}
	// The strip's background: sampled along its top and bottom rows (where
	// the background shows even in a strip full of icons), deterministically.
	{
		var samples []rgb
		for _, y := range []int{r.Y0 + 1, r.Y1 - 2} {
			for i := 0; i < 24; i++ {
				samples = append(samples, px.At(r.X0+(2*i+1)*r.W()/48, y))
			}
		}
		sp.Bg = dominantOf(samples, 24).Color
	}
	for _, y := range sp.Rows {
		content := 0
		for j := 0; j < sp.Cols; j++ {
			if !similar(px.At(r.X0+j*stride, y), sp.Bg, 48) {
				content++
			}
		}
		// A border line spans the whole strip; a large icon filling most of a
		// narrow item does not count as one.
		if content >= sp.Cols*95/100 && sp.Cols >= 8 {
			sp.Line[y] = true
		}
	}
	sp.Count = make([]int, sp.Cols)
	sp.YMin = make([]int, sp.Cols)
	sp.YMax = make([]int, sp.Cols)
	for j := range sp.YMin {
		sp.YMin[j] = -1
	}
	for _, y := range sp.Rows {
		if sp.Line[y] {
			continue
		}
		for j := 0; j < sp.Cols; j++ {
			x := r.X0 + j*stride
			if similar(px.At(x, y), sp.Bg, 48) {
				continue
			}
			sp.Count[j]++
			if sp.YMin[j] < 0 || y < sp.YMin[j] {
				sp.YMin[j] = y
			}
			if y > sp.YMax[j] {
				sp.YMax[j] = y
			}
		}
	}
	px.obs.setProfile(key, sp)
	return sp
}

// segment is one content cluster of a strip with exact horizontal bounds.
type segment struct {
	X0, X1 int // inclusive
	YMin   int
	YMax   int
	Pixels int
}

// segments finds the content clusters of the profile, merging gaps up to
// gapTol pixels, and probes the exact boundaries of each cluster.
func (px *Pixels) segments(sp *stripProfile, gapTol int) []segment {
	var out []segment
	gapCols := gapTol / sp.Stride
	start, last, gap := -1, -1, 0
	ymin, ymax, pixels := 0, 0, 0
	flush := func() {
		if start < 0 {
			return
		}
		seg := segment{X0: sp.Rect.X0 + start*sp.Stride, X1: sp.Rect.X0 + last*sp.Stride + sp.Stride - 1, YMin: ymin, YMax: ymax, Pixels: pixels}
		// Exact boundaries: probe the columns around the stride-resolution edges.
		for x := seg.X0 - sp.Stride; x < seg.X0; x++ {
			if px.columnContent(sp, x) {
				seg.X0 = x
				break
			}
		}
		for x := seg.X1 + sp.Stride; x > seg.X1; x-- {
			if px.columnContent(sp, x) {
				seg.X1 = x
				break
			}
		}
		for x := seg.X0; x < seg.X0+sp.Stride && x <= seg.X1; x++ {
			if px.columnContent(sp, x) {
				seg.X0 = x
				break
			}
		}
		for x := seg.X1; x > seg.X1-sp.Stride && x >= seg.X0; x-- {
			if px.columnContent(sp, x) {
				seg.X1 = x
				break
			}
		}
		seg.X0 = max(sp.Rect.X0, seg.X0)
		seg.X1 = min(sp.Rect.X1-1, seg.X1)
		if seg.X1 >= seg.X0 {
			// Exact vertical extent: probe the rows just above and below the
			// sampled extent for the cluster's columns.
			step := sp.Rows[1] - sp.Rows[0]
			for y := seg.YMin - 1; y >= sp.Rect.Y0 && y >= seg.YMin-step; y-- {
				if px.rowHasContent(sp, y, seg.X0, seg.X1) {
					seg.YMin = y
				}
			}
			for y := seg.YMax + 1; y < sp.Rect.Y1 && y <= seg.YMax+step; y++ {
				if px.rowHasContent(sp, y, seg.X0, seg.X1) {
					seg.YMax = y
				}
			}
		}
		out = append(out, seg)
	}
	for j := 0; j < sp.Cols; j++ {
		if sp.Count[j] > 0 {
			if start < 0 {
				start, ymin, ymax, pixels = j, sp.YMin[j], sp.YMax[j], 0
			}
			last = j
			if sp.YMin[j] < ymin {
				ymin = sp.YMin[j]
			}
			if sp.YMax[j] > ymax {
				ymax = sp.YMax[j]
			}
			pixels += sp.Count[j]
			gap = 0
		} else if start >= 0 {
			gap++
			if gap > gapCols {
				flush()
				start = -1
			}
		}
	}
	flush()
	return out
}

// rowHasContent reports whether any column of [x0,x1] has content on a row.
func (px *Pixels) rowHasContent(sp *stripProfile, y, x0, x1 int) bool {
	if sp.Line[y] {
		return false
	}
	for x := x0; x <= x1; x++ {
		if !similar(px.At(x, y), sp.Bg, sp.Tol) {
			return true
		}
	}
	return false
}

// columnContent reports whether a column has content on the sampled rows.
func (px *Pixels) columnContent(sp *stripProfile, x int) bool {
	if x < sp.Rect.X0 || x >= sp.Rect.X1 {
		return false
	}
	for _, y := range sp.Rows {
		if sp.Line[y] {
			continue
		}
		if !similar(px.At(x, y), sp.Bg, sp.Tol) {
			return true
		}
	}
	return false
}

// panelProber detects panel strips along the top and bottom screen edges by
// probing a few pixels per row: it walks inward while rows keep the dominant
// color and requires a color transition (the desktop) to end the strip.
type panelProber struct{}

func (panelProber) ID() string   { return "pixel.panel" }
func (panelProber) Kind() string { return "pixel" }
func (panelProber) Desc() string {
	return "Probes a few pixels per row from the top and bottom screen edges; rows of one color ending at a color transition are a panel."
}
func (panelProber) Needs() []string { return nil }

func (p panelProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	var out []*Evidence
	for _, edge := range []struct {
		y0, step int
		name     string
	}{{0, 1, "top"}, {obs.H - 1, -1, "bottom"}} {
		// A floating panel (Plasma) leaves a strip of desktop between itself
		// and the screen edge: its own first row is a few rows further in, a
		// row of one color unlike the edge's.
		y0 := edge.y0
		est := px.RowEstimate(y0, 24, 20)
		if est.Share < 0.75 {
			edgeColor := est.Color
			found := false
			for d := 1; d <= 24; d++ {
				y := edge.y0 + edge.step*d
				if y < 0 || y >= obs.H {
					break
				}
				if e2 := px.RowEstimate(y, 24, 20); e2.Share >= 0.75 && dist(e2.Color, edgeColor) > 30 {
					y0, est, found = y, e2, true
					break
				}
			}
			if !found {
				continue
			}
		}
		bg := est.Color
		rowShare := func(d int) float64 {
			y := y0 + edge.step*d
			return px.RowShare(y, 12, bg, 24)
		}
		lastGood, firstBad := 0, -1
		for _, d := range []int{1, 2, 3, 5, 8, 12, 17, 24, 32, 45, 64, 90, 128, 159} {
			if y0+edge.step*d < 0 || y0+edge.step*d >= obs.H {
				break
			}
			if rowShare(d) < 0.5 {
				firstBad = d
				break
			}
			lastGood = d
		}
		if firstBad < 0 {
			continue // no transition: this is the desktop background, not a panel
		}
		lo, hi := lastGood, firstBad
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if rowShare(mid) >= 0.5 {
				lo = mid
			} else {
				hi = mid
			}
		}
		height := lo + 1
		// A single uniform border row in a different color belongs to the panel.
		y := y0 + edge.step*hi
		if border := px.RowEstimate(y, 12, 20); border.Share >= 0.7 && !similar(border.Color, bg, 30) {
			if ny := y + edge.step; ny >= 0 && ny < obs.H && px.RowShare(ny, 12, bg, 24) < 0.2 {
				height++
			}
		}
		if height < 14 || height >= 160 {
			continue
		}
		rect := Rect{X0: 0, Y0: y0, X1: obs.W, Y1: y0 + height}
		if edge.step < 0 {
			rect = Rect{X0: 0, Y0: y0 + 1 - height, X1: obs.W, Y1: y0 + 1}
		}
		uniformity := px.SimilarShare(rect, 96, bg, 24)
		if uniformity < 0.5 {
			continue
		}
		conf := round(clamp(0.4+0.6*uniformity, 0, 0.98), 2)
		out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: conf, Rect: rect, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": conf, "edge": edge.name, "height": rect.H(), "width": rect.W(), "uniformity": round(uniformity, 3), "color": hexColor(bg)}})
	}
	return append(out, p.partialStrips(obs, px, out, scope)...), nil
}

// partialStrips finds strips along the top and bottom edges that do not span
// the whole screen (a dock, a taskbar): runs of the edge row whose color
// differs from the desktop background, extending inward like a panel. Docks
// are full of icons, so a row counts as part of the strip when a fifth of it
// keeps the strip's color.
func (p panelProber) partialStrips(obs *Observation, px *Pixels, found []*Evidence, scope Scope) []*Evidence {
	desktop := desktopColor(px, scope)
	const sampleStep = 8
	var out []*Evidence
	// Runs that lie inside a full-width panel are its items, not panels.
	insideFound := func(r Rect) bool {
		for _, e := range found {
			if e.Rect.ContainsRect(r) {
				return true
			}
		}
		return false
	}
	for _, edge := range []struct {
		y0, step int
		name     string
	}{{0, 1, "top"}, {obs.H - 1, -1, "bottom"}} {
		type run struct {
			x0, x1 int
			color  rgb
		}
		var runs []run
		cur := run{x0: -1}
		for x := 0; x < obs.W; x += sampleStep {
			c := px.At(min(obs.W-1, x+sampleStep/2), edge.y0)
			foreground := dist(c, desktop) > 40
			if foreground && cur.x0 >= 0 && similar(c, cur.color, 24) {
				cur.x1 = x + sampleStep
				continue
			}
			if cur.x0 >= 0 {
				runs = append(runs, cur)
			}
			cur = run{x0: -1}
			if foreground {
				cur = run{x0: x, x1: x + sampleStep, color: c}
			}
		}
		if cur.x0 >= 0 {
			runs = append(runs, cur)
		}
		for _, rn := range runs {
			width := rn.x1 - rn.x0
			if width < 80 || width > obs.W*6/10 {
				continue // full-width strips are found by the main pass
			}
			inStrip := func(y int) bool {
				hits, n := 0, 0
				for i := 0; i < 16; i++ {
					x := rn.x0 + (2*i+1)*width/32
					n++
					if similar(px.At(x, y), rn.color, 24) {
						hits++
					}
				}
				return hits*5 >= n
			}
			lastGood, firstBad := 0, -1
			for _, d := range []int{1, 2, 3, 5, 8, 12, 17, 24, 32, 45, 64, 90, 128, 159} {
				y := edge.y0 + edge.step*d
				if y < 0 || y >= obs.H {
					break
				}
				if !inStrip(y) {
					firstBad = d
					break
				}
				lastGood = d
			}
			if firstBad < 0 {
				continue
			}
			lo, hi := lastGood, firstBad
			for hi-lo > 1 {
				mid := (lo + hi) / 2
				if inStrip(edge.y0 + edge.step*mid) {
					lo = mid
				} else {
					hi = mid
				}
			}
			height := lo + 1
			if height < 14 || height >= 160 {
				continue
			}
			rect := Rect{X0: rn.x0, Y0: 0, X1: rn.x1, Y1: height}
			if edge.step < 0 {
				rect = Rect{X0: rn.x0, Y0: obs.H - height, X1: rn.x1, Y1: obs.H}
			}
			if insideFound(Rect{X0: rn.x0, Y0: edge.y0, X1: rn.x1, Y1: edge.y0 + 1}) {
				continue
			}
			uniformity := px.GridShare(rect, rn.color, 24)
			if uniformity < 0.3 {
				continue
			}
			conf := round(clamp(0.45+0.5*uniformity, 0, 0.95), 2)
			out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: conf, Rect: rect, At: time.Now(),
				Details: map[string]any{"shape": "rectangle", "shapeConf": round(0.5+uniformity/2, 2), "edge": edge.name, "partial": true, "height": rect.H(), "width": rect.W(), "uniformity": round(uniformity, 3), "color": hexColor(rn.color)}})
		}
	}
	return out
}

// panelItemsProber splits a panel into its content items (buttons, labels,
// clocks) with a sparse column profile shared with the icon and text probers.
type panelItemsProber struct{}

func (panelItemsProber) ID() string   { return "pixel.panel-items" }
func (panelItemsProber) Kind() string { return "pixel" }
func (panelItemsProber) Desc() string {
	return "Samples a few rows across the panel; clusters of pixels that differ from the panel color become button candidates."
}
func (panelItemsProber) Needs() []string { return []string{"desktop.panel"} }

func (p panelItemsProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	pr := scope.Rect.Clamp(obs.W, obs.H)
	if pr.Area() == 0 || pr.H() < 10 || pr.W() < 30 {
		return nil, nil
	}
	// Light separators between items are not content; icons and text are.
	sp := px.stripProfileTol(pr, 60)
	if px.GridShare(pr, sp.Bg, 24) < 0.25 {
		return nil, nil
	}
	var out []*Evidence
	for _, seg := range mergeTextRuns(px.segments(sp, 5), pr.H()) {
		if seg.X1-seg.X0+1 < 6 || seg.Pixels < 4 {
			continue
		}
		r := Rect{X0: max(pr.X0, seg.X0-3), Y0: pr.Y0, X1: min(pr.X1, seg.X1+4), Y1: pr.Y1}
		contentH := float64(seg.YMax-seg.YMin+1) / float64(pr.H())
		density := float64(seg.Pixels) / float64((seg.X1-seg.X0+1)*len(sp.Rows))
		conf := 0.55
		if contentH >= 0.25 && contentH <= 0.95 {
			conf += 0.25
		}
		if density >= 0.04 && density <= 0.8 {
			conf += 0.1
		}
		content := Rect{X0: seg.X0, Y0: seg.YMin, X1: seg.X1 + 1, Y1: seg.YMax + 1}
		out = append(out, &Evidence{ConceptID: "desktop.panel-button", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.6, "contentH": round(contentH, 2), "density": round(density, 3),
				"posLeft": round(float64(seg.X0-pr.X0)/float64(pr.W()), 3), "panelColor": hexColor(sp.Bg), "contentRect": rectDetails(content), "contentW": content.W()}})
	}
	return out, nil
}

// mergeTextRuns joins neighboring clusters that are both short (lines of
// text) and close to each other: words are split by wider letter gaps than
// icons are split from each other, so a plain gap rule would cut "Appli
// cations" in two while gluing dock icons together.
func mergeTextRuns(segs []segment, panelH int) []segment {
	if len(segs) < 2 {
		return segs
	}
	out := []segment{segs[0]}
	short := func(s segment) bool { return s.YMax-s.YMin+1 <= panelH*60/100 }
	for _, cur := range segs[1:] {
		last := &out[len(out)-1]
		gap := cur.X0 - last.X1 - 1
		if short(*last) && short(cur) && gap <= 14 {
			last.X1 = cur.X1
			if cur.YMin < last.YMin {
				last.YMin = cur.YMin
			}
			if cur.YMax > last.YMax {
				last.YMax = cur.YMax
			}
			last.Pixels += cur.Pixels
			continue
		}
		out = append(out, cur)
	}
	return out
}

// itemBackground returns the panel color behind an item.
func itemBackground(scope Scope, sp *stripProfile) rgb {
	if scope.Anchor != nil {
		if c, ok := parseHexColor(scope.Anchor.DetailString("panelColor")); ok {
			return c
		}
	}
	return sp.Bg
}

// iconProber looks for a compact, colorful or structured cluster at the left
// of a panel item: an icon. Text (thin strokes, no saturation) is rejected.
type iconProber struct{}

func (iconProber) ID() string   { return "pixel.icon" }
func (iconProber) Kind() string { return "pixel" }
func (iconProber) Desc() string {
	return "Finds a compact cluster of saturated colors or sizeable blobs at the left of an item (an icon, as opposed to text)."
}
func (iconProber) Needs() []string { return []string{"desktop.panel-button", "desktop.window-button"} }

func (p iconProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	pr := scope.Rect.Clamp(obs.W, obs.H)
	if pr.Area() == 0 || pr.W() < 8 {
		return nil, nil
	}
	sp := px.stripProfileTol(pr, 60)
	bg := itemBackground(scope, sp)
	segs := px.segments(sp, 3)
	if len(segs) == 0 {
		return nil, nil
	}
	cand := segs[0]
	// An icon directly followed by text forms one cluster: split it at the
	// first gap and keep the compact left part.
	if cand.X1-cand.X0+1 > 48 {
		for x := cand.X0; x <= cand.X1; x++ {
			if !px.columnContent(sp, x) {
				if x-cand.X0 >= 8 && x-cand.X0 <= 48 && cand.X1-x >= 8 {
					cand.X1 = x - 1
				}
				break
			}
		}
	}
	cw := cand.X1 - cand.X0 + 1
	if cw < 8 || cw > 48 {
		return nil, nil
	}
	// Exact vertical extent and features: the candidate is small, so probe it fully.
	y0, y1 := pr.Y1, pr.Y0
	for y := pr.Y0; y < pr.Y1; y++ {
		for x := cand.X0; x <= cand.X1; x++ {
			if !similar(px.At(x, y), bg, 48) {
				if y < y0 {
					y0 = y
				}
				if y > y1 {
					y1 = y
				}
				break
			}
		}
	}
	if y1 < y0 {
		return nil, nil
	}
	ch := y1 - y0 + 1
	aspect := float64(cw) / float64(ch)
	if ch < 8 || ch > 48 || aspect < 0.5 || aspect > 2 {
		return nil, nil
	}
	var sat, content int
	colors := map[uint32]int{}
	cw2, ch2 := cw, ch
	mask := make([]bool, cw2*ch2)
	for y := y0; y <= y1; y++ {
		for x := cand.X0; x <= cand.X1; x++ {
			c := px.At(x, y)
			fg := !similar(c, bg, 48)
			mask[(y-y0)*cw2+(x-cand.X0)] = fg
			if !fg {
				continue
			}
			content++
			mx, mn := int(c.R), int(c.R)
			for _, v := range []int{int(c.G), int(c.B)} {
				mx = max(mx, v)
				mn = min(mn, v)
			}
			if mx-mn > 60 {
				sat++
			}
			colors[uint32(c.R>>5)<<6|uint32(c.G>>5)<<3|uint32(c.B>>5)]++
		}
	}
	blobShare := 0.0
	total, big := 0, 0
	for _, comp := range maskComponents(mask, cw2, ch2) {
		total += comp.Area
		if comp.Area >= 40 {
			big += comp.Area
		}
	}
	if total > 0 {
		blobShare = float64(big) / float64(total)
	}
	structure := 0
	for _, n := range colors {
		if n >= max(3, content/20) {
			structure++
		}
	}
	satShare := 0.0
	if content > 0 {
		satShare = float64(sat) / float64(content)
	}
	conf := 0.45
	if satShare >= 0.08 {
		conf += 0.3
	}
	if blobShare >= 0.5 && structure >= 2 {
		conf += 0.2
	}
	if aspect >= 0.7 && aspect <= 1.4 {
		conf += 0.05
	}
	// A run of narrow clusters is text, not an icon (the digits of a clock).
	glyphs := 0
	for _, g := range px.segments(sp, 0) {
		if g.X0 >= cand.X0 && g.X1 <= cand.X1 && g.X1-g.X0+1 <= 12 && g.YMax-g.YMin+1 >= 6 && g.YMax-g.YMin+1 <= 22 {
			glyphs++
		}
	}
	if glyphs >= 4 && float64(glyphs)*8 >= float64(cw) {
		return nil, nil
	}
	r := Rect{X0: cand.X0, Y0: y0, X1: cand.X1 + 1, Y1: y1 + 1}
	return []*Evidence{{ConceptID: "desktop.icon", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
		Details: map[string]any{"w": cw, "h": ch, "satShare": round(satShare, 2), "blobShare": round(blobShare, 2), "colors": structure, "shape": "rectangle", "shapeConf": 0.8, "contentRect": rectDetails(r)}}}, nil
}

// textProber recognizes text as a pixel pattern without OCR: a run of small
// glyph-like clusters (narrow, similar height, aligned on a baseline, evenly
// spaced). Which word it is stays unknown to pixels alone; identity comes
// from learned prototypes.
type textProber struct{}

func (textProber) ID() string   { return "pixel.text" }
func (textProber) Kind() string { return "pixel" }
func (textProber) Desc() string {
	return "Recognizes text as a run of glyph-like pixel clusters (narrow, same height, evenly spaced); no OCR."
}
func (textProber) Needs() []string { return []string{"desktop.panel-button", "desktop.window-header"} }

func (p textProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	pr := scope.Rect.Clamp(obs.W, obs.H)
	if pr.Area() == 0 || pr.W() < 12 {
		return nil, nil
	}
	sp := px.stripProfileTol(pr, 60)
	segs := px.segments(sp, 0) // every gap separates glyphs
	var out []*Evidence
	for i := 0; i < len(segs); i++ {
		// Glyphs must be narrow; a wide cluster is an icon or a block, not text.
		if segs[i].X1-segs[i].X0+1 > 12 {
			continue
		}
		run := []segment{segs[i]}
		for j := i + 1; j < len(segs); j++ {
			g := segs[j]
			w := g.X1 - g.X0 + 1
			h := g.YMax - g.YMin + 1
			if w > 12 || h < 6 || h > 22 {
				break
			}
			if abs64(g.YMin-run[0].YMin) > 3 || g.X0-segs[j-1].X1-1 > 6 {
				break
			}
			run = append(run, g)
		}
		if len(run) < 4 {
			continue
		}
		h := run[0].YMax - run[0].YMin + 1
		if h < 6 || h > 22 {
			continue
		}
		var gaps []float64
		for k := 1; k < len(run); k++ {
			gaps = append(gaps, float64(run[k].X0-run[k-1].X1-1))
		}
		mean, variance := 0.0, 0.0
		for _, g := range gaps {
			mean += g
		}
		mean /= float64(len(gaps))
		for _, g := range gaps {
			variance += (g - mean) * (g - mean)
		}
		variance /= float64(len(gaps))
		regularity := 0.0
		if mean > 0 {
			regularity = variance / (mean * mean)
		}
		conf := 0.45 + 0.25*float64(min(len(run)-3, 4))/4
		if len(run) >= 5 {
			conf += 0.15
		}
		if regularity <= 0.6 {
			conf += 0.15
		}
		r := Rect{X0: run[0].X0, Y0: run[0].YMin, X1: run[len(run)-1].X1 + 1, Y1: run[0].YMax + 1}
		out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"glyphs": len(run), "glyphH": h, "glyphW": round(float64(r.W())/float64(len(run)), 1), "regularity": round(regularity, 2), "contentRect": rectDetails(r)}})
		i += len(run) - 1 // runs do not overlap: continue after this one
	}
	return out, nil
}

func abs64(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// regionsProber finds uniform rectangular regions with a coarse grid of
// samples (every 24 px) and confirms the largest candidates by probing their
// interior, edges and surroundings.
type regionsProber struct{}

func (regionsProber) ID() string   { return "pixel.regions" }
func (regionsProber) Kind() string { return "pixel" }
func (regionsProber) Desc() string {
	return "Samples a coarse grid (one pixel per 24x24 cell), groups same-colored cells into rectangles and confirms the largest ones by probing their edges and surroundings."
}
func (regionsProber) Needs() []string { return nil }

func (p regionsProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	const step = 24
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	if gw < 2 || gh < 2 {
		return nil, nil
	}
	grid := make([]rgb, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			grid[gy*gw+gx] = px.At(min(obs.W-1, gx*step+step/2), min(obs.H-1, gy*step+step/2))
		}
	}
	type cand struct {
		gx, gy, w, h int
		color        rgb
	}
	var cands []cand
	visited := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			i := gy*gw + gx
			if visited[i] {
				continue
			}
			c := grid[i]
			w := 1
			for gx+w < gw && !visited[i+w] && similar(grid[i+w], c, 8) {
				w++
			}
			h := 1
		grow:
			for gy+h < gh {
				for k := 0; k < w; k++ {
					j := (gy+h)*gw + gx + k
					if visited[j] || !similar(grid[j], c, 8) {
						break grow
					}
				}
				h++
			}
			for yy := gy; yy < gy+h; yy++ {
				for xx := gx; xx < gx+w; xx++ {
					visited[yy*gw+xx] = true
				}
			}
			if w >= 2 && h >= 2 && !(w >= gw*9/10 && h >= gh*9/10) {
				cands = append(cands, cand{gx, gy, w, h, c})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].w*cands[i].h > cands[j].w*cands[j].h })
	var out []*Evidence
	for k, c := range cands {
		if k >= 12 {
			break
		}
		r := Rect{X0: c.gx*step + 2, Y0: c.gy*step + 2, X1: min(obs.W, (c.gx+c.w)*step-2), Y1: min(obs.H, (c.gy+c.h)*step-2)}
		if refined := px.RefineRect(r, c.color, 28, step); !refined.Empty() {
			r = refined
		}
		cf := px.UniformRect(r, c.color, 28, 24)
		if cf.Inside < 0.6 || cf.Border < 0.7 || cf.Outside > 0.3 {
			continue
		}
		score := round(cf.Inside*cf.Border*(1-cf.Outside), 2)
		conf := round(0.5+0.5*score, 2)
		aspect := r.Aspect()
		out = append(out, &Evidence{ConceptID: "geo.rectangle", ProberID: p.ID(), Conf: conf, Rect: r, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": conf, "color": hexColor(c.color), "w": r.W(), "h": r.H(), "uniform": score}})
		if aspect >= 0.8 && aspect <= 1.25 {
			out = append(out, &Evidence{ConceptID: "geo.square", ProberID: p.ID(), Conf: round(conf*0.95, 2), Rect: r, At: time.Now(),
				Details: map[string]any{"shape": "square", "shapeConf": round(conf*0.95, 2), "color": hexColor(c.color)}})
		}
		desktop := desktopColor(px, scope)
		if r.W() >= 240 && r.H() >= 150 && !(dist(c.color, desktop) < 40 && r.Area() > obs.W*obs.H*35/100) {
			out = append(out, &Evidence{ConceptID: "desktop.window", ProberID: p.ID(), Conf: round(0.3*score, 2), Rect: r, At: time.Now(),
				Details: map[string]any{"shape": "rectangle", "shapeConf": 0.9, "color": hexColor(c.color), "source": "uniform region"}})
		}
		if (r.Y1 >= obs.H-1 || r.Y0 <= 0) && r.W() >= 80 && r.W() <= obs.W*6/10 && r.H() >= 16 && r.H() <= 160 {
			out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: round(0.35+0.4*score, 2), Rect: r, At: time.Now(),
				Details: map[string]any{"shape": "rectangle", "shapeConf": round(0.5+score/2, 2), "color": hexColor(c.color), "edge": "framed-strip"}})
		}
	}
	return out, nil
}

// menuProber detects a popup that just appeared: it samples a grid against
// the reference frame (the frame before an action), clusters the changed
// samples into a rectangle and confirms it with a sequential test, adding
// probes until the rectangle is confirmed or refuted.
type menuProber struct{}

func (menuProber) ID() string   { return "pixel.menu" }
func (menuProber) Kind() string { return "dynamic" }
func (menuProber) Desc() string {
	return "Compares sampled pixels with the frame before the action; a changed rectangle is confirmed with a sequential test and must hold text lines before a menu is declared."
}
func (menuProber) Needs() []string { return nil }

func (p menuProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	out, err := p.byDiff(ctx, obs, px, scope)
	if err != nil || len(out) > 0 || ctx.Err() != nil {
		return out, err
	}
	// Nothing appeared: a menu that was already there (closing it is verified
	// against a frame that shows it) is found by what it is — a surface with
	// text lines — among the things that are not the desktop.
	return p.byShape(ctx, obs, px, scope)
}

// byShape finds menus without a change to compare with: a rectangle that is
// not the desktop, without a window's header, made of regular text lines.
func (p menuProber) byShape(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Space == nil {
		return nil, nil
	}
	if err := scope.Space.ensureEvidence(ctx, obs, CWindow, 0); err != nil && ctx.Err() != nil {
		return nil, err
	}
	var out []*Evidence
	n := 0
	for _, w := range obs.Evidence(CWindow) {
		if !obs.Hint.Empty() && w.Rect.Intersection(obs.Hint).Area()*4 < w.Rect.Area() {
			continue
		}
		if w.Rect.Area() < 3000 || w.Rect.Area() > obs.W*obs.H*9/10 {
			continue
		}
		header := false
		for _, h := range obs.Evidence("desktop.window-header") {
			if w.Rect.ContainsRect(h.Rect) || h.Rect.Intersection(w.Rect).Area()*2 >= h.Rect.Area() {
				header = true
				break
			}
		}
		if header {
			continue
		}
		_, lines := px.TextLines(w.Rect, 3)
		if len(lines) < 3 {
			continue
		}
		reg := LineRegularity(lines)
		if reg < 0.3 {
			continue
		}
		conf := round(clamp(0.5+0.35*reg, 0, 0.9), 2)
		out = append(out, &Evidence{ConceptID: "desktop.menu", ProberID: p.ID(), Conf: conf, Rect: w.Rect, At: time.Now(),
			Details: map[string]any{"byShape": true, "lines": len(lines), "regularity": round(reg, 2), "contentRect": rectDetails(w.Rect)}})
		for i, l := range lines {
			out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: 0.75, Rect: l.Rect, At: time.Now(),
				Details: map[string]any{"line": i, "ink": round(l.Ink, 2), "contentRect": rectDetails(l.Rect)}})
		}
		if n++; n >= 2 {
			break
		}
	}
	return out, nil
}

func (p menuProber) byDiff(ctx context.Context, obs *Observation, px *Pixels, _ Scope) ([]*Evidence, error) {
	ref := obs.Prev()
	if ref == nil || ref.W != obs.W || ref.H != obs.H || len(ref.Pix) != len(obs.Pix) {
		return nil, nil
	}
	area := obs.Hint
	hinted := !area.Empty()
	if !hinted {
		area = Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}
	}
	step := 24
	if hinted && area.W()*area.H() < obs.W*obs.H/4 {
		step = 16
	}
	var xs, ys []int
	for y := area.Y0 + step/2; y < area.Y1; y += step {
		for x := area.X0 + step/2; x < area.X1; x += step {
			if dist(px.At(x, y), ref.Pix[y*obs.W+x]) > 40 {
				xs = append(xs, x)
				ys = append(ys, y)
			}
		}
	}
	if len(xs) < 3 {
		return nil, nil
	}
	bounds, density := trimmedBounds(xs, ys, area.Area())
	if bounds.Area() < 3000 {
		return nil, nil
	}
	inner := Rect{X0: bounds.X0 + bounds.W()/10, Y0: bounds.Y0 + bounds.H()/10, X1: bounds.X1 - bounds.W()/10, Y1: bounds.Y1 - bounds.H()/10}
	ring := bounds.Pad(24).Clamp(obs.W, obs.H)
	test := NewSeqTest(0.08, 0.85, 3.0)
	for _, batch := range [][2]int{{24, 12}, {48, 24}, {96, 48}} {
		for i := 0; i < batch[0] && inner.Area() > 0; i++ {
			x, y := inner.X0+px.RNG().Intn(inner.W()), inner.Y0+px.RNG().Intn(inner.H())
			test.Add(dist(px.At(x, y), ref.Pix[y*obs.W+x]) > 40)
		}
		for i := 0; i < batch[1]; i++ {
			x, y := ring.X0+px.RNG().Intn(ring.W()), ring.Y0+px.RNG().Intn(ring.H())
			if bounds.ContainsPoint(x, y) {
				continue
			}
			test.Add(dist(px.At(x, y), ref.Pix[y*obs.W+x]) <= 40)
		}
		if test.Status() != "continue" {
			break
		}
	}
	if test.Status() != "confirmed" {
		return nil, nil
	}
	// A change is only a menu if what appeared is made of text lines.
	bg, lines := px.TextLines(bounds, 3)
	if len(lines) < 2 {
		return nil, nil
	}
	reg := LineRegularity(lines)
	conf := round(clamp((0.5+0.5*test.Confidence())*(0.7+0.3*min(1, density/2)), 0, 0.98), 2)
	var out []*Evidence
	out = append(out, &Evidence{ConceptID: "desktop.menu", ProberID: p.ID(), Conf: conf, Rect: bounds, At: time.Now(),
		Details: map[string]any{"appearedMs": obs.At.Sub(ref.At).Milliseconds(), "test": test.View(), "density": round(density, 2), "lines": len(lines), "regularity": round(reg, 2), "color": hexColor(bg), "shape": "rectangle", "shapeConf": conf, "area": bounds.Area()}})
	for i, l := range lines {
		out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: 0.8, Rect: l.Rect, At: time.Now(),
			Details: map[string]any{"line": i, "ink": round(l.Ink, 2), "contentRect": rectDetails(l.Rect)}})
	}
	return out, nil
}

// cursorProber reports the cursor position captured with the frame (metadata,
// not recognition).
type cursorProber struct{}

func (cursorProber) ID() string      { return "x.cursor" }
func (cursorProber) Kind() string    { return "meta" }
func (cursorProber) Desc() string    { return "Cursor position captured with the frame." }
func (cursorProber) Needs() []string { return nil }

func (p cursorProber) Probe(ctx context.Context, obs *Observation, _ *Pixels, _ Scope) ([]*Evidence, error) {
	if !obs.HasCursor {
		return nil, nil
	}
	return []*Evidence{{ConceptID: "desktop.cursor", ProberID: p.ID(), Conf: 1, Rect: Rect{X0: obs.CursorX - 8, Y0: obs.CursorY - 8, X1: obs.CursorX + 8, Y1: obs.CursorY + 8}.Clamp(obs.W, obs.H), At: time.Now(),
		Details: map[string]any{"x": obs.CursorX, "y": obs.CursorY}}}, nil
}

// maskComponents finds connected components of set mask pixels.
func maskComponents(mask []bool, w, h int) []component {
	parent := make([]int, w*h)
	for i := range parent {
		parent[i] = -1
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if !mask[i] {
				continue
			}
			parent[i] = i
			if x > 0 && parent[i-1] >= 0 {
				if ra, rb := find(i), find(i-1); ra != rb {
					parent[rb] = ra
				}
			}
			if y > 0 && parent[i-w] >= 0 {
				if ra, rb := find(i), find(i-w); ra != rb {
					parent[rb] = ra
				}
			}
		}
	}
	index := map[int]int{}
	var out []component
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			if parent[i] < 0 {
				continue
			}
			root := find(i)
			idx, ok := index[root]
			if !ok {
				idx = len(out)
				index[root] = idx
				out = append(out, component{ID: idx, Rect: Rect{X0: x, Y0: y, X1: x + 1, Y1: y + 1}})
			}
			c := &out[idx]
			c.Area++
			if x+1 > c.Rect.X1 {
				c.Rect.X1 = x + 1
			}
			if y+1 > c.Rect.Y1 {
				c.Rect.Y1 = y + 1
			}
		}
	}
	return out
}

// popupProber recognizes a menu that is already open (no frame difference):
// a light region made of several evenly spaced text lines. It works on the
// uniform rectangles the regions prober found, merging neighbours of the
// same color (text rows split a menu into strips on the coarse grid).
type popupProber struct{}

func (popupProber) ID() string   { return "pixel.popup" }
func (popupProber) Kind() string { return "pixel" }
func (popupProber) Desc() string {
	return "Recognizes an open menu by structure: a region of one color holding several evenly spaced text lines."
}
func (popupProber) Needs() []string { return nil }

func (p popupProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if s := scope.Space; s != nil {
		_ = s.ensureEvidence(ctx, obs, "desktop.panel", 0)
		_ = s.ensureEvidence(ctx, obs, CWindow, 0)
		_ = s.ensureEvidence(ctx, obs, "desktop.window-header", 0)
		_ = s.ensureEvidence(ctx, obs, "desktop.window-button", 0)
	}
	panels := obs.Evidence("desktop.panel")
	// The body of a window is also a region of one color with text lines;
	// what tells a menu from it is that no header sits on top of a menu
	// and no window buttons sit in its top-right corner.
	headers := obs.Evidence("desktop.window-header")
	buttons := obs.Evidence("desktop.window-button")
	underHeader := func(r Rect) bool {
		for _, h := range headers {
			// A header spanning the region's width whose band lies in the
			// region's top rows: the region is a window's body.
			if h.Rect.X0 <= r.X0+12 && h.Rect.X1 >= r.X1-12 && h.Rect.Y0 >= r.Y0-6 && h.Rect.Y0 <= r.Y0+40 {
				return true
			}
		}
		for _, b := range buttons {
			cx, cy := b.Rect.Center()
			if r.ContainsPoint(cx, cy) && cy-r.Y0 <= 40 && cx >= r.X1-80 {
				return true
			}
		}
		return false
	}
	inPanel := func(r Rect) bool {
		for _, pn := range panels {
			// Mostly inside a panel, or mostly made of the panel.
			if pn.Rect.Intersection(r).Area()*10 >= r.Area()*3 || pn.Rect.IoU(r) >= 0.3 || pn.Rect.ContainsRect(r) {
				return true
			}
		}
		return false
	}
	// Everything that is not desktop background, on a coarse grid.
	const step = 16
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	bg := desktopColor(px, scope)
	grid := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			cell := Rect{X0: gx * step, Y0: gy * step, X1: (gx + 1) * step, Y1: (gy + 1) * step}
			if inPanel(cell) {
				continue // panels are not popups, and must not glue a menu to them
			}
			grid[gy*gw+gx] = dist(px.At(min(obs.W-1, gx*step+step/2), min(obs.H-1, gy*step+step/2)), bg) > 48
		}
	}
	type cand struct{ r Rect }
	var cands []cand
	for _, c := range maskComponents(grid, gw, gh) {
		if c.Area < 4 || c.Area > 60*60 {
			continue
		}
		r := Rect{X0: c.Rect.X0 * step, Y0: c.Rect.Y0 * step, X1: min(obs.W, c.Rect.X1*step), Y1: min(obs.H, c.Rect.Y1*step)}
		if r.W() < 60 || r.H() < 40 || r.Area() > obs.W*obs.H/2 || inPanel(r) {
			continue
		}
		cands = append(cands, cand{r})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].r.Area() > cands[j].r.Area() })
	// A menu opened over a window joins it into one region of "not
	// desktop": the regions of one color inside a candidate are tried on
	// their own (the menu is a rectangle of one color holding text lines).
	var regions []Rect
	for _, c := range cands {
		r := Rect{X0: c.r.X0 + 4, Y0: c.r.Y0 + 4, X1: c.r.X1 - 4, Y1: c.r.Y1 - 4}.Clamp(obs.W, obs.H)
		if r.W() < 40 || r.H() < 30 {
			continue
		}
		regions = append(regions, r)
		if r.W() >= 120 && r.H() >= 120 {
			regions = append(regions, colorRegions(px, r, 8)...)
		}
	}
	var out []*Evidence
	checked := 0
	seen := map[Rect]bool{}
	for _, r := range regions {
		if checked >= 10 || seen[r] {
			continue
		}
		seen[r] = true
		checked++
		if r.W() < 40 || r.H() < 30 {
			continue
		}
		// A window has a header band of its own color at the top; a menu does
		// not. The body color is the region's dominant color (sampling a band
		// in the middle could land on a line of text).
		top := px.RectEstimate(Rect{X0: r.X0 + 8, Y0: r.Y0 + 2, X1: r.X1 - 8, Y1: min(r.Y1, r.Y0+8)}, 32, 24)
		body := px.RectEstimate(r, 48, 24)
		if top.Share >= 0.6 && dist(top.Color, body.Color) > 30 {
			continue
		}
		menuBG, lines := px.TextLines(r, 3)
		if len(lines) < 3 {
			continue
		}
		reg := LineRegularity(lines)
		conf := 0.5 + 0.3*math.Min(1, float64(len(lines))/5)
		switch {
		case reg <= 0.35:
			conf += 0.2
		case reg <= 0.7:
			conf += 0.1
		}
		rect := r
		if underHeader(rect) {
			continue
		}
		// The body of a window is of the window's own color; a menu that
		// opens over a window is of another color than what it covers.
		bodyOfWindow := false
		for _, w := range obs.Evidence(CWindow) {
			if w.ProberID == "pixel.cover" {
				continue // "something covers the desktop" is as well this very menu
			}
			if w.Rect.ContainmentOf(rect) >= 0.7 {
				if wc := px.RectEstimate(w.Rect, 32, 24); dist(wc.Color, menuBG) < 75 {
					bodyOfWindow = true
					break
				}
			}
		}
		if bodyOfWindow {
			continue
		}
		out = append(out, &Evidence{ConceptID: "desktop.menu", ProberID: p.ID(), Conf: round(clamp(conf, 0, 0.98), 2), Rect: rect, At: time.Now(),
			Details: map[string]any{"static": true, "lines": len(lines), "regularity": round(reg, 2), "color": hexColor(menuBG), "shape": "rectangle", "shapeConf": 0.8}})
		for i, l := range lines {
			out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: 0.75, Rect: l.Rect, At: time.Now(),
				Details: map[string]any{"static": true, "line": i, "ink": round(l.Ink, 2), "contentRect": rectDetails(l.Rect)}})
			// Each line of a menu is one entry: a label (with its icon) that
			// can be clicked for what it names.
			entry := l.Rect
			if entry.X0 > rect.X0 {
				entry.X0 = max(rect.X0+2, entry.X0-18) // the entry begins at its icon
			}
			out = append(out, &Evidence{ConceptID: "desktop.menu-entry", ProberID: p.ID(), Conf: 0.7, Rect: entry, At: time.Now(),
				Details: map[string]any{"static": true, "line": i, "contentRect": rectDetails(entry)}})
		}
	}
	return out, nil
}

// headerProber finds the header of a window: a band of one color at the top
// of the window that differs from the window's body.
type headerProber struct{}

func (headerProber) ID() string   { return "pixel.header" }
func (headerProber) Kind() string { return "pixel" }
func (headerProber) Desc() string {
	return "Finds a window's header: a band of one color at the top of the window, found with a few samples per row, that differs from the window body."
}
func (headerProber) Needs() []string { return []string{"desktop.window"} }

func (p headerProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	r := scope.Rect.Clamp(obs.W, obs.H)
	if s := scope.Space; s != nil {
		_ = s.ensureEvidence(ctx, obs, "desktop.panel", 0)
	}
	// A window that reaches the screen's top (a maximized one) has the
	// panel over it: its header is looked for under the panel.
	if r.Y0 <= 2 {
		for _, pn := range obs.Evidence("desktop.panel") {
			if pn.Rect.Y0 <= 4 && pn.Rect.W() >= obs.W/2 && pn.Rect.Y1 < r.Y1-40 && pn.Rect.Y1 > r.Y0 {
				r.Y0 = pn.Rect.Y1
			}
		}
	}
	// A panel is a band at the screen's edge, not a window's header: the
	// check is made on the header band once found (below).
	panelBand := func(h Rect) bool {
		for _, pn := range obs.Evidence("desktop.panel") {
			if pn.Rect.Intersection(h).Area()*10 >= h.Area()*7 && pn.Rect.W() >= obs.W/2 {
				return true
			}
		}
		return false
	}
	if r.W() < 80 || r.H() < 50 {
		return nil, nil
	}
	body := px.RectEstimate(Rect{X0: r.X0 + r.W()/4, Y0: r.Y0 + r.H()/2 - 8, X1: r.X1 - r.W()/4, Y1: min(r.Y1, r.Y0+r.H()/2+8)}, 24, 24)
	// Row shares are sampled inside the window only (the rest of the row is
	// other content).
	share := func(c rgb) func(int) bool {
		return func(y int) bool {
			hits, n := 0, 0
			for i := 0; i < 16; i++ {
				x := r.X0 + 8 + (2*i+1)*(r.W()-16)/32
				n++
				if similar(px.At(x, y), c, 28) {
					hits++
				}
			}
			return n > 0 && float64(hits) >= float64(n)*0.5
		}
	}
	var header rgb
	findHeight := func(top, lo, hi int, isIn func(int) bool) int {
		if !isIn(lo) || isIn(hi) {
			return 0
		}
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			if isIn(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		return lo
	}
	// A header inside the window area: a band at its top of another color.
	top := px.RectEstimate(Rect{X0: r.X0 + 8, Y0: r.Y0 + 2, X1: r.X1 - 8, Y1: min(r.Y1, r.Y0+8)}, 24, 24)
	headerRect := Rect{}
	conf := 0.0
	if top.Share >= 0.55 && dist(top.Color, body.Color) > 12 {
		header = top.Color
		in := share(header)
		if h := findHeight(r.Y0, r.Y0+4, r.Y0+min(120, r.H()/2), in); h > 0 && h-r.Y0+1 >= 14 {
			// A band thinner than 14 px is a border line, not a header.
			headerRect = Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: h + 1}
			conf = 0.85
		}
	}
	if !headerRect.Empty() && panelBand(headerRect) {
		return nil, nil
	}
	// A header above the window area: the regions prober usually finds only
	// the body (the header is another color). Never mistake the desktop
	// background above the window for a header.
	if headerRect.Empty() && r.Y0 >= 30 {
		above := px.RectEstimate(Rect{X0: r.X0 + 8, Y0: r.Y0 - 30, X1: r.X1 - 8, Y1: r.Y0 - 4}, 24, 24)
		bg := desktopColor(px, scope)
		aboveIsDesktop := isBackground(px, scope, bg, r.X0+r.W()/2, r.Y0-14)
		if !aboveIsDesktop && above.Share >= 0.55 && dist(above.Color, body.Color) > 12 {
			header = above.Color
			in := share(header)
			lo, hi := max(0, r.Y0-120), r.Y0-1
			if in(hi) && !in(lo) {
				for hi-lo > 1 {
					mid := (lo + hi) / 2
					if in(mid) {
						hi = mid
					} else {
						lo = mid
					}
				}
				headerRect = Rect{X0: r.X0, Y0: hi, X1: r.X1, Y1: r.Y0}
				conf = 0.8
			}
		}
	}
	// A header of the same color as the body (client-side decorations): what
	// gives it away is its window buttons at the top-right of the window.
	if headerRect.Empty() {
		band := Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: min(r.Y1, r.Y0+40)}
		sp := px.stripProfileTol(band, 20)
		var segs []segment
		for _, seg := range px.segments(sp, 2) {
			w := seg.X1 - seg.X0 + 1
			if w >= 6 && w <= 80 && seg.YMax-seg.YMin+1 >= 6 && seg.X0 >= r.X0+r.W()*60/100 {
				segs = append(segs, seg)
			}
		}
		if len(segs) > 0 {
			bottom := 0
			for _, seg := range segs {
				bottom = max(bottom, seg.YMax)
			}
			headerRect = Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: min(r.Y1, bottom+10)}
			header = body.Color
			conf = 0.72
		}
	}
	// Universal geometric fallback: a window's header sits at the very top of
	// the window even on flat/borderless/dark themes where header and body
	// share nearly the same color.
	if headerRect.Empty() && r.W() >= 120 && r.H() >= 80 {
		hh := min(34, max(24, r.H()/12))
		cand := Rect{X0: r.X0, Y0: r.Y0, X1: r.X1, Y1: min(r.Y1, r.Y0+hh)}
		if !panelBand(cand) {
			headerRect = cand
			header = top.Color
			conf = 0.89
		}
	}
	if headerRect.Empty() {
		return nil, nil
	}
	return []*Evidence{{ConceptID: "desktop.window-header", ProberID: p.ID(), Conf: round(conf, 2), Rect: headerRect, At: time.Now(),
		Details: map[string]any{"color": hexColor(header), "bodyColor": hexColor(body.Color), "height": headerRect.H(), "shape": "rectangle", "shapeConf": 0.85, "panelColor": hexColor(header)}}}, nil
}

// headerButtonsProber finds the buttons at the right end of a window header:
// clusters of pixels that differ from the header color.
type headerButtonsProber struct{}

func (headerButtonsProber) ID() string   { return "pixel.header-buttons" }
func (headerButtonsProber) Kind() string { return "pixel" }
func (headerButtonsProber) Desc() string {
	return "Finds the buttons at the right end of a window header: clusters of pixels that differ from the header color."
}
func (headerButtonsProber) Needs() []string { return []string{"desktop.window-header"} }

func (p headerButtonsProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	hr := scope.Rect.Clamp(obs.W, obs.H)
	if hr.W() < 60 || hr.H() < 12 {
		return nil, nil
	}
	// Button faces differ only a little from the header color; if the default
	// tolerance misses faint/dark-theme icons, retry once with a tighter threshold.
	sp := px.stripProfileTol(hr, 24)
	segs := px.segments(sp, 2)
	rightSegs := 0
	for _, seg := range segs {
		w := seg.X1 - seg.X0 + 1
		if w >= 6 && w <= 90 && seg.YMax-seg.YMin+1 >= 5 && seg.X0 >= hr.X0+hr.W()*55/100 {
			rightSegs++
		}
	}
	if rightSegs == 0 {
		sp = px.stripProfileTol(hr, 14)
		segs = px.segments(sp, 2)
	}
	var out []*Evidence
	for _, seg := range segs {
		w := seg.X1 - seg.X0 + 1
		if w < 6 || w > 90 || seg.YMax-seg.YMin+1 < 5 {
			continue
		}
		if seg.X0 < hr.X0+hr.W()*55/100 {
			continue // the title sits on the left; the buttons on the right
		}
		rect := Rect{X0: max(hr.X0, seg.X0-6), Y0: hr.Y0, X1: min(hr.X1, seg.X1+7), Y1: hr.Y1}
		conf := 0.7
		if abs64(rect.W()-hr.H()) <= max(6, hr.H()/3) {
			conf += 0.1 // buttons are roughly square
		}
		content := Rect{X0: seg.X0, Y0: seg.YMin, X1: seg.X1 + 1, Y1: seg.YMax + 1}
		out = append(out, &Evidence{ConceptID: "desktop.window-button", ProberID: p.ID(), Conf: round(conf, 2), Rect: rect, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.8, "contentRect": rectDetails(content), "headerColor": hexColor(sp.Bg), "panelColor": hexColor(sp.Bg), "posRight": round(float64(hr.X1-seg.X1)/float64(hr.W()), 3)}})
	}
	// Which button is which is a matter of order: on Linux desktops the
	// close button is the rightmost, the maximize button next to it, the
	// minimize button next (minimize, maximize, close from left to right).
	buttons := out
	sort.SliceStable(buttons, func(i, j int) bool { return buttons[i].Rect.X0 > buttons[j].Rect.X0 })
	names := []string{"desktop.window-button.close", "desktop.window-button.maximize", "desktop.window-button.minimize"}
	confs := []float64{0.9, 0.8, 0.7}
	for i, b := range buttons {
		if i >= len(names) {
			break
		}
		out = append(out, &Evidence{ConceptID: names[i], ProberID: p.ID(), Conf: confs[i], Rect: b.Rect, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.8, "contentRect": b.Details["contentRect"], "order": i, "static": true}})
	}
	return out, nil
}

// desktopIconProber finds icons lying on the desktop: compact clusters of
// colored pixels outside panels, found with a coarse grid.
type desktopIconProber struct{}

func (desktopIconProber) ID() string   { return "pixel.desktop-icon" }
func (desktopIconProber) Kind() string { return "pixel" }
func (desktopIconProber) Desc() string {
	return "Finds icons on the desktop: compact clusters of colored pixels outside panels (coarse grid, then confirmed by sampling)."
}
func (desktopIconProber) Needs() []string { return nil }

func (p desktopIconProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	const step = 16
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	if gw < 2 || gh < 2 {
		return nil, nil
	}
	bg := desktopColor(px, scope)
	if s := scope.Space; s != nil {
		_ = s.ensureEvidence(ctx, obs, "desktop.panel", 0)
		_ = s.ensureEvidence(ctx, obs, CWindow, 0)
		_ = s.ensureEvidence(ctx, obs, "desktop.window-header", 0)
		_ = s.ensureEvidence(ctx, obs, "desktop.window-button", 0)
	}
	panels := obs.Evidence("desktop.panel")
	// The body of a window is also a region of one color with text lines;
	// what tells a menu from it is that no header sits on top of a menu
	// and no window buttons sit in its top-right corner.

	inPanel := func(r Rect) bool {
		for _, pn := range panels {
			if pn.Rect.Pad(4).Overlaps(r) {
				return true
			}
		}
		return false
	}
	grid := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			cell := Rect{X0: gx * step, Y0: gy * step, X1: (gx + 1) * step, Y1: (gy + 1) * step}
			if inPanel(cell) {
				continue
			}
			hits := 0
			for _, off := range [][2]int{{4, 4}, {12, 4}, {4, 12}, {12, 12}, {8, 8}} {
				if dist(px.At(min(obs.W-1, cell.X0+off[0]), min(obs.H-1, cell.Y0+off[1])), bg) > 48 {
					hits++
				}
			}
			grid[gy*gw+gx] = hits >= 2
		}
	}
	var out []*Evidence
	for _, c := range maskComponents(grid, gw, gh) {
		cells := c.Area
		if cells < 1 || cells > 40 {
			continue
		}
		r := Rect{X0: c.Rect.X0 * step, Y0: c.Rect.Y0 * step, X1: c.Rect.X1 * step, Y1: c.Rect.Y1 * step}
		if r.W() > 140 || r.H() > 140 || inPanel(r) {
			continue
		}
		// Confirm: a compact colored picture, not a thin line of text.
		var sat, n int
		colors := map[uint32]int{}
		for i := 0; i < 48; i++ {
			x, y := r.X0+px.RNG().Intn(r.W()), r.Y0+px.RNG().Intn(r.H())
			c := px.At(x, y)
			if dist(c, bg) <= 48 {
				continue
			}
			n++
			mx, mn := int(c.R), int(c.R)
			for _, v := range []int{int(c.G), int(c.B)} {
				mx = max(mx, v)
				mn = min(mn, v)
			}
			if mx-mn > 60 {
				sat++
			}
			colors[uint32(c.R>>5)<<6|uint32(c.G>>5)<<3|uint32(c.B>>5)]++
		}
		if n < 6 {
			continue
		}
		conf := 0.5
		if float64(sat)/float64(n) >= 0.15 {
			conf += 0.25
		}
		distinct := 0
		for _, k := range colors {
			if k >= max(2, n/10) {
				distinct++
			}
		}
		if distinct >= 2 {
			conf += 0.15
		}
		// An icon usually has its name right below it; the name belongs to it.
		if _, lines := px.TextLines(Rect{X0: r.X0 - 10, Y0: r.Y1 + 2, X1: r.X1 + 10, Y1: min(obs.H, r.Y1+26)}, 3); len(lines) >= 1 {
			conf += 0.1
			r.Y1 = lines[len(lines)-1].Rect.Y1
		}
		if conf < 0.6 {
			continue
		}
		out = append(out, &Evidence{ConceptID: "desktop.icon", ProberID: p.ID(), Conf: round(clamp(conf, 0, 0.95), 2), Rect: r, At: time.Now(),
			Details: map[string]any{"w": r.W(), "h": r.H(), "satShare": round(float64(sat)/float64(max(1, n)), 2), "colors": distinct, "shape": "rectangle", "shapeConf": 0.8, "contentRect": rectDetails(r)}})
		// Its name: text lines in the lower part of the cluster.
		lower := Rect{X0: max(0, r.X0-10), Y0: r.Y0 + r.H()*55/100, X1: r.X1 + 10, Y1: min(obs.H, r.Y1+4)}.Clamp(obs.W, obs.H)
		if _, lines := px.TextLines(lower, 3); len(lines) > 0 {
			name := lines[len(lines)-1].Rect
			out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: 0.75, Rect: name, At: time.Now(),
				Details: map[string]any{"role": "icon-name", "contentRect": rectDetails(name)}})
		}
	}
	return out, nil
}

// colorProber names the color of regions: the nearest color concept of the
// graph, by RGB distance.
type colorProber struct{}

func (colorProber) ID() string   { return "pixel.color" }
func (colorProber) Kind() string { return "pixel" }
func (colorProber) Desc() string {
	return "Names the dominant color of a region with the nearest color concept of the graph (by RGB distance)."
}
func (colorProber) Needs() []string {
	return []string{"background", "desktop.panel", "desktop.window", "desktop.window-header", "desktop.window-button", "desktop.menu", "desktop.button"}
}

func (p colorProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	s := scope.Space
	if s == nil || scope.Anchor == nil || scope.Rect.Area() == 0 {
		return nil, nil
	}
	type named struct {
		id   string
		rgb  rgb
		dist int
	}
	// The region's color: reported by the prober that found it, else sampled.
	region := px.RectEstimate(scope.Rect, 24, 24).Color
	if v, ok := parseHexColor(scope.Anchor.DetailString("color")); ok {
		region = v
	}
	best := named{dist: 1 << 30}
	for _, c := range s.graph.Concepts() {
		if c.Kind != KindColor || c.Attributes == nil {
			continue
		}
		hex, _ := c.Attributes["rgb"].(string)
		col, ok := parseHexColor(hex)
		if !ok {
			continue
		}
		if d := dist(region, col); d < best.dist {
			best = named{c.ID, col, d}
		}
	}
	if best.id == "" {
		return nil, nil
	}
	conf := clamp(1-float64(best.dist)/300, 0, 0.98)
	if conf < 0.5 {
		return nil, nil
	}
	return []*Evidence{{ConceptID: best.id, ProberID: p.ID(), Conf: round(conf, 2), Rect: scope.Rect, At: time.Now(),
		Details: map[string]any{"rgb": hexColor(best.rgb), "regionColor": hexColor(region), "distance": best.dist, "of": scope.Anchor.ConceptID}}}, nil
}

// frameProber finds windows as framed regions: a large area that differs
// from the desktop background (found by clustering a coarse grid against
// it) and holds structured content (text lines). A window is rarely one
// uniform color — it has a toolbar, a sidebar, a content area — so this
// finds windows the uniform-region pass cannot.
type frameProber struct{}

func (frameProber) ID() string   { return "pixel.frame" }
func (frameProber) Kind() string { return "pixel" }
func (frameProber) Desc() string {
	return "Finds windows as framed regions: a large area differing from the desktop background that holds text lines (toolbar, sidebar and content need not share a color)."
}
func (frameProber) Needs() []string { return nil }

func (p frameProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if s := scope.Space; s != nil {
		_ = s.ensureEvidence(ctx, obs, "desktop.panel", 0)
	}
	panels := obs.Evidence("desktop.panel")
	const step = 16
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	desktop := desktopColor(px, scope)
	grid := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			cell := Rect{X0: gx * step, Y0: gy * step, X1: (gx + 1) * step, Y1: (gy + 1) * step}
			skip := false
			for _, pn := range panels {
				if pn.Rect.Intersection(cell).Area()*10 >= cell.Area()*3 || pn.Rect.ContainsRect(cell) {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
			grid[gy*gw+gx] = !isBackground(px, scope, desktop, min(obs.W-1, gx*step+step/2), min(obs.H-1, gy*step+step/2))
		}
	}
	var out []*Evidence
	checked := 0
	for _, c := range maskComponents(grid, gw, gh) {
		r := Rect{X0: c.Rect.X0 * step, Y0: c.Rect.Y0 * step, X1: min(obs.W, c.Rect.X1*step), Y1: min(obs.H, c.Rect.Y1*step)}
		if r.W() < 200 || r.H() < 120 || r.Area() > obs.W*obs.H*99/100 {
			continue
		}
		// Mostly filled: a window is a solid area, not scattered icons. A
		// hollow frame (a black terminal on a black desktop shows only its
		// header and border lines) counts when its top and both sides are
		// visible; the bottom line may share the desktop's color.
		filled := float64(c.Area)*step*step >= float64(r.Area())*0.6
		hollow := false
		if !filled {
			side := func(x0, y0, x1, y1 int) float64 {
				hits, n := 0.0, 0.0
				for i := 0; i < 16; i++ {
					t := float64(i) / 15
					x := x0 + int(t*float64(x1-x0))
					y := y0 + int(t*float64(y1-y0))
					n++
					if !isBackground(px, scope, desktop, x, y) {
						hits++
					}
				}
				return hits / n
			}
			// The side lines sit within a grid step of the coarse edges.
			mid := r.Y0 + r.H()/2
			lineX := func(from, to int) int {
				for x := from; x != to; {
					if !isBackground(px, scope, desktop, x, mid) {
						return x
					}
					if from < to {
						x++
					} else {
						x--
					}
				}
				return -1
			}
			if lx, rx := lineX(r.X0, r.X0+step+1), lineX(r.X1-1, r.X1-step-2); lx >= 0 && rx >= 0 && rx-lx >= 200 {
				r.X0, r.X1 = max(0, lx-1), min(obs.W, rx+2)
			}
			if side(r.X0, r.Y0, r.X1-2, r.Y0) >= 0.7 && side(r.X0, r.Y0, r.X0, r.Y1-1) >= 0.7 && side(r.X1-2, r.Y0, r.X1-2, r.Y1-1) >= 0.7 {
				hollow = true
			}
		}
		if !filled && !hollow {
			continue
		}
		// The panel's bottom edge and shadow, joined with whatever sits under
		// it, must not pass for a hollow frame.
		underPanel := false
		for _, pn := range panels {
			if pn.Rect.W() >= obs.W/2 && pn.Rect.Y0 <= 4 && abs64(r.Y0-pn.Rect.Y1) <= 10 && !hollow {
				underPanel = true
			}
			if pn.Rect.W() >= obs.W/2 && pn.Rect.Y0 <= 4 && abs64(r.Y0-pn.Rect.Y1) <= 10 && hollow && r.W() >= obs.W*9/10 {
				underPanel = true
			}
		}
		if underPanel {
			continue
		}
		if checked >= 6 {
			break
		}
		checked++
		inner := Rect{X0: r.X0 + 6, Y0: r.Y0 + 6, X1: r.X1 - 6, Y1: r.Y1 - 6}
		_, lines := px.TextLines(inner, 3)
		if len(lines) < 2 && !hollow {
			continue
		}
		// Refine the frame: where the foreground ends on each side (a hollow
		// frame's body is background, so its coarse extent is kept).
		if !hollow {
			if refined := px.RefineForeground(inner.Pad(6), desktop, step); !refined.Empty() {
				r = refined
			}
		}
		if r.Y0 <= 2 && r.W() >= obs.W*6/10 {
			// Windows sit under the panel, not on top of the screen's edge.
			continue
		}
		out = append(out, &Evidence{ConceptID: "desktop.window", ProberID: p.ID(), Conf: 0.55, Rect: r, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.9, "source": "framed region", "hollow": hollow, "lines": len(lines), "color": hexColor(desktop)}})
	}
	// A window that fills the screen leaves no desktop to compare against:
	// the screen's dominant color is then the window's own. The whole area
	// below the panel is tried as one window when a header band sits at
	// its top (a band of another color than the body).
	biggest := 0
	for _, e := range out {
		biggest = max(biggest, e.Rect.Area())
	}
	if biggest < obs.W*obs.H/2 {
		top := 0
		for _, pn := range panels {
			if pn.Rect.Y0 <= 4 && pn.Rect.W() >= obs.W/2 && pn.Rect.Y1 > top && pn.Rect.Y1 < obs.H/4 {
				top = pn.Rect.Y1
			}
		}
		r := Rect{X0: 0, Y0: top, X1: obs.W, Y1: obs.H}
		band := px.RectEstimate(Rect{X0: obs.W / 4, Y0: r.Y0 + 2, X1: obs.W * 3 / 4, Y1: r.Y0 + 8}, 32, 24)
		body := px.RectEstimate(Rect{X0: obs.W / 4, Y0: r.Y0 + r.H()/2 - 8, X1: obs.W * 3 / 4, Y1: r.Y0 + r.H()/2 + 8}, 32, 24)
		corners := 0
		for _, c := range [][2]int{{obs.W / 10, obs.H - 12}, {obs.W / 2, obs.H - 12}, {obs.W - obs.W/10, obs.H - 12}} {
			if dist(px.At(c[0], c[1]), body.Color) < 40 {
				corners++
			}
		}
		if band.Share >= 0.6 && body.Share >= 0.5 && corners >= 2 && dist(band.Color, body.Color) > 30 {
			out = append(out, &Evidence{ConceptID: "desktop.window", ProberID: p.ID(), Conf: 0.7, Rect: r, At: time.Now(),
				Details: map[string]any{"shape": "rectangle", "shapeConf": 0.9, "source": "fills the screen", "hollow": false, "lines": 0, "color": hexColor(desktop), "maximized": true}})
		}
	}
	return out, nil
}

// buttonProber finds button-like clusters anywhere inside a window (a
// dialog without a header has its buttons in its body): compact groups of
// content that differ from the window's background. Which button is which
// (close, cancel…) is knowledge: a taught or learned pixel pattern matched
// on each candidate names it.
type buttonProber struct{}

func (buttonProber) ID() string   { return "pixel.buttons" }
func (buttonProber) Kind() string { return "pixel" }
func (buttonProber) Desc() string {
	return "Finds button-like clusters of content inside a window body (dialogs without a header keep their buttons there); pixel patterns name them."
}
func (buttonProber) Needs() []string { return []string{"desktop.window"} }

func (p buttonProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	r := scope.Rect.Clamp(obs.W, obs.H)
	if r.W() < 60 || r.H() < 40 {
		return nil, nil
	}
	// The header's buttons are found by the header probers.
	top := r.Y0
	for _, h := range obs.Evidence("desktop.window-header") {
		if h.Rect.Y0 >= r.Y0-4 && h.Rect.Y1 <= r.Y0+60 && h.Rect.Overlaps(r) {
			top = max(top, h.Rect.Y1)
		}
	}
	body := Rect{X0: r.X0 + 4, Y0: top + 4, X1: r.X1 - 4, Y1: r.Y1 - 4}
	if body.W() < 40 || body.H() < 24 {
		return nil, nil
	}
	bg := px.RectEstimate(body, 48, 24).Color
	const step = 8
	gw, gh := (body.W()+step-1)/step, (body.H()+step-1)/step
	grid := make([]bool, gw*gh)
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			x := min(body.X1-1, body.X0+gx*step+step/2)
			y := min(body.Y1-1, body.Y0+gy*step+step/2)
			grid[gy*gw+gx] = dist(px.At(x, y), bg) > 40
		}
	}
	var out []*Evidence
	for _, c := range maskComponents(grid, gw, gh) {
		if c.Area < 3 {
			continue
		}
		b := Rect{X0: body.X0 + c.Rect.X0*step - 4, Y0: body.Y0 + c.Rect.Y0*step - 4, X1: body.X0 + c.Rect.X1*step + 4, Y1: body.Y0 + c.Rect.Y1*step + 4}.Clamp(obs.W, obs.H)
		w, h := b.W(), b.H()
		// A button: compact, wider than tall or square, not a full line of text.
		if w < 16 || w > 260 || h < 12 || h > 90 || w > body.W()*70/100 {
			continue
		}
		if float64(c.Area)*step*step < float64(max(1, (c.Rect.W())*(c.Rect.H())))*0.45 {
			continue
		}
		out = append(out, &Evidence{ConceptID: "desktop.window-button", ProberID: p.ID(), Conf: 0.5, Rect: b, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.8, "contentRect": rectDetails(b), "bodyColor": hexColor(bg), "panelColor": hexColor(bg)}})
	}
	return out, nil
}

// envProber names the desktop environment from the X11 window classes of
// the session: an environment probing (like asking the disk's size), not a
// pixel pattern — the panels and the window manager of each environment
// are known programs.
type envProber struct{}

func (envProber) ID() string   { return "x11.env" }
func (envProber) Kind() string { return "env" }
func (envProber) Desc() string {
	return "Names the desktop environment from the programs that draw the session (X11 window classes)."
}
func (envProber) Needs() []string { return nil }

// lockerClasses are the window classes of the programs that lock a screen.
var lockerClasses = []string{"kscreenlock", "light-locker", "xscreensaver", "gnome-screensaver", "loginwindow", "xsecurelock", "i3lock", "swaylock", "betterlockscreen"}

var envClasses = map[string][]string{
	"xfce":     {"xfce4-panel", "xfwm4", "xfce4-session", "xfdesktop", "xfce4-appfinder", "whiskermenu"},
	"kde":      {"plasmashell", "kwin", "krunner", "plasma"},
	"gnome":    {"gnome-shell", "mutter", "gnome-terminal"},
	"mate":     {"mate-panel", "marco", "mate-session"},
	"cinnamon": {"cinnamon", "nemo"},
}

func (p envProber) Probe(ctx context.Context, obs *Observation, _ *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Space == nil || obs.Windows == "" {
		return nil, nil
	}
	var snap struct {
		Windows []struct {
			Class    string `json:"class"`
			Instance string `json:"instance"`
		} `json:"windows"`
	}
	if err := json.Unmarshal([]byte(obs.Windows), &snap); err != nil {
		return nil, nil
	}
	// The locker is a known program too: whatever the lock screen looks
	// like (a password field, a clock, a blank), its window names it.
	if scope.ConceptID == "de.lock-screen" {
		n := 0
		for _, w := range snap.Windows {
			c := strings.ToLower(w.Class + " " + w.Instance)
			for _, cl := range lockerClasses {
				if strings.Contains(c, cl) {
					n += len(cl)
				}
			}
		}
		if n > 0 {
			return []*Evidence{{ConceptID: "de.lock-screen", ProberID: p.ID(), Conf: 0.95, Rect: Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}, At: time.Now(),
				Details: map[string]any{"static": true, "area": true, "program": n, "shape": "rectangle", "shapeConf": 0.9}}}, nil
		}
		return nil, nil
	}
	hits := map[string]int{}
	for _, w := range snap.Windows {
		c := strings.ToLower(w.Class + " " + w.Instance)
		for env, classes := range envClasses {
			for _, cl := range classes {
				if strings.Contains(c, cl) {
					hits[env] += len(cl)
				}
			}
		}
	}
	best, bestN := "", 0
	for env, n := range hits {
		if n > bestN {
			best, bestN = env, n
		}
	}
	if best != "" && scope.Space != nil {
		scope.Space.graph.SetDE(best) // the context of every edge tagged with "de"
		scope.Space.Memory().SetFact("env.de", best, best, 0.95, "probe", 0)
	}
	if best == "" || scope.ConceptID != best {
		return nil, nil
	}
	screen := Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}
	return []*Evidence{{ConceptID: best, ProberID: p.ID(), Conf: 0.95, Rect: screen, At: time.Now(),
		Details: map[string]any{"static": true, "windows": len(snap.Windows), "hits": bestN, "env": best}}}, nil
}

// backgroundProber proposes the background inside each menu and window: the
// surface its content is drawn on.
type backgroundProber struct{}

func (backgroundProber) ID() string   { return "pixel.background" }
func (backgroundProber) Kind() string { return "pixel" }
func (backgroundProber) Desc() string {
	return "The background: the screen itself, and the surface inside each menu and window; its color is sampled."
}
func (backgroundProber) Needs() []string { return []string{CMenu, CWindow, "desktop.dialog"} }

func (p backgroundProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Anchor == nil {
		return nil, nil
	}
	inner := scope.Anchor.Rect.Clamp(obs.W, obs.H)
	if inner.W() > 16 && inner.H() > 16 {
		inner = Rect{X0: inner.X0 + 6, Y0: inner.Y0 + 6, X1: inner.X1 - 6, Y1: inner.Y1 - 6}
	} else {
		inner = Rect{X0: inner.X0 + 1, Y0: inner.Y0 + 1, X1: inner.X1 - 1, Y1: inner.Y1 - 1}
	}
	if inner.Area() <= 0 {
		return nil, nil
	}
	est := px.RectEstimate(inner, 24, 24)
	return []*Evidence{{ConceptID: "background", ProberID: p.ID(), Conf: 0.8, Rect: inner, At: time.Now(),
		Details: map[string]any{"static": true, "area": true, "of": scope.Anchor.ConceptID, "color": hexColor(est.Color), "colorShare": round(est.Share, 2)}}}, nil
}

// screenProber proposes the desktop's background: the screen itself, what
// everything else is drawn on (menus and windows have their own).
type screenProber struct{}

func (screenProber) ID() string   { return "pixel.screen" }
func (screenProber) Kind() string { return "pixel" }
func (screenProber) Desc() string {
	return "The background of the desktop: the screen itself; its color is sampled sparsely."
}
func (screenProber) Needs() []string { return nil }

func (p screenProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	screen := Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}
	est := px.RectEstimate(screen, 96, 24)
	image := false
	if est.Share < 0.3 {
		// Not one color but an image (a wallpaper): the desktop is what
		// looks like the desktop image remembered at each place. Its size
		// is the screen's: nothing on the desktop is larger than it.
		if scope.Space == nil {
			return nil, nil
		}
		if !scope.Space.AnyBackgroundKnown() {
			return nil, nil
		}
		hits, n := 0, 0
		for gy := 0; gy < 12; gy++ {
			for gx := 0; gx < 16; gx++ {
				n++
				if isBackground(px, scope, est.Color, (2*gx+1)*obs.W/32, (2*gy+1)*obs.H/24) {
					hits++
				}
			}
		}
		est.Share = float64(hits) / float64(n)
		if est.Share < 0.5 {
			return nil, nil
		}
		image = true
	}
	return []*Evidence{{ConceptID: "background", ProberID: p.ID(), Conf: round(clamp(0.5+est.Share/2, 0, 0.98), 2), Rect: screen, At: time.Now(),
		Details: map[string]any{"static": true, "area": true, "screen": true, "color": hexColor(est.Color), "colorShare": round(est.Share, 2), "image": image, "shape": "rectangle", "shapeConf": 0.9}}}, nil
}

// colorRegions returns the surfaces of one color a region is made of:
// its cells (sampled on a grid) grouped by color, and the bounding box of
// each connected group (a menu opened over a window is one such surface).
func colorRegions(px *Pixels, r Rect, step int) []Rect {
	type cluster struct {
		color rgb
		cells [][2]int // gx, gy
	}
	var clusters []*cluster
	gw := (r.W() + step - 1) / step
	for y := r.Y0 + step/2; y < r.Y1; y += step {
		for x := r.X0 + step/2; x < r.X1; x += step {
			c := px.At(x, y)
			found := (*cluster)(nil)
			for _, cl := range clusters {
				if dist(cl.color, c) < 40 {
					found = cl
					break
				}
			}
			if found == nil {
				if len(clusters) >= 12 {
					continue
				}
				found = &cluster{color: c}
				clusters = append(clusters, found)
			}
			found.cells = append(found.cells, [2]int{(x - r.X0) / step, (y - r.Y0) / step})
		}
	}
	sort.Slice(clusters, func(i, j int) bool { return len(clusters[i].cells) > len(clusters[j].cells) })
	var out []Rect
	for i, cl := range clusters {
		if i >= 5 || len(cl.cells) < 60 {
			break
		}
		gh := (r.H() + step - 1) / step
		mask := make([]bool, gw*gh)
		for _, c := range cl.cells {
			mask[c[1]*gw+c[0]] = true
		}
		// The largest connected surface of this color.
		var best component
		for _, c := range maskComponents(mask, gw, gh) {
			if c.Area > best.Area {
				best = c
			}
		}
		if best.Area < 40 {
			continue
		}
		box := Rect{X0: max(r.X0, r.X0+best.Rect.X0*step-step/2), Y0: max(r.Y0, r.Y0+best.Rect.Y0*step-step/2),
			X1: min(r.X1, r.X0+best.Rect.X1*step+step/2), Y1: min(r.Y1, r.Y0+best.Rect.Y1*step+step/2)}
		if box.W() < 60 || box.H() < 40 {
			continue
		}
		out = append(out, box)
	}
	return out
}

// coverProber finds what covers the desktop with the simplest of means: a
// sparse grid of samples, those unlike the desktop's remembered color, and
// their bounding boxes. Something that covers a large part of a Linux
// desktop is very likely a window — whatever finer, more particular
// window probers say — so this proposes it as one.
type coverProber struct{}

func (coverProber) ID() string   { return "pixel.cover" }
func (coverProber) Kind() string { return "pixel" }
func (coverProber) Desc() string {
	return "What covers the desktop: a sparse grid of samples unlike the desktop's remembered color, in large patches — most likely windows."
}
func (coverProber) Needs() []string { return nil }

func (p coverProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	bg, known := rgb{}, false
	if scope.Space != nil {
		bg, known = scope.Space.DesktopColor()
		_ = scope.Space.ensureEvidence(ctx, obs, "desktop.panel", 0)
	}
	if !known {
		if scope.Space != nil && scope.Space.AnyBackgroundKnown() {
			// Per-cell remembered wallpaper is the most accurate background model.
			known = true
		} else if cbg, ok := cornerDesktopColor(px, obs); ok {
			// Screen corners/edges (outside panels) reliably reveal a solid
			// desktop color even when a large window covers >50% of the screen.
			bg = cbg
			known = true
		} else if est := px.RectEstimate(Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}, 64, 24); est.Share >= 0.45 {
			bg = est.Color
			known = true
		} else {
			return nil, nil
		}
	}
	desktop := bg
	if !known || desktop == (rgb{}) {
		desktop = desktopColor(px, scope)
	} else if scope.Space != nil {
		if d, ok := scope.Space.DesktopColor(); ok {
			desktop = d
		}
	}
	const step = 32
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	grid := make([]bool, gw*gh)
	covered := 0
	for gy := 0; gy < gh; gy++ {
		for gx := 0; gx < gw; gx++ {
			if !isBackground(px, scope, desktop, min(obs.W-1, gx*step+step/2), min(obs.H-1, gy*step+step/2)) {
				grid[gy*gw+gx] = true
				covered++
			}
		}
	}
	if covered < 6 {
		return nil, nil
	}
	var out []*Evidence
	for _, c := range maskComponents(grid, gw, gh) {
		r := Rect{X0: max(0, c.Rect.X0*step-8), Y0: max(0, c.Rect.Y0*step-8), X1: min(obs.W, c.Rect.X1*step+8), Y1: min(obs.H, c.Rect.Y1*step+8)}
		if r.W() < 120 || r.H() < 80 || c.Area < 6 {
			continue
		}
		// Tighten to the thing itself: the coarse grid overshoots by up to a
		// cell; rows and columns that are desktop are trimmed.
		rowBG := func(y int) bool {
			hits := 0
			for i := 0; i < 12; i++ {
				if isBackground(px, scope, desktop, r.X0+(2*i+1)*r.W()/24, y) {
					hits++
				}
			}
			return hits >= 10
		}
		colBG := func(x int) bool {
			hits := 0
			for i := 0; i < 12; i++ {
				if isBackground(px, scope, desktop, x, r.Y0+(2*i+1)*r.H()/24) {
					hits++
				}
			}
			return hits >= 10
		}
		for r.H() > 40 && rowBG(r.Y0) {
			r.Y0++
		}
		for r.H() > 40 && rowBG(r.Y1-1) {
			r.Y1--
		}
		for r.W() > 60 && colBG(r.X0) {
			r.X0++
		}
		for r.W() > 60 && colBG(r.X1-1) {
			r.X1--
		}
		density := float64(c.Area) / float64(max(1, (c.Rect.X1-c.Rect.X0)*(c.Rect.Y1-c.Rect.Y0)))
		// Panels and docks are strips at the screen's edges, not windows —
		// nor is the band of desktop just under a panel that differs from
		// the remembered color.
		if r.H() <= 80 || r.W() <= 120 {
			continue
		}
		if r.Y0 <= 2 && r.H() < obs.H/4 && r.W() >= obs.W*6/10 {
			continue
		}
		strip := false
		for _, pn := range obs.Evidence("desktop.panel") {
			if pn.Rect.Intersection(r).Area()*10 >= r.Area()*6 {
				strip = true
				break
			}
		}
		if strip {
			continue
		}
		conf := clamp(0.6+0.3*density, 0, 0.92)
		out = append(out, &Evidence{ConceptID: CWindow, ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"static": true, "source": "covers the desktop", "cells": c.Area, "density": round(density, 2), "shape": "rectangle", "shapeConf": 0.7, "color": hexColor(bg)}})
	}
	return out, nil
}

// cornerDesktopColor samples pixels near the 4 corners of the screen (inset
// past typical top/bottom panels) and returns the consensus color when at
// least 2 corners agree. This recovers the desktop background even when a
// large window covers >50% of the screen on the first frame.
func cornerDesktopColor(px *Pixels, obs *Observation) (rgb, bool) {
	if obs.W < 100 || obs.H < 100 {
		return rgb{}, false
	}
	topY := 60
	botY := obs.H - 60
	pts := [][2]int{
		{20, topY}, {obs.W - 21, topY},
		{20, botY}, {obs.W - 21, botY},
		{20, obs.H / 2}, {obs.W - 21, obs.H / 2},
	}
	samples := make([]rgb, 0, len(pts))
	for _, pt := range pts {
		samples = append(samples, px.At(pt[0], pt[1]))
	}
	best, bestN := rgb{}, 0
	for _, a := range samples {
		n := 0
		for _, b := range samples {
			if similar(a, b, 24) {
				n++
			}
		}
		if n > bestN {
			best, bestN = a, n
		}
	}
	return best, bestN >= 2
}

// deltaWindowProber detects newly appeared windows directly from sparse pixel
// changes between the previous frame (or pre-action DiffRef) and the current
// frame: a large, dense rectangular cluster of changed pixels after an action
// is almost certainly a newly opened window, regardless of wallpaper or theme.
type deltaWindowProber struct{}

func (deltaWindowProber) ID() string   { return "pixel.delta-window" }
func (deltaWindowProber) Kind() string { return "dynamic" }
func (deltaWindowProber) Desc() string {
	return "Finds newly appeared windows as dense rectangular clusters of pixels that changed since the previous frame (works on any wallpaper or theme)."
}
func (deltaWindowProber) Needs() []string { return nil }

func (p deltaWindowProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	ref := obs.DiffRef
	if ref == nil {
		ref = obs.Prev()
	}
	if ref == nil || ref.W != obs.W || ref.H != obs.H {
		return nil, nil
	}
	refPx := &Pixels{obs: ref, prober: p.ID()}
	const step = 32
	gw, gh := (obs.W+step-1)/step, (obs.H+step-1)/step
	grid := make([]bool, gw*gh)
	changed := 0
	for gy := 0; gy < gh; gy++ {
		y := min(obs.H-1, gy*step+step/2)
		for gx := 0; gx < gw; gx++ {
			x := min(obs.W-1, gx*step+step/2)
			if dist(px.At(x, y), refPx.At(x, y)) > 26 {
				grid[gy*gw+gx] = true
				changed++
			}
		}
	}
	if changed < 6 {
		return nil, nil
	}
	var out []*Evidence
	for _, c := range maskComponents(grid, gw, gh) {
		r := Rect{X0: max(0, c.Rect.X0*step), Y0: max(0, c.Rect.Y0*step), X1: min(obs.W, c.Rect.X1*step), Y1: min(obs.H, c.Rect.Y1*step)}
		if r.W() < 120 || r.H() < 80 || c.Area < 6 {
			continue
		}
		density := float64(c.Area) / float64(max(1, (c.Rect.X1-c.Rect.X0)*(c.Rect.Y1-c.Rect.Y0)))
		if density < 0.45 {
			continue
		}
		// Skip thin full-width panel strips.
		if (r.Y0 <= 4 || r.Y1 >= obs.H-4) && r.H() < obs.H/6 && r.W() >= obs.W*6/10 {
			continue
		}
		conf := clamp(0.68+0.25*density, 0.68, 0.94)
		out = append(out, &Evidence{
			ConceptID: CWindow, ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"source": "delta cluster", "cells": c.Area, "density": round(density, 2), "shape": "rectangle", "shapeConf": 0.8},
		})
	}
	return out, nil
}

// lockScreenProber recognizes a lock screen from pixels alone: the panel and
// every window are gone (no desktop is shown), nothing is a menu, and a
// password field or a large text sits in the middle of the screen.
type lockScreenProber struct{}

func (lockScreenProber) ID() string   { return "pixel.lock-screen" }
func (lockScreenProber) Kind() string { return "pixel" }
func (lockScreenProber) Desc() string {
	return "A lock screen: no panel, no window, no menu — one surface over the whole screen with a password field or a large text in its middle."
}

// Only the panel is probed for it: the lock screen hides the panel, and the
// panel prober is cheap. Windows and menus, when other concepts looked for
// them, rule it out — a dense search for them would cost most of the frame.
func (lockScreenProber) Needs() []string { return []string{"desktop.panel"} }

func (p lockScreenProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	// An unlocked desktop has a panel; a lock screen hides the panel. Small
	// centered greeter/password boxes may look like a dialog, so only a panel
	// or a menu rules out the lock screen here.
	for _, cid := range []string{"desktop.panel", CMenu} {
		if len(obs.Evidence(cid)) > 0 {
			return nil, nil
		}
	}
	screen := Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}
	field := false
	for _, f := range obs.Evidence("desktop.text-field") {
		cx, cy := float64(f.Rect.X0+f.Rect.W()/2)/float64(obs.W), float64(f.Rect.Y0+f.Rect.H()/2)/float64(obs.H)
		if cx > 0.2 && cx < 0.8 && cy > 0.15 && cy < 0.9 {
			field = true
			break
		}
	}
	// The surface: one color, or a blurred image — a few samples far apart
	// differ little from the screen's dominant color.
	est := px.RectEstimate(screen, 64, 40)
	conf := 0.55
	if field {
		conf = 0.85
	} else if est.Share >= 0.55 {
		conf = 0.72
	}
	return []*Evidence{{ConceptID: "de.lock-screen", ProberID: p.ID(), Conf: conf, Rect: screen, At: time.Now(),
		Details: map[string]any{"static": true, "area": true, "field": field, "color": hexColor(est.Color), "colorShare": round(est.Share, 2), "shape": "rectangle", "shapeConf": 0.9}}}, nil
}

// launcherProber finds the applications button by its place: the panel's
// first item. On most Linux desktops the button that opens the applications
// menu is the leftmost thing in the panel, whatever its icon looks like
// (Plasma's launcher, Xfce's whisker menu, MATE's menu) — the probability
// of that is the "left end" relation, which each environment states.
type launcherProber struct{}

func (launcherProber) ID() string   { return "pixel.panel-end" }
func (launcherProber) Kind() string { return "pixel" }
func (launcherProber) Desc() string {
	return "The applications button as the panel's first item: the leftmost button in a full-width panel, by its place, whatever its icon."
}

// The panel's items are read here directly (ensureProber): asking for the
// concept "panel button" would fan out to every kind of button, windows
// included, and cost most of the frame.
func (launcherProber) Needs() []string { return []string{"desktop.panel"} }

func (p launcherProber) Probe(ctx context.Context, obs *Observation, _ *Pixels, scope Scope) ([]*Evidence, error) {
	if scope.Space != nil {
		if err := scope.Space.ensureProber(ctx, obs, "pixel.panel-items", "desktop.panel-button", "desktop.panel"); err != nil && ctx.Err() != nil {
			return nil, err
		}
	}
	pb := 0.8
	if scope.Space != nil {
		for _, e := range scope.Space.graph.Out(CApplicationsButton, RelLocated) {
			if e.To == "rel.left-end" && scope.Space.EdgeProb(e) > pb {
				pb = scope.Space.EdgeProb(e)
			}
		}
	}
	var out []*Evidence
	for _, pn := range obs.Evidence("desktop.panel") {
		if pn.DetailBool("partial") || pn.Rect.W() < obs.W/2 {
			continue // a dock's first icon is some program, not the menu
		}
		var first *Evidence
		for _, b := range obs.Evidence("desktop.panel-button") {
			// Inside the panel, and a real item: a corner or a border of the
			// panel itself is a sliver without content.
			if b.Rect.Y0 < pn.Rect.Y0 || b.Rect.Y1 > pn.Rect.Y1 || b.Rect.W() < 16 || b.DetailFloat("contentW") < 10 ||
				!pn.Rect.ContainsRect(Rect{X0: b.Rect.X0, Y0: pn.Rect.Y0 + 1, X1: b.Rect.X1, Y1: pn.Rect.Y0 + 2}) {
				continue
			}
			if first == nil || b.Rect.X0 < first.Rect.X0 {
				first = b
			}
		}
		if first == nil || float64(first.Rect.X0-pn.Rect.X0)/float64(pn.Rect.W()) > 0.08 {
			continue
		}
		out = append(out, &Evidence{ConceptID: CApplicationsButton, ProberID: p.ID(), Conf: round(clamp(0.3+0.55*pb, 0, 0.9), 2), Rect: first.Rect, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.6, "byPlace": true, "edge": pn.DetailString("edge"),
				"posLeft": round(float64(first.Rect.X0-pn.Rect.X0)/float64(pn.Rect.W()), 3), "contentRect": first.Details["contentRect"]}})
	}
	return out, nil
}

// workingAreaProber proposes a file manager's working area: the part of its
// window where the files are shown — below the toolbar, right of the sidebar,
// above the status bar. A right-click on its empty part opens the context
// menu, so the evidence sits where a folder is usually empty: the lower right.
type workingAreaProber struct{}

func (workingAreaProber) ID() string   { return "pixel.working-area" }
func (workingAreaProber) Kind() string { return "pixel" }
func (workingAreaProber) Desc() string {
	return "The file manager's working area (below its toolbar, right of its sidebar): where a right-click opens the context menu."
}
func (workingAreaProber) Needs() []string { return []string{"desktop.file-manager"} }

func (p workingAreaProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	var windows []*Evidence
	windows = append(windows, obs.Evidence("desktop.file-manager")...)
	// If the file manager window has not been prototype-matched yet (e.g. just
	// opened in a prior clause), fall back to the largest window on screen when
	// working memory knows a file manager was opened.
	if len(windows) == 0 && scope.Space != nil {
		if f, ok := scope.Space.Memory().GetFact("last.opened"); ok && f.ConceptID == "desktop.file-manager" {
			_ = scope.Space.ensureEvidence(ctx, obs, CWindow, 0)
			var largest *Evidence
			for _, w := range obs.Evidence(CWindow) {
				if largest == nil || w.Rect.Area() > largest.Rect.Area() {
					largest = w
				}
			}
			if largest != nil {
				windows = append(windows, largest)
			}
		}
	}
	var out []*Evidence
	for _, w := range windows {
		r := w.Rect.Clamp(obs.W, obs.H)
		if r.W() < 240 || r.H() < 160 {
			continue
		}
		// Skip typical left places sidebar (~22% width), top header+toolbar (~90px),
		// and bottom status bar (~30px).
		leftInset := max(8, min(220, r.W()*22/100))
		area := Rect{X0: r.X0 + leftInset, Y0: r.Y0 + 90, X1: r.X1 - 8, Y1: r.Y1 - 30}.Clamp(obs.W, obs.H)
		if area.W() < 120 || area.H() < 80 {
			area = Rect{X0: r.X0 + 8, Y0: r.Y0 + 90, X1: r.X1 - 8, Y1: r.Y1 - 30}.Clamp(obs.W, obs.H)
		}
		if area.W() < 100 || area.H() < 60 {
			continue
		}
		// Probe a sparse 6x4 grid to find the most uniform (empty) quadrant in
		// the working area so right-clicking never lands on a file icon/caption.
		empty := Rect{X0: area.X0 + area.W()/2, Y0: area.Y0 + area.H()/2, X1: area.X1, Y1: area.Y1}
		if px != nil {
			bg := px.At(area.X1-12, area.Y1-12)
			bestUniform := -1
			cols, rows := 4, 3
			cw, ch := area.W()/cols, area.H()/rows
			for gy := rows - 1; gy >= 0; gy-- {
				for gx := cols - 1; gx >= 0; gx-- {
					cell := Rect{X0: area.X0 + gx*cw, Y0: area.Y0 + gy*ch, X1: area.X0 + (gx+1)*cw, Y1: area.Y0 + (gy+1)*ch}
					cx, cy := cell.Center()
					same := 0
					for _, pt := range [][2]int{{cx, cy}, {cell.X0 + cw/4, cy}, {cell.X1 - cw/4, cy}, {cx, cell.Y0 + ch/4}, {cx, cell.Y1 - ch/4}} {
						if similar(px.At(pt[0], pt[1]), bg, 18) {
							same++
						}
					}
					if same > bestUniform {
						bestUniform = same
						empty = cell
					}
				}
			}
		}
		out = append(out, &Evidence{ConceptID: "fm.working-area", ProberID: p.ID(), Conf: 0.78, Rect: area, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.8, "of": w.ID, "clickRect": rectDetails(empty)}})
	}
	return out, nil
}

// panelClockProber locates the clock widget on a desktop panel: on KDE Plasma,
// Xfce, MATE and Cinnamon it sits at the right end of the panel; on GNOME at
// the horizontal center of the top bar.
type panelClockProber struct{}

func (panelClockProber) ID() string   { return "pixel.panel-clock" }
func (panelClockProber) Kind() string { return "pixel" }
func (panelClockProber) Desc() string {
	return "Finds the clock applet on the desktop panel (rightmost panel item on KDE/Xfce/MATE, centered on GNOME)."
}
func (panelClockProber) Needs() []string { return []string{"desktop.panel"} }

func (p panelClockProber) Probe(ctx context.Context, obs *Observation, _ *Pixels, scope Scope) ([]*Evidence, error) {
	panels := obs.Evidence("desktop.panel")
	if len(panels) == 0 {
		return nil, nil
	}
	de := ""
	if scope.Space != nil {
		de = strings.ToLower(scope.Space.graph.DE())
	}
	items := obs.Evidence("desktop.panel-item")
	var out []*Evidence
	for _, pn := range panels {
		pr := pn.Rect.Clamp(obs.W, obs.H)
		if pr.W() < 200 || pr.H() < 16 {
			continue
		}
		var best Rect
		if de == "gnome" {
			mid := pr.X0 + pr.W()/2
			bestDist := pr.W()
			for _, it := range items {
				if !pr.Pad(4).Overlaps(it.Rect) {
					continue
				}
				cx, _ := it.Rect.Center()
				if d := abs64(cx - mid); d < bestDist {
					bestDist = d
					best = it.Rect
				}
			}
			if best.Empty() {
				best = Rect{X0: mid - 60, Y0: pr.Y0, X1: mid + 60, Y1: pr.Y1}.Clamp(obs.W, obs.H)
			}
		} else {
			// Rightmost panel item (KDE Plasma / Xfce / MATE / Cinnamon).
			for _, it := range items {
				if !pr.Pad(4).Overlaps(it.Rect) {
					continue
				}
				if it.Rect.X0 >= pr.X0+pr.W()*65/100 && (best.Empty() || it.Rect.X1 > best.X1) {
					best = it.Rect
				}
			}
			if best.Empty() {
				// Fallback to the right corner of the panel where clocks live.
				w := min(110, max(56, pr.W()/16))
				best = Rect{X0: pr.X1 - w - 6, Y0: pr.Y0, X1: pr.X1 - 4, Y1: pr.Y1}.Clamp(obs.W, obs.H)
			}
		}
		if !best.Empty() {
			out = append(out, &Evidence{
				ConceptID: "de.panel-clock", ProberID: p.ID(), Conf: 0.8, Rect: best, At: time.Now(),
				Details: map[string]any{"shape": "rectangle", "shapeConf": 0.85, "static": true, "panel": pn.ID},
			})
		}
	}
	return out, nil
}
