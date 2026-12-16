package conceptspace

import (
	"context"
	"image"
	"log"
	"math"
	"runtime"
	"sort"
	"sync"
	"time"
)

// EntropyCell is the change statistics of one square of the screen between
// two sentinel frames.
type EntropyCell struct {
	Index   int     `json:"index"`
	Rect    Rect    `json:"rect"`
	Changed float64 `json:"changed"` // fraction of samples that changed
	Spike   bool    `json:"spike"`   // changed above the spike threshold
}

// EntropyReport is one sentinel pass: per-cell change statistics of the whole
// screen, not a single number.
type EntropyReport struct {
	At       time.Time     `json:"at"`
	Interval time.Duration `json:"interval"`
	Next     time.Duration `json:"next"`
	FrameID  int64         `json:"frameId"`
	Cells    []EntropyCell `json:"cells"`
	Mean     float64       `json:"mean"`
	Max      float64       `json:"max"`
	Spikes   int           `json:"spikes"`
	Focus    string        `json:"focus,omitempty"`
	Pixels   int           `json:"pixels"`
	// How much the color distribution of the samples moved since the
	// previous frame (0 = same colors everywhere, 1 = every sample changed
	// color class): a change of tone (a background recolored, a window
	// focused) that keeps the structure is seen by this, not by entropy.
	ColorShift float64 `json:"colorShift"`
	// The dominant colors of the frame among the samples, most common first.
	Colors []ColorShare `json:"colors,omitempty"`
}

// Focus is a named watcher on a screen region probed at its own frequency.
type Focus struct {
	Name     string
	Rect     Rect
	Interval time.Duration
	last     time.Time
}

// Sentinel is the background goroutine that continuously probes the screen:
// it captures frames at an adaptive interval, samples a fixed grid per cell
// and reports entropy per screen square. High entropy (something moving,
// appearing) speeds it up; a stable screen slows it down. Focus watchers get
// denser reports on their own regions at their own frequencies.
type Sentinel struct {
	space   *Space
	capture func(ctx context.Context) (image.Image, error)

	mu          sync.Mutex
	running     bool
	cancel      context.CancelFunc
	done        chan struct{}
	interval    time.Duration
	lastMemLog  time.Time
	lastErrLog  time.Time
	hist        map[string][64]float64 // color distribution of the previous frame per focus
	minInterval time.Duration
	maxInterval time.Duration
	cols, rows  int
	spike       float64
	prev        *Observation
	seq         int64
	focus       map[string]*Focus
	subs        map[int]func(EntropyReport)
	nextSub     int
	latest      *EntropyReport
	latestObs   *Observation
}

// SentinelConfig tunes the sentinel.
type SentinelConfig struct {
	Interval    time.Duration // initial interval
	MinInterval time.Duration // fastest probing while the screen changes
	MaxInterval time.Duration // slowest probing while the screen is stable
	Cols, Rows  int           // screen squares
	Spike       float64       // changed fraction that counts as a spike
}

// DefaultSentinelConfig returns the default tuning.
func DefaultSentinelConfig() SentinelConfig {
	return SentinelConfig{Interval: 500 * time.Millisecond, MinInterval: 80 * time.Millisecond, MaxInterval: 2500 * time.Millisecond, Cols: 12, Rows: 8, Spike: 0.08}
}

// StartSentinel starts continuous entropy probing (idempotent).
func (s *Space) StartSentinel(capture func(ctx context.Context) (image.Image, error), cfg SentinelConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sentinel != nil && s.sentinel.running {
		return
	}
	if cfg.MinInterval <= 0 {
		cfg = DefaultSentinelConfig()
	}
	sent := &Sentinel{space: s, capture: capture, hist: map[string][64]float64{}, interval: cfg.Interval, minInterval: cfg.MinInterval, maxInterval: cfg.MaxInterval,
		cols: cfg.Cols, rows: cfg.Rows, spike: cfg.Spike, focus: map[string]*Focus{}, subs: map[int]func(EntropyReport){}, done: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	sent.cancel = cancel
	sent.running = true
	s.sentinel = sent
	go sent.loop(ctx)
	logf("sentinel started: interval %s..%s, grid %dx%d", cfg.MinInterval, cfg.MaxInterval, cfg.Cols, cfg.Rows)
}

// StopSentinel stops the background probing.
func (s *Space) StopSentinel() {
	s.mu.Lock()
	sent := s.sentinel
	s.sentinel = nil
	s.mu.Unlock()
	if sent != nil {
		sent.stop()
	}
}

func (sent *Sentinel) stop() {
	sent.mu.Lock()
	if !sent.running {
		sent.mu.Unlock()
		return
	}
	sent.running = false
	sent.cancel()
	sent.mu.Unlock()
	<-sent.done
	logf("sentinel stopped")
}

// loop is the probing goroutine: capture, sample every cell, report, adapt.
func (sent *Sentinel) loop(ctx context.Context) {
	defer close(sent.done)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		interval := sent.tick(ctx)
		sent.mu.Lock()
		next := interval
		sent.mu.Unlock()
		timer.Reset(next)
	}
}

