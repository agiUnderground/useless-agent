package conceptspace

import (
	"context"
	"time"
)

// Prototype grid: a concept's visual identity is a small normalized patch of
// raw pixels (learned from confirmed experience), matched by normalized
// cross-correlation. No OCR is involved: the pattern of a label is just
// pixels.
const (
	protoW        = 32
	protoH        = 12
	protoNCCFloor = 0.55
	protoNCCSpan  = 0.4
	MaxPrototypes = 3
)

// Prototype is a learned pixel pattern of a concept.
type Prototype struct {
	ConceptID string    `json:"conceptId"`
	ProberID  string    `json:"proberId"`
	Data      []float32 `json:"data"`
	CreatedAt time.Time `json:"createdAt"`
	Hits      int       `json:"hits"`
	Misses    int       `json:"misses"`
}

// sampleGrid averages the luminance of a rect into a w×h grid of cells.
func (px *Pixels) sampleGrid(r Rect, w, h int) []float32 {
	r = r.Clamp(px.obs.W, px.obs.H)
	out := make([]float32, w*h)
	if r.Area() == 0 {
		return out
	}
	for cy := 0; cy < h; cy++ {
		y0 := r.Y0 + cy*r.H()/h
		y1 := r.Y0 + (cy+1)*r.H()/h
		for cx := 0; cx < w; cx++ {
			x0 := r.X0 + cx*r.W()/w
			x1 := r.X0 + (cx+1)*r.W()/w
			sum, n := 0, 0
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					c := px.At(x, y)
					sum += int(c.R) + int(c.G) + int(c.B)
					n++
				}
			}
			if n > 0 {
				out[cy*w+cx] = float32(sum) / float32(n*3)
			}
		}
	}
	return out
}

// normalize centers and scales a vector (zero mean, unit variance).
func normalize(v []float32) []float32 {
	out := make([]float32, len(v))
	var mean, varSum float64
	for _, x := range v {
		mean += float64(x)
	}
	mean /= float64(len(v))
	for i, x := range v {
		d := float64(x) - mean
		varSum += d * d
		out[i] = float32(d)
	}
	std := sqrt(varSum / float64(len(v)))
	if std < 1e-6 {
		return out
	}
	for i := range out {
		out[i] = out[i] / float32(std)
	}
	return out
}

func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	x := v
	for i := 0; i < 40; i++ {
		x = (x + v/x) / 2
	}
	return x
}

// ncc is the normalized cross-correlation of two vectors.
func ncc(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var ma, mb float64
	for i := range a {
		ma += float64(a[i])
		mb += float64(b[i])
	}
	ma /= float64(len(a))
	mb /= float64(len(b))
	var cov, va, vb float64
	for i := range a {
		da, db := float64(a[i])-ma, float64(b[i])-mb
		cov += da * db
		va += da * da
		vb += db * db
	}
	if va <= 1e-9 || vb <= 1e-9 {
		return 0
	}
	return cov / sqrt(va*vb)
}

// CapturePrototype learns the pixel pattern of a confirmed instance region.
func (s *Space) CapturePrototype(conceptID string, px *Pixels, rect Rect) error {
	data := normalize(px.sampleGrid(rect, protoW, protoH))
	pt := Prototype{ConceptID: conceptID, ProberID: "pixel.prototype", Data: data, CreatedAt: time.Now()}
	// Nearly identical prototypes are not duplicated.
	s.mu.Lock()
	for _, existing := range s.prototypes[conceptID] {
		if ncc(existing.Data, data) > 0.97 {
			s.mu.Unlock()
			return nil
		}
	}
	list := append([]Prototype(nil), s.prototypes[conceptID]...)
	if len(list) >= MaxPrototypes {
		// Drop the weakest (most misses).
		weakest := 0
		for i, p := range list {
			if p.Misses-p.Hits > list[weakest].Misses-list[weakest].Hits {
				weakest = i
			}
		}
		list = append(list[:weakest], list[weakest+1:]...)
	}
	list = append(list, pt)
	s.prototypes[conceptID] = list
	env := s.env
	s.mu.Unlock()
	if s.store == nil || env == "" {
		return nil
	}
	for _, p := range list {
		if err := s.store.SavePrototype(env, p); err != nil {
			return err
		}
	}
	return nil
}

// prototypeProber matches learned pixel prototypes of concepts against
// candidate items.
type prototypeProber struct{}

func (prototypeProber) ID() string   { return "pixel.prototype" }
func (prototypeProber) Kind() string { return "pixel" }
func (prototypeProber) Desc() string {
	return "Matches learned pixel patterns (prototypes captured from confirmed instances) against each candidate item by normalized correlation."
}
func (prototypeProber) Needs() []string { return []string{"desktop.panel-button"} }

func (p prototypeProber) Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error) {
	s := scope.Space
	if s == nil {
		return nil, nil
	}
	rect := scope.Rect
	if scope.Anchor != nil {
		if cr, ok := rectFromDetails(scope.Anchor.Details); ok && cr.Area() > 0 {
			rect = cr
		}
	}
	sample := normalize(px.sampleGrid(rect, protoW, protoH))
	var out []*Evidence
	s.mu.RLock()
	for conceptID, list := range s.prototypes {
		best, bestNCC := Prototype{}, 0.0
		for _, pt := range list {
			if v := ncc(pt.Data, sample); v > bestNCC {
				best, bestNCC = pt, v
			}
		}
		if bestNCC <= protoNCCFloor {
			continue
		}
		conf := round(clamp((bestNCC-protoNCCFloor)/protoNCCSpan, 0, 0.98), 2)
		out = append(out, &Evidence{ConceptID: conceptID, ProberID: p.ID(), Conf: conf, Rect: scope.Rect, At: time.Now(),
			Details: map[string]any{"ncc": round(bestNCC, 3), "patternRect": rectDetails(rect), "shape": "rectangle", "shapeConf": 0.7, "capturedAt": best.CreatedAt}})
	}
	s.mu.RUnlock()
	return out, nil
}
