package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"useless-agent/internal/ocr"
)

// registerProbers installs the built-in probers.
func registerProbers(s *Space) {
	r := s.registry
	r.Register(&regionsProber{})
	r.Register(&panelProber{})
	r.Register(&panelItemsProber{})
	r.Register(&iconProber{})
	r.Register(&ocrProber{s: s})
	r.Register(&cursorProber{})
	r.Register(&x11Prober{})
	r.Register(&menuProber{})
}

func hexColor(c rgb) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func round(v float64, digits float64) float64 {
	p := 1.0
	for i := 0; i < int(digits); i++ {
		p *= 10
	}
	return float64(int64(v*p+0.5)) / p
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

// regionsProber finds connected regions of similar color and classifies
// their geometric form.
type regionsProber struct{}

func (regionsProber) ID() string   { return "pixel.regions" }
func (regionsProber) Kind() string { return "pixel" }
func (regionsProber) Desc() string {
	return "Connected regions of similar color; classifies their geometric form (rectangle, square, ring) and finds large uniform areas."
}
func (regionsProber) Needs() []string { return nil }

func (p regionsProber) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	comps := append([]component(nil), obs.Components()...)
	sort.Slice(comps, func(i, j int) bool { return comps[i].Area > comps[j].Area })
	var out []*Evidence
	now := time.Now()
	n := 0
	for _, c := range comps {
		if c.Area < 150 || n >= 160 {
			continue
		}
		r := scaled(c.Rect, 2, obs.W, obs.H)
		if r.W() < 10 || r.H() < 8 {
			continue
		}
		n++
		fill := c.Fill()
		aspect := r.Aspect()
		color := hexColor(c.Mean())
		switch {
		case fill >= 0.88:
			conf := clamp(0.5+fill/2, 0, 0.98)
			out = append(out, &Evidence{ConceptID: "geo.rectangle", ProberID: p.ID(), Conf: conf, Rect: r, At: now,
				Details: map[string]any{"shape": "rectangle", "shapeConf": round(conf, 2), "fill": round(fill, 3), "aspect": round(aspect, 2), "color": color, "w": r.W(), "h": r.H()}})
			if aspect >= 0.8 && aspect <= 1.25 {
				out = append(out, &Evidence{ConceptID: "geo.square", ProberID: p.ID(), Conf: round(conf*0.95, 2), Rect: r, At: now,
					Details: map[string]any{"shape": "square", "shapeConf": round(conf*0.95, 2), "fill": round(fill, 3), "aspect": round(aspect, 2), "color": color, "w": r.W(), "h": r.H()}})
			}
			if r.W() >= 240 && r.H() >= 150 {
				// Pixels alone can only suggest a window; X11 evidence decides.
				out = append(out, &Evidence{ConceptID: "desktop.window", ProberID: p.ID(), Conf: 0.3, Rect: r, At: now,
					Details: map[string]any{"shape": "rectangle", "shapeConf": 0.9, "fill": round(fill, 3), "color": color, "w": r.W(), "h": r.H(), "source": "uniform region"}})
			}
			if (r.Y1 >= obs.H-1 || r.Y0 <= 0) && r.W() >= 80 && r.W() <= obs.W*6/10 && r.H() >= 16 && r.H() <= 160 {
				// A dock: a short framed strip at the top or bottom edge.
				out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: round(0.35+0.4*fill, 2), Rect: r, At: now,
					Details: map[string]any{"shape": "rectangle", "shapeConf": round(0.5+fill/2, 2), "fill": round(fill, 3), "color": color, "edge": "framed-strip", "w": r.W(), "h": r.H()}})
			}
		case fill >= 0.55 && fill < 0.88 && aspect >= 0.6 && aspect <= 1.7 && r.W() >= 20 && r.H() >= 20:
			out = append(out, &Evidence{ConceptID: "geo.ring", ProberID: p.ID(), Conf: round(0.3+(fill-0.55)*1.5, 2), Rect: r, At: now,
				Details: map[string]any{"shape": "ring", "shapeConf": round(0.3+(fill-0.55)*1.5, 2), "fill": round(fill, 3), "aspect": round(aspect, 2), "color": color, "w": r.W(), "h": r.H()}})
		}
	}
	return out, nil
}