// tick performs one pass and returns the next interval.
func (sent *Sentinel) tick(ctx context.Context) time.Duration {
	sent.mu.Lock()
	interval := sent.interval
	sent.mu.Unlock()
	t0 := time.Now()
	img, err := sent.capture(ctx)
	if err != nil || img == nil {
		if err != nil && time.Since(sent.lastErrLog) > 5*time.Second {
			sent.lastErrLog = time.Now()
			logf("sentinel capture failed: %v", err)
		}
		return interval
	}
	sent.mu.Lock()
	sent.seq++
	obs := NewObservation(sent.seq, img, sent.prev)
	prev := sent.prev
	sent.prev = obs
	sent.latestObs = obs
	foci := make([]*Focus, 0, len(sent.focus))
	for _, f := range sent.focus {
		foci = append(foci, f)
	}
	subs := make([]func(EntropyReport), 0, len(sent.subs))
	for _, fn := range sent.subs {
		subs = append(subs, fn)
	}
	sent.mu.Unlock()
	// Cells: a regular grid of samples per screen square.
	report := sent.report(obs, prev, Rect{X0: 0, Y0: 0, X1: obs.W, Y1: obs.H}, sent.cols, sent.rows, "")
	report.Interval = interval
	report.At = obs.At
	// Dynamic tuning: spikes speed probing up, stability slows it down.
	next := interval
	if report.Spikes > 0 {
		next = time.Duration(float64(interval) * 0.5)
	} else if report.Max < sent.spike/4 {
		next = time.Duration(float64(interval) * 1.25)
	}
	next = clampDur(next, sent.minInterval, sent.maxInterval)
	report.Next = next
	// Focus watchers: denser reports on their regions when due.
	for _, f := range foci {
		if time.Since(f.last) < f.Interval {
			continue
		}
		f.last = time.Now()
		fr := sent.report(obs, prev, f.Rect, 8, 6, f.Name)
		fr.Interval, fr.At, fr.Next, fr.FrameID = f.Interval, obs.At, next, obs.ID
		report.Pixels += fr.Pixels
		for _, fn := range subs {
			fn(fr)
		}
	}
	sent.mu.Lock()
	sent.interval = next
	latest := report
	sent.latest = &latest
	sent.mu.Unlock()
	// The frame carries how much its colors moved, for whoever reuses it.
	obs.ColorShift = report.ColorShift
	obs.Colors = report.Colors
	if time.Since(sent.lastMemLog) > 10*time.Second {
		sent.lastMemLog = time.Now()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		sent.space.mu.RLock()
		frames := len(sent.space.frames)
		sent.space.mu.RUnlock()
		logf("memory: heap %.0f MB in %d objects, %d goroutines, %d frames kept", float64(ms.HeapAlloc)/1e6, ms.HeapObjects, runtime.NumGoroutine(), frames)
	}
	for _, fn := range subs {
		fn(report)
	}
	_ = t0
	return next
}

// report samples a grid of cells and compares each sample with the previous frame.
func (sent *Sentinel) report(obs, prev *Observation, area Rect, cols, rows int, focus string) EntropyReport {
	area = area.Clamp(obs.W, obs.H)
	rep := EntropyReport{FrameID: obs.ID, Focus: focus}
	if area.Area() == 0 {
		return rep
	}
	cw, ch := area.W()/max(1, cols), area.H()/max(1, rows)
	if cw < 2 || ch < 2 {
		return rep
	}
	spike := sent.spike
	if focus != "" {
		spike = spike / 2
	}
	for gy := 0; gy < rows; gy++ {
		for gx := 0; gx < cols; gx++ {
			cell := Rect{X0: area.X0 + gx*cw, Y0: area.Y0 + gy*ch, X1: area.X0 + (gx+1)*cw, Y1: area.Y0 + (gy+1)*ch}
			changed, n := 0, 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					x := cell.X0 + (2*sx+1)*cell.W()/8
					y := cell.Y0 + (2*sy+1)*cell.H()/8
					c := obs.Pix[y*obs.W+x]
					n++
					if prev != nil && prev.W == obs.W && prev.H == obs.H && dist(c, prev.Pix[y*obs.W+x]) > 40 {
						changed++
					}
				}
			}
			frac := float64(changed) / float64(max(1, n))
			rep.Pixels += n
			rep.Cells = append(rep.Cells, EntropyCell{Index: gy*cols + gx, Rect: cell, Changed: round(frac, 3), Spike: frac >= spike})
			rep.Max = max(rep.Max, frac)
			if frac >= spike {
				rep.Spikes++
			}
		}
	}
	rep.Mean = round(meanChanged(rep.Cells), 4)
	// Color distribution of the same sparse samples (4 bits per channel):
	// compared with the previous frame's, it tells a change of tone from a
	// change of structure.
	var hist [64]float64
	samples := make([]rgb, 0, 256)
	dominant := map[rgb]int{}
	for gy := 0; gy < rows; gy++ {
		for gx := 0; gx < cols; gx++ {
			cell := Rect{X0: area.X0 + gx*cw, Y0: area.Y0 + gy*ch, X1: area.X0 + (gx+1)*cw, Y1: area.Y0 + (gy+1)*ch}
			for sy := 0; sy < 2; sy++ {
				for sx := 0; sx < 2; sx++ {
					c := obs.Pix[min(obs.H-1, cell.Y0+(2*sy+1)*cell.H()/4)*obs.W+min(obs.W-1, cell.X0+(2*sx+1)*cell.W()/4)]
					// quantized to 4 levels per channel
					hist[(int(c.R)>>6)*16+(int(c.G)>>6)*4+(int(c.B)>>6)]++
					samples = append(samples, c)
					q := rgb{c.R >> 4 << 4, c.G >> 4 << 4, c.B >> 4 << 4}
					dominant[q]++
				}
			}
		}
	}
	total := float64(max(1, len(samples)))
	for i := range hist {
		hist[i] /= total
	}
	sent.mu.Lock()
	prevHist, hadPrev := sent.hist[focus]
	sent.hist[focus] = hist
	sent.mu.Unlock()
	if hadPrev {
		l1 := 0.0
		for i := range hist {
			l1 += math.Abs(hist[i] - prevHist[i])
		}
		rep.ColorShift = round(l1/2, 4)
	}
	type cnt struct {
		c rgb
		n int
	}
	var counts []cnt
	for c, n := range dominant {
		counts = append(counts, cnt{c, n})
	}
	sort.Slice(counts, func(i, j int) bool { return counts[i].n > counts[j].n })
	for i, c := range counts {
		if i >= 5 {
			break
		}
		rep.Colors = append(rep.Colors, ColorShare{Color: c.c, Share: round(float64(c.n)/float64(max(1, len(samples))), 3), N: len(samples)})
	}
	return rep
}

