package conceptspace

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"log"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

// Evidence is a prober's finding: "concept X is present around Rect with
// confidence Conf". Details carry prober-specific attributes (shape, colors,
// glyph counts...) that requirement edges can constrain.
type Evidence struct {
	ID        string         `json:"id"`
	ConceptID string         `json:"concept"`
	ProberID  string         `json:"prober"`
	Conf      float64        `json:"conf"`
	Rect      Rect           `json:"rect"`
	Details   map[string]any `json:"details,omitempty"`
	LatencyMs float64        `json:"latencyMs"`
	At        time.Time      `json:"at"`

	gated, gateChecked bool // lies on the remembered desktop (decided once)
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

// DetailBool reports a boolean detail.
func (e *Evidence) DetailBool(key string) bool {
	if e == nil || e.Details == nil {
		return false
	}
	b, _ := e.Details[key].(bool)
	return b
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
	Pixels    int       `json:"pixels"`
	At        time.Time `json:"at"`
}

// Scope narrows a prober to a region proposed for a concept.
type Scope struct {
	Space     *Space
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
// an observation from raw pixels. Probers with Needs run once per instance
// of the needed concept, scoped to its region; others run once per
// observation. Probers read pixels only through Pixels, which counts every
// read.
type Prober interface {
	ID() string
	Kind() string
	Desc() string
	Needs() []string
	Probe(ctx context.Context, obs *Observation, px *Pixels, scope Scope) ([]*Evidence, error)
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
// for it. Probers never scan the whole frame: they sample through Pixels,
// and the sparse profiles they compute are cached per frame.
type Observation struct {
	ID             int64
	At             time.Time
	Img            image.Image
	W, H           int
	Pix            []rgb
	CursorX        int
	CursorY        int
	HasCursor      bool
	ReadText       bool         // labels are to be read as text (full observations)
	ColorShift     float64      // how much the color distribution of the sparse samples moved since the previous frame
	Colors         []ColorShare // the dominant colors among the samples
	Windows        string       // X11 window list JSON (diagnostics only, never evidence)
	CaptureLatency time.Duration
	Hint           Rect         // area an expectation is looked for in (zero = whole screen)
	StaticOnly     bool         // run only static probers (diff probers would mistake a change for the concept)
	DiffRef        *Observation // frame that diff probers compare against (defaults to prev)

	prev        *Observation
	space       *Space // the space this frame belongs to (its desktop image gates evidence)
	mu          sync.Mutex
	evidence    map[string][]*Evidence
	runs        []ProberRun
	ran         map[string]bool
	seq         int
	rng         *rand.Rand
	profiles    map[string]*stripProfile
	sentinel    []rgb
	entropy     float64
	entropyDone bool
	reads       map[string]int
	readTotal   int
	thumb       []byte
}

// NewObservation wraps a captured frame.
func NewObservation(id int64, img image.Image, prev *Observation) *Observation {
	pix, w, h := toRGB(img)
	seed := id*7919 + int64(time.Now().UnixNano()%1_000_003)
	// Only the previous frame is ever compared against: the chain of frames
	// is cut here so that history is not kept alive by the newest frame
	// (every frame holds a full pixel buffer).
	if prev != nil {
		prev.prev = nil
		if prev.DiffRef != nil {
			prev.DiffRef = nil
		}
	}
	return &Observation{
		ID: id, At: time.Now(), Img: img, W: w, H: h, Pix: pix, prev: prev, ReadText: true,
		evidence: map[string][]*Evidence{}, ran: map[string]bool{}, rng: rand.New(rand.NewSource(seed)),
		profiles: map[string]*stripProfile{}, reads: map[string]int{},
	}
}

// Rerun lets the probers whose id has the prefix run again on this
// observation (a look over a wider area after a focused one found nothing).
func (o *Observation) Rerun(prefix string) {
	for k := range o.ran {
		if strings.HasPrefix(k, prefix+"|") {
			delete(o.ran, k)
		}
	}
}

// Prev returns the frame that diff-based probers compare against: the
// explicit reference when set (e.g. the frame before an action), else the
// previous observation.
func (o *Observation) Prev() *Observation {
	if o.DiffRef != nil {
		return o.DiffRef
	}
	return o.prev
}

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
// Evidence returns the evidence of a concept — without what lies on the
// remembered desktop: the desktop is the whole screen but the panels and
// what covers it, whatever its colors, entropy or pattern (a wallpaper is
// desktop as much as a flat color), and a candidate whose pixels are the
// desktop image at that place is texture, not a thing. Only cells the
// engine has actually seen as desktop count; where it has not, nothing is
// dropped. Decided once per evidence.
func (o *Observation) Evidence(conceptID string) []*Evidence {
	all := o.evidence[conceptID]
	if o.space != nil && !backgroundGateExempt[conceptID] && o.space.AnyBackgroundKnown() {
		out := all[:0]
		for _, e := range all {
			if !e.gateChecked {
				e.gateChecked, e.gated = true, o.onBackground(conceptID, e)
			}
			if !e.gated {
				out = append(out, e)
			}
		}
		o.evidence[conceptID] = out
		return append([]*Evidence(nil), out...)
	}
	return append([]*Evidence(nil), all...)
}

// onBackground reports whether an evidence lies on the empty desktop.
func (o *Observation) onBackground(conceptID string, e *Evidence) bool {
	if conceptID == CPanel && !e.DetailBool("partial") && e.Rect.W() >= o.W/2 {
		return false // the panel is where the desktop ends, not on it
	}
	known, hits := 0, 0
	for gy := 0; gy < 3; gy++ {
		for gx := 0; gx < 4; gx++ {
			x := min(o.W-1, max(0, e.Rect.X0+(2*gx+1)*max(1, e.Rect.W())/8))
			y := min(o.H-1, max(0, e.Rect.Y0+(2*gy+1)*max(1, e.Rect.H())/6))
			if f, ok := o.space.backgroundAt(x, y); ok {
				known++
				if dist(o.Pix[y*o.W+x], f) <= bgTolerance {
					hits++
				}
			}
		}
	}
	return known >= 6 && hits*10 >= known*9
}

func (o *Observation) evidenceAll(conceptID string) []*Evidence {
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

// CompleteRun fills in the latency, hit count and pixel count of the last run.
func (o *Observation) CompleteRun(latency time.Duration, hits, pixels int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if n := len(o.runs); n > 0 {
		o.runs[n-1].LatencyMs = float64(latency.Microseconds()) / 1000
		o.runs[n-1].Hits = hits
		o.runs[n-1].Pixels = pixels
		o.reads[o.runs[n-1].ProberID] += pixels
		o.readTotal += pixels
	}
}

// Runs returns the prober runs of this observation.
func (o *Observation) Runs() []ProberRun {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]ProberRun(nil), o.runs...)
}

// PixelsProbed returns the number of pixels read by probers so far.
func (o *Observation) PixelsProbed() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.readTotal
}

// ReadsByProber returns the pixel reads per prober.
func (o *Observation) ReadsByProber() map[string]int {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := map[string]int{}
	for k, v := range o.reads {
		out[k] = v
	}
	return out
}

func (o *Observation) profile(key string) *stripProfile {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.profiles[key]
}

func (o *Observation) setProfile(key string, sp *stripProfile) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.profiles[key] = sp
}