// panelProber detects full-width panel strips along the top and bottom edges
// of the screen: rows of one dominant color that end at a color transition.
type panelProber struct{}

func (panelProber) ID() string   { return "pixel.panel" }
func (panelProber) Kind() string { return "pixel" }
func (panelProber) Desc() string {
	return "Walks inward from the top and bottom screen edges while rows keep one dominant color; a strip that ends at a color transition is a panel."
}
func (panelProber) Needs() []string { return nil }

func (p panelProber) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	var out []*Evidence
	for _, edge := range []struct {
		y0, step int
		name     string
	}{{0, 1, "top"}, {obs.H - 1, -1, "bottom"}} {
		bg, share0 := rowMode(obs.Pix, obs.W, obs.H, edge.y0, 20)
		if share0 < 0.5 {
			continue
		}
		height, ended := 0, false
		for i := 0; i < 160; i++ {
			y := edge.y0 + edge.step*i
			if y < 0 || y >= obs.H {
				break
			}
			share := rowShare(obs.Pix, obs.W, obs.H, y, bg, 24)
			if share >= 0.55 {
				height++
				continue
			}
			// A single uniform border row belongs to the panel.
			m, ms := rowMode(obs.Pix, obs.W, obs.H, y, 20)
			next := 1.0
			if ny := y + edge.step; ny >= 0 && ny < obs.H {
				next = rowShare(obs.Pix, obs.W, obs.H, ny, bg, 24)
			}
			if height > 0 && ms >= 0.7 && !similar(m, bg, 30) && next < 0.2 {
				height++
			}
			ended = true
			break
		}
		if !ended || height < 14 || height >= 160 {
			continue
		}
		rect := Rect{X0: 0, Y0: 0, X1: obs.W, Y1: height}
		if edge.step < 0 {
			rect = Rect{X0: 0, Y0: obs.H - height, X1: obs.W, Y1: obs.H}
		}
		share := rowShare(obs.Pix, obs.W, obs.H, rect.Y0+rect.H()/2, bg, 24)
		conf := clamp(0.4+share*0.6, 0, 0.98)
		out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: round(conf, 2), Rect: rect, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": round(conf, 2), "edge": edge.name, "height": rect.H(), "width": rect.W(), "uniformity": round(share, 3), "color": hexColor(bg)}})
	}
	return out, nil
}

// panelItemsProber splits a panel into its content items (buttons, labels,
// clocks): clusters of pixels that differ from the panel background.
type panelItemsProber struct{}

func (panelItemsProber) ID() string   { return "pixel.panel-items" }
func (panelItemsProber) Kind() string { return "pixel" }
func (panelItemsProber) Desc() string {
	return "Inside a panel, clusters of pixels that differ from the panel background become button candidates."
}
func (panelItemsProber) Needs() []string { return []string{"desktop.panel"} }