func meanChanged(cells []EntropyCell) float64 {
	if len(cells) == 0 {
		return 0
	}
	sum := 0.0
	for _, c := range cells {
		sum += c.Changed
	}
	return sum / float64(len(cells))
}

func clampDur(d, lo, hi time.Duration) time.Duration {
	if d < lo {
		return lo
	}
	if d > hi {
		return hi
	}
	return d
}

// Latest returns the most recent entropy report (nil when none).
func (sent *Sentinel) Latest() *EntropyReport {
	sent.mu.Lock()
	defer sent.mu.Unlock()
	return sent.latest
}

// Frame returns the most recent sentinel frame (nil when none).
func (sent *Sentinel) Frame() *Observation {
	sent.mu.Lock()
	defer sent.mu.Unlock()
	return sent.latestObs
}

// Subscribe registers a receiver of entropy reports; returns the unsubscribe func.
func (sent *Sentinel) Subscribe(fn func(EntropyReport)) func() {
	sent.mu.Lock()
	sent.nextSub++
	id := sent.nextSub
	sent.subs[id] = fn
	sent.mu.Unlock()
	return func() {
		sent.mu.Lock()
		delete(sent.subs, id)
		sent.mu.Unlock()
	}
}

// AddFocus registers (or updates) a region watcher with its own frequency.
func (sent *Sentinel) AddFocus(name string, r Rect, interval time.Duration) {
	if interval <= 0 {
		interval = sent.minInterval
	}
	sent.mu.Lock()
	defer sent.mu.Unlock()
	if f := sent.focus[name]; f != nil {
		f.Rect, f.Interval = r, interval
		return
	}
	sent.focus[name] = &Focus{Name: name, Rect: r, Interval: interval}
}

// RemoveFocus drops a region watcher.
func (sent *Sentinel) RemoveFocus(name string) {
	sent.mu.Lock()
	defer sent.mu.Unlock()
	delete(sent.focus, name)
}

// Foci lists the region watchers.
func (sent *Sentinel) Foci() []Focus {
	sent.mu.Lock()
	defer sent.mu.Unlock()
	out := make([]Focus, 0, len(sent.focus))
	for _, f := range sent.focus {
		out = append(out, *f)
	}
	return out
}

// Entropy returns the latest whole-screen entropy report (nil when the sentinel is off).
func (s *Space) Entropy() *EntropyReport {
	s.mu.RLock()
	sent := s.sentinel
	s.mu.RUnlock()
	if sent == nil {
		return nil
	}
	return sent.Latest()
}

// SubscribeEntropy registers a receiver of entropy reports.
func (s *Space) SubscribeEntropy(fn func(EntropyReport)) func() {
	s.mu.RLock()
	sent := s.sentinel
	s.mu.RUnlock()
	if sent == nil {
		return func() {}
	}
	return sent.Subscribe(fn)
}

// SentinelFrame returns the latest sentinel frame (nil when the sentinel is off).
func (s *Space) SentinelFrame() *Observation {
	s.mu.RLock()
	sent := s.sentinel
	s.mu.RUnlock()
	if sent == nil {
		return nil
	}
	return sent.Frame()
}

var _ = log.Printf
var _ = image.Image(nil)