// Sentinel samples a fixed sparse grid of the frame (not counted as prober
// reads); comparing the samples of two frames yields the entropy between them.
func (o *Observation) Sentinel() []rgb {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.sentinel != nil {
		return o.sentinel
	}
	const cols, rows = 16, 9
	samples := make([]rgb, 0, cols*rows+112)
	for gy := 0; gy < rows; gy++ {
		for gx := 0; gx < cols; gx++ {
			x := (2*gx + 1) * o.W / (2 * cols)
			y := (2*gy + 1) * o.H / (2 * rows)
			samples = append(samples, o.Pix[y*o.W+x])
		}
	}
	rng := rand.New(rand.NewSource(int64(o.W)*1_000_003 + int64(o.H))) // same points for every frame of a size
	for i := 0; i < 112; i++ {
		x, y := rng.Intn(o.W), rng.Intn(o.H)
		samples = append(samples, o.Pix[y*o.W+x])
	}
	o.sentinel = samples
	return samples
}

// Entropy returns the fraction of sentinel samples that changed between this
// frame and its reference frame (0 when there is none).
func (o *Observation) Entropy() float64 {
	o.mu.Lock()
	if o.entropyDone {
		v := o.entropy
		o.mu.Unlock()
		return v
	}
	o.entropyDone = true
	o.mu.Unlock()
	ref := o.Prev()
	if ref == nil || ref.W != o.W || ref.H != o.H {
		return 0
	}
	a, b := o.Sentinel(), ref.Sentinel()
	changed := 0
	for i := range a {
		if dist(a[i], b[i]) > 40 {
			changed++
		}
	}
	o.mu.Lock()
	o.entropy = float64(changed) / float64(len(a))
	v := o.entropy
	o.mu.Unlock()
	return v
}

// Thumbnail returns a cached JPEG of the frame scaled to maxW pixels wide
// (display only; this is not part of probing).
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
	ID            int64          `json:"id"`
	At            time.Time      `json:"at"`
	Width         int            `json:"width"`
	Height        int            `json:"height"`
	LatencyMs     float64        `json:"latencyMs"`
	Evidence      int            `json:"evidence"`
	ProberRuns    int            `json:"proberRuns"`
	PixelsProbed  int            `json:"pixelsProbed"`
	PixelsTotal   int            `json:"pixelsTotal"`
	ProbedShare   float64        `json:"probedShare"`
	Entropy       float64        `json:"entropy"`
	ReadsByProber map[string]int `json:"readsByProber"`
}

// Info returns the frame summary.
func (o *Observation) Info() FrameInfo {
	runs := o.Runs()
	info := FrameInfo{ID: o.ID, At: o.At, Width: o.W, Height: o.H, LatencyMs: float64(o.CaptureLatency.Microseconds()) / 1000,
		Evidence: o.EvidenceCount(), ProberRuns: len(runs), PixelsProbed: o.PixelsProbed(), PixelsTotal: o.W * o.H, ReadsByProber: o.ReadsByProber(), Entropy: round(o.Entropy(), 4)}
	if info.PixelsTotal > 0 {
		info.ProbedShare = round(float64(info.PixelsProbed)/float64(info.PixelsTotal), 5)
	}
	return info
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