func (p panelItemsProber) Probe(ctx context.Context, obs *Observation, scope Scope) ([]*Evidence, error) {
	pr := scope.Rect.Clamp(obs.W, obs.H)
	if pr.Area() == 0 || pr.H() < 10 || pr.W() < 30 {
		return nil, nil
	}
	bg, bgShare := modeColor(obs.Pix, obs.W, obs.H, pr, 24)
	if bgShare < 0.3 {
		return nil, nil
	}
	w := pr.W()
	col := make([]int, w)
	ymin := make([]int, w)
	ymax := make([]int, w)
	for i := range ymin {
		ymin[i] = -1
	}
	// Rows whose content spans the whole panel are border lines, not items.
	rowContent := make([]int, pr.H())
	for y := pr.Y0; y < pr.Y1; y++ {
		for x := pr.X0; x < pr.X1; x++ {
			if !similar(obs.Pix[y*obs.W+x], bg, 48) {
				rowContent[y-pr.Y0]++
			}
		}
	}
	for y := pr.Y0; y < pr.Y1; y++ {
		if rowContent[y-pr.Y0] >= w*8/10 {
			continue
		}
		for x := pr.X0; x < pr.X1; x++ {
			if !similar(obs.Pix[y*obs.W+x], bg, 48) {
				i := x - pr.X0
				col[i]++
				if ymin[i] < 0 || y < ymin[i] {
					ymin[i] = y
				}
				if y > ymax[i] {
					ymax[i] = y
				}
			}
		}
	}
	gapTol := max(6, pr.H()/4)
	var out []*Evidence
	start, last, gap := -1, -1, 0
	sy0, sy1, pixels := 0, 0, 0
	flush := func() {
		if start < 0 || last-start+1 < 6 || pixels < 12 {
			return
		}
		r := Rect{X0: max(pr.X0, pr.X0+start-3), Y0: pr.Y0, X1: min(pr.X1, pr.X0+last+4), Y1: pr.Y1}
		contentH := float64(sy1-sy0+1) / float64(pr.H())
		density := float64(pixels) / float64((last-start+1)*pr.H())
		conf := 0.55
		if contentH >= 0.25 && contentH <= 0.95 {
			conf += 0.25
		}
		if density >= 0.04 && density <= 0.8 {
			conf += 0.1
		}
		out = append(out, &Evidence{ConceptID: "desktop.panel-button", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"shape": "rectangle", "shapeConf": 0.6, "contentH": round(contentH, 2), "density": round(density, 3),
				"posLeft": round(float64(start)/float64(pr.W()), 3), "panelColor": hexColor(bg), "contentW": last - start + 1}})
	}
	for i := 0; i < w; i++ {
		if col[i] > 0 {
			if start < 0 {
				start, sy0, sy1, pixels = i, ymin[i], ymax[i], 0
			}
			last = i
			if ymin[i] < sy0 {
				sy0 = ymin[i]
			}
			if ymax[i] > sy1 {
				sy1 = ymax[i]
			}
			pixels += col[i]
			gap = 0
		} else if start >= 0 {
			gap++
			if gap > gapTol {
				flush()
				start = -1
			}
		}
	}
	flush()
	return out, nil
}

// iconProber looks for a compact, colorful or high-contrast cluster at the
// left of a panel item: an icon.
type iconProber struct{}

func (iconProber) ID() string   { return "pixel.icon" }
func (iconProber) Kind() string { return "pixel" }
func (iconProber) Desc() string {
	return "Finds a compact cluster of distinct colors inside an item (an icon)."
}
func (iconProber) Needs() []string { return []string{"desktop.panel-button"} }

