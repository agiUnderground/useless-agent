package conceptspace

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

// Evidence is a prober's finding: "concept X is present around Rect with
// confidence Conf". Details carry prober-specific attributes (text, shape,
// class...) that requirement edges can constrain.
type Evidence struct {
	ID        string         `json:"id"`
	ConceptID string         `json:"concept"`
	ProberID  string         `json:"prober"`
	Conf      float64        `json:"conf"`
	Rect      Rect           `json:"rect"`
	Details   map[string]any `json:"details,omitempty"`
	LatencyMs float64        `json:"latencyMs"`
	At        time.Time      `json:"at"`
}

// DetailString returns a string detail ("" when absent or not a string).
func (e *Evidence) DetailString(key string) string {
	if e == nil || e.Details == nil {
		return ""
	}
	if v, ok := e.Details[key].(string); ok {
		return v
	}
	return ""
}

// DetailFloat returns a numeric detail (0 when absent).
func (e *Evidence) DetailFloat(key string) float64 {
	if e == nil || e.Details == nil {
		return 0
	}
	switch v := e.Details[key].(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// Matches reports whether the evidence satisfies every constraint in where:
// string values must appear (case-insensitive substring) in the string
// detail, numbers require detail >= value.
func (e *Evidence) Matches(where map[string]any) bool {
	for k, want := range where {
		switch w := want.(type) {
		case string:
			if !strings.Contains(strings.ToLower(e.DetailString(k)), strings.ToLower(w)) {
				return false
			}
		case float64:
			if e.DetailFloat(k) < w {
				return false
			}
		case int:
			if e.DetailFloat(k) < float64(w) {
				return false
			}
		}
	}
	return true
}

// ProberRun records one prober invocation for the UI and scoring.
type ProberRun struct {
	ProberID  string    `json:"proberId"`
	ConceptID string    `json:"conceptId"`
	Scope     string    `json:"scope"`
	LatencyMs float64   `json:"latencyMs"`
	Hits      int       `json:"hits"`
	At        time.Time `json:"at"`
}

// Scope narrows a prober to a region proposed for a concept.
type Scope struct {
	ConceptID string
	Rect      Rect
	Anchor    *Evidence
}

// Key returns the cache key of the scope.
func (s Scope) Key() string {
	if s.Anchor != nil {
		return s.Anchor.ID
	}
	return "screen"
}

// Prober is a low-level mechanism that recognizes instances of concepts on
// an observation. Probers with Needs run once per instance of the needed
// concept, scoped to its region; others run once per observation.
type Prober interface {
	ID() string
	Kind() string
	Desc() string
	Needs() []string
	Probe(ctx context.Context, obs *Observation, scope Scope) ([]*Evidence, error)
}

// ProberRegistry holds the available probers by id.
type ProberRegistry struct {
	byID  map[string]Prober
	order []string
}

// NewProberRegistry creates an empty registry.
func NewProberRegistry() *ProberRegistry {
	return &ProberRegistry{byID: map[string]Prober{}}
}

// Register adds a prober.
func (r *ProberRegistry) Register(p Prober) {
	if _, ok := r.byID[p.ID()]; !ok {
		r.order = append(r.order, p.ID())
	}
	r.byID[p.ID()] = p
}

// Get returns a prober by id.
func (r *ProberRegistry) Get(id string) Prober { return r.byID[id] }

// List returns all probers in registration order.
func (r *ProberRegistry) List() []Prober {
	out := make([]Prober, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.byID[id])
	}
	return out
}

// Observation is one captured frame plus every evidence probers produced
// for it. Expensive pixel analysis is computed lazily and cached per frame.
type Observation struct {
	ID             int64
	At             time.Time
	Img            image.Image
	W, H           int
	Pix            []rgb
	Small          []rgb // half resolution, for region analysis
	SW, SH         int
	CursorX        int
	CursorY        int
	HasCursor      bool
	Windows        string // X11 window list JSON (may be empty)
	CaptureLatency time.Duration

	prev      *Observation
	mu        sync.Mutex
	evidence  map[string][]*Evidence
	runs      []ProberRun
	ran       map[string]bool
	seq       int
	comps     []component
	compsDone bool
	thumb     []byte
}

// NewObservation wraps a captured frame.
func NewObservation(id int64, img image.Image, prev *Observation) *Observation {
	pix, w, h := toRGB(img)
	small, sw, sh := downscale(pix, w, h, 2)
	return &Observation{
		ID: id, At: time.Now(), Img: img, W: w, H: h, Pix: pix,
		Small: small, SW: sw, SH: sh, prev: prev,
		evidence: map[string][]*Evidence{}, ran: map[string]bool{},
	}
}

// Prev returns the previous observation (for diff-based probers).
func (o *Observation) Prev() *Observation { return o.prev }

// Add records evidence produced by a prober.
func (o *Observation) Add(e *Evidence) *Evidence {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.seq++
	e.ID = fmt.Sprintf("e%d", o.seq)
	if e.At.IsZero() {
		e.At = time.Now()
	}
	o.evidence[e.ConceptID] = append(o.evidence[e.ConceptID], e)
	return e
}

// Evidence returns the evidence collected for a concept.
func (o *Observation) Evidence(conceptID string) []*Evidence {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]*Evidence(nil), o.evidence[conceptID]...)
}