func (p iconProber) Probe(ctx context.Context, obs *Observation, scope Scope) ([]*Evidence, error) {
	pr := scope.Rect.Clamp(obs.W, obs.H)
	if pr.Area() == 0 {
		return nil, nil
	}
	bg, _ := modeColor(obs.Pix, obs.W, obs.H, pr, 24)
	w := pr.W()
	col := make([]int, w)
	ymin := make([]int, w)
	ymax := make([]int, w)
	for i := range ymin {
		ymin[i] = -1
	}
	buckets := map[uint32]int{}
	var contentPixels []int
	for y := pr.Y0; y < pr.Y1; y++ {
		for x := pr.X0; x < pr.X1; x++ {
			c := obs.Pix[y*obs.W+x]
			if !similar(c, bg, 48) {
				i := x - pr.X0
				col[i]++
				if ymin[i] < 0 || y < ymin[i] {
					ymin[i] = y
				}
				if y > ymax[i] {
					ymax[i] = y
				}
				buckets[uint32(c.R>>5)<<6|uint32(c.G>>5)<<3|uint32(c.B>>5)]++
				if x-pr.X0 < 64 {
					contentPixels = append(contentPixels, y*obs.W+x)
				}
			}
		}
	}
	// The leftmost run of content columns; when it is too wide to be an icon
	// (icon directly followed by text), it is split at the first gap.
	start := -1
	for i := 0; i < w; i++ {
		if col[i] > 0 {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, nil
	}
	last := start
	for last+1 < w && col[last+1] > 0 {
		last++
	}
	sy0, sy1 := ymin[start], ymax[start]
	for i := start; i <= last; i++ {
		if ymin[i] < sy0 {
			sy0 = ymin[i]
		}
		if ymax[i] > sy1 {
			sy1 = ymax[i]
		}
	}
	if last-start+1 > 48 {
		// Split at the first gap: the compact left part may be the icon.
		g := start
		for g <= last && col[g] > 0 {
			g++
		}
		if g > start && g-start <= 48 && (last-g) >= 8 {
			last = g - 1
			sy0, sy1 = ymin[start], ymax[start]
			for i := start; i <= last; i++ {
				if ymin[i] < sy0 {
					sy0 = ymin[i]
				}
				if ymax[i] > sy1 {
					sy1 = ymax[i]
				}
			}
		}
	}
	cw, ch := last-start+1, sy1-sy0+1
	colors := 0
	for _, n := range buckets {
		if n >= 10 {
			colors++
		}
	}
	dark, light, saturated := false, false, false
	for _, idx := range contentPixels {
		c := obs.Pix[idx]
		lum := int(c.R) + int(c.G) + int(c.B)
		if lum < 240 {
			dark = true
		}
		if lum > 540 {
			light = true
		}
		mx, mn := max(int(c.R), max(int(c.G), int(c.B))), min(int(c.R), min(int(c.G), int(c.B)))
		if mx-mn > 90 {
			saturated = true
		}
	}
	conf := 0.5
	if colors >= 2 {
		conf += 0.25
	}
	if (dark && light) || saturated {
		conf += 0.15
	}
	r := Rect{X0: pr.X0 + start, Y0: sy0, X1: pr.X0 + last + 1, Y1: sy1 + 1}
	return []*Evidence{{ConceptID: "desktop.icon", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
		Details: map[string]any{"w": cw, "h": ch, "colors": colors, "shapeConf": 0.9}}}, nil
}

// ocrProber reads text on the screen; every word and merged line is evidence
// for the label concept.
type ocrProber struct {
	s *Space
}

func (*ocrProber) ID() string   { return "ocr.text" }
func (*ocrProber) Kind() string { return "ocr" }
func (*ocrProber) Desc() string {
	return "Reads text with Tesseract; words and merged lines become label candidates."
}
func (*ocrProber) Needs() []string { return nil }

func (p *ocrProber) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	if p.s == nil || p.s.config.OCR == nil {
		return nil, nil
	}
	results := p.s.config.OCR(obs.Img)
	var out []*Evidence
	emit := func(r ocr.TesseractBoundingBox, merged bool) {
		text := strings.TrimSpace(r.Text)
		if text == "" {
			return
		}
		conf := clamp(0.35+0.65*float64(r.Confidence)/100, 0.3, 0.98)
		rect := Rect{X0: r.BoundingBox.XMin, Y0: r.BoundingBox.YMin, X1: r.BoundingBox.XMax, Y1: r.BoundingBox.YMax}.Clamp(obs.W, obs.H)
		if rect.Area() == 0 {
			return
		}
		out = append(out, &Evidence{ConceptID: "desktop.label", ProberID: p.ID(), Conf: round(conf, 2), Rect: rect, At: time.Now(),
			Details: map[string]any{"text": text, "ocrConf": round(float64(r.Confidence), 1), "merged": merged}})
	}
	for _, r := range results {
		emit(r, false)
	}
	for _, r := range ocr.MergeCloseText(results, 20, 40) {
		emit(r, true)
	}
	return out, nil
}

// cursorProber reports the cursor position captured with the frame.
type cursorProber struct{}

func (cursorProber) ID() string      { return "x.cursor" }
func (cursorProber) Kind() string    { return "x11" }
func (cursorProber) Desc() string    { return "Cursor position reported by the X server." }
func (cursorProber) Needs() []string { return nil }

func (p cursorProber) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	if !obs.HasCursor {
		return nil, nil
	}
	return []*Evidence{{ConceptID: "desktop.cursor", ProberID: p.ID(), Conf: 1, Rect: Rect{X0: obs.CursorX - 8, Y0: obs.CursorY - 8, X1: obs.CursorX + 8, Y1: obs.CursorY + 8}.Clamp(obs.W, obs.H), At: time.Now(),
		Details: map[string]any{"x": obs.CursorX, "y": obs.CursorY}}}, nil
}