// AllEvidence returns every evidence of the observation.
func (o *Observation) AllEvidence() []*Evidence {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []*Evidence
	for _, list := range o.evidence {
		out = append(out, list...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// EvidenceCount returns the number of evidence items.
func (o *Observation) EvidenceCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	n := 0
	for _, list := range o.evidence {
		n += len(list)
	}
	return n
}

// Ran reports whether a prober already ran for the cache key.
func (o *Observation) Ran(key string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.ran[key]
}

// MarkRan records a prober run (latency and hits are filled in by CompleteRun).
func (o *Observation) MarkRan(key string, run ProberRun) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ran[key] = true
	o.runs = append(o.runs, run)
}

// CompleteRun fills in the latency and hit count of the last recorded run.
func (o *Observation) CompleteRun(latency time.Duration, hits int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if n := len(o.runs); n > 0 {
		o.runs[n-1].LatencyMs = float64(latency.Microseconds()) / 1000
		o.runs[n-1].Hits = hits
	}
}

// Runs returns the prober runs of this observation.
func (o *Observation) Runs() []ProberRun {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]ProberRun(nil), o.runs...)
}

// Components returns the color components of the half-resolution frame.
func (o *Observation) Components() []component {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.compsDone {
		o.comps = components(o.Small, o.SW, o.SH, 20)
		o.compsDone = true
	}
	return o.comps
}

// Thumbnail returns a cached JPEG of the frame scaled to maxW pixels wide.
func (o *Observation) Thumbnail(maxW int) ([]byte, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.thumb != nil {
		return o.thumb, nil
	}
	factor := 1
	for o.W/factor > maxW {
		factor++
	}
	var img image.Image = o.Img
	if factor > 1 {
		pix, w, h := downscale(o.Pix, o.W, o.H, factor)
		img = toImage(pix, w, h)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 72}); err != nil {
		return nil, err
	}
	o.thumb = buf.Bytes()
	return o.thumb, nil
}

// toImage builds an RGBA image from a dense RGB buffer.
func toImage(pix []rgb, w, h int) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, c := range pix {
		out.Pix[i*4] = c.R
		out.Pix[i*4+1] = c.G
		out.Pix[i*4+2] = c.B
		out.Pix[i*4+3] = 0xff
	}
	return out
}

// FrameInfo describes an observation frame for the UI.
type FrameInfo struct {
	ID         int64     `json:"id"`
	At         time.Time `json:"at"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	LatencyMs  float64   `json:"latencyMs"`
	Evidence   int       `json:"evidence"`
	ProberRuns int       `json:"proberRuns"`
}

// Info returns the frame summary.
func (o *Observation) Info() FrameInfo {
	return FrameInfo{ID: o.ID, At: o.At, Width: o.W, Height: o.H, LatencyMs: float64(o.CaptureLatency.Microseconds()) / 1000, Evidence: o.EvidenceCount(), ProberRuns: len(o.runs)}
}

// topEvidence returns up to n evidence items sorted by confidence (>= minConf).
func topEvidence(list []*Evidence, n int, minConf float64) []*Evidence {
	out := make([]*Evidence, 0, len(list))
	for _, e := range list {
		if e.Conf >= minConf {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Conf > out[j].Conf })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func logf(format string, args ...any) { log.Printf("[concept-space] "+format, args...) }