// x11Prober turns mapped X11 windows into panel, menu and window evidence.
type x11Prober struct{}

func (x11Prober) ID() string   { return "x11.windows" }
func (x11Prober) Kind() string { return "x11" }
func (x11Prober) Desc() string {
	return "Mapped X11 windows with their class and type: docks are panels, override-redirect popups are menus, normal windows are windows."
}
func (x11Prober) Needs() []string { return nil }

func (p x11Prober) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	if obs.Windows == "" {
		return nil, nil
	}
	var list struct {
		Windows []x11Window `json:"windows"`
	}
	if err := json.Unmarshal([]byte(obs.Windows), &list); err != nil {
		return nil, nil
	}
	var out []*Evidence
	for _, w := range list.Windows {
		r := Rect{X0: w.X, Y0: w.Y, X1: w.X + w.Width, Y1: w.Y + w.Height}.Clamp(obs.W, obs.H)
		if r.Area() == 0 {
			continue
		}
		class := strings.ToLower(w.Class + " " + w.Instance)
		now := time.Now()
		switch {
		case w.Type == "dock" || strings.Contains(class, "panel"):
			out = append(out, &Evidence{ConceptID: "desktop.panel", ProberID: p.ID(), Conf: 0.92, Rect: r, At: now,
				Details: map[string]any{"class": w.Class, "instance": w.Instance, "type": w.Type, "shape": "rectangle", "shapeConf": 0.95}})
		case w.OverrideRedirect || strings.Contains(class, "menu") || strings.Contains(class, "popup"):
			out = append(out, &Evidence{ConceptID: "desktop.menu", ProberID: p.ID(), Conf: 0.8, Rect: r, At: now,
				Details: map[string]any{"class": w.Class, "instance": w.Instance, "type": w.Type, "shape": "rectangle", "shapeConf": 0.9}})
		default:
			out = append(out, &Evidence{ConceptID: "desktop.window", ProberID: p.ID(), Conf: 0.9, Rect: r, At: now,
				Details: map[string]any{"class": w.Class, "instance": w.Instance, "type": w.Type, "title": w.Title, "active": w.Active, "shape": "rectangle", "shapeConf": 0.95}})
		}
	}
	return out, nil
}

// menuProber compares the frame with the previous one: a large area that
// changed and is mostly one color is a popup menu that just appeared.
type menuProber struct{}

func (menuProber) ID() string   { return "pixel.menu" }
func (menuProber) Kind() string { return "pixel" }
func (menuProber) Desc() string {
	return "Frame difference: a large changed region with one dominant color is a menu that appeared."
}
func (menuProber) Needs() []string { return nil }

func (p menuProber) Probe(ctx context.Context, obs *Observation, _ Scope) ([]*Evidence, error) {
	prev := obs.Prev()
	if prev == nil || prev.W != obs.W || prev.H != obs.H || len(prev.Small) != len(obs.Small) {
		return nil, nil
	}
	mask := make([]bool, len(obs.Small))
	for i := range obs.Small {
		if dist(obs.Small[i], prev.Small[i]) > 40 {
			mask[i] = true
		}
	}
	var out []*Evidence
	for _, c := range maskComponents(mask, obs.SW, obs.SH) {
		if c.Area < 600 || c.Rect.W() < 60 || c.Rect.H() < 40 {
			continue
		}
		_, share := modeColor(obs.Small, obs.SW, obs.SH, c.Rect, 30)
		fill := c.Fill()
		conf := clamp(0.5+0.35*share+0.15*min(1, fill/0.6), 0, 0.98)
		r := scaled(c.Rect, 2, obs.W, obs.H)
		out = append(out, &Evidence{ConceptID: "desktop.menu", ProberID: p.ID(), Conf: round(conf, 2), Rect: r, At: time.Now(),
			Details: map[string]any{"appearedMs": obs.At.Sub(prev.At).Milliseconds(), "uniformity": round(share, 3), "fill": round(fill, 3), "shape": "rectangle", "shapeConf": round(conf, 2), "area": r.Area()}})
	}
	return out, nil
}
