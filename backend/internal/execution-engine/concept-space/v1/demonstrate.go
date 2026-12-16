package conceptspace

import (
	"context"
	"fmt"
	"image"
	"time"
)

// Demonstration is a pending "show me": the engine could not reach a target
// because nothing on screen was known to be it, and it asked the user to
// open it once. While the request is pending the sentinel watches for a new
// window; the representative (icon or launcher) under the cursor when that
// window appeared is the target, and the window is the target's window.
// This is how a fresh environment teaches itself: nothing about a desktop
// is written in code, and the user never labels more than what they use.
type Demonstration struct {
	Target     string
	TargetName string
	Candidates []Rect
	Windows    []Rect
	Expires    time.Time
	notify     func(text string)
}

// DemonstrationWindow is how long the engine watches for the user's demo.
const DemonstrationWindow = 2 * time.Minute

// RequestDemonstration starts watching for the user to open the target.
func (s *Space) RequestDemonstration(target string, candidates, windows []Rect, notify func(string)) {
	seen := map[Rect]bool{}
	uniq := candidates[:0]
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			uniq = append(uniq, c)
		}
	}
	candidates = uniq
	c, _ := s.graph.Get(target)
	name := target
	if c != nil {
		name = c.Name
	}
	s.mu.Lock()
	s.demo = &Demonstration{Target: target, TargetName: name, Candidates: candidates, Windows: windows, Expires: time.Now().Add(DemonstrationWindow), notify: notify}
	s.mu.Unlock()
}

// PendingDemonstration returns the target of the pending demonstration.
func (s *Space) PendingDemonstration() (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.demo == nil || time.Now().After(s.demo.Expires) {
		return "", false
	}
	return s.demo.Target, true
}

// SetCursorFunc provides the cursor position (for learning from demos).
func (s *Space) SetCursorFunc(f func() (image.Point, bool)) {
	s.mu.Lock()
	s.cursorFunc = f
	s.mu.Unlock()
}

// CheckDemonstration is called by the sentinel after each frame: when a new
// window appeared and the cursor rests on a candidate representative, the
// target is learned from the user's action.
func (s *Space) CheckDemonstration(ctx context.Context, obs *Observation) bool {
	s.mu.RLock()
	d := s.demo
	cursorFn := s.cursorFunc
	s.mu.RUnlock()
	if d == nil || obs == nil {
		return false
	}
	demoDebug := func(format string, args ...any) { logf("demo: "+format, args...) }
	if time.Now().After(d.Expires) {
		s.mu.Lock()
		s.demo = nil
		s.mu.Unlock()
		if d.notify != nil {
			d.notify("Stopped watching for the " + d.TargetName + " to be opened; ask again when you want to show it.")
		}
		return false
	}
	obs.StaticOnly = true
	var newWindow *Instance
	for _, w := range s.NewEvaluator(obs).Evaluate(ctx, CWindow, 12) {
		if !w.Identified {
			continue
		}
		known := false
		for _, k := range d.Windows {
			if w.Rect.IoU(k) >= 0.3 || k.ContainsRect(w.Rect) {
				known = true
				break
			}
		}
		if !known && (newWindow == nil || w.Rect.Area() > newWindow.Rect.Area()) {
			newWindow = w
		}
	}
	obs.StaticOnly = false
	if newWindow == nil {
		return false
	}
	if cursorFn == nil {
		demoDebug("no cursor function")
		return false
	}
	cur, ok := cursorFn()
	if !ok {
		demoDebug("no cursor position")
		return false
	}
	demoDebug("new window %+v, cursor %v, %d candidates", newWindow.Rect, cur, len(d.Candidates))
	for _, cand := range d.Candidates {
		if !cand.Pad(6).ContainsPoint(cur.X, cur.Y) {
			continue
		}
		px := &Pixels{obs: obs, prober: "pixel.prototype"}
		_, _ = s.CapturePrototype(d.Target, px, cand.Clamp(obs.W, obs.H))
		_, _ = s.CapturePrototype(d.Target, px, newWindow.Rect)
		_ = s.Flush()
		s.mu.Lock()
		s.demo = nil
		s.mu.Unlock()
		logf("learned from demonstration: %s is at %v, its window at %v", d.Target, cand, newWindow.Rect)
		if d.notify != nil {
			d.notify(fmt.Sprintf("Learned from your demonstration: what you clicked at %v is the %s, and the window it opened is known too. Ask again and it will be opened for you.", cand, d.TargetName))
		}
		return true
	}
	if d.notify != nil {
		d.notify(fmt.Sprintf("A window appeared, but the cursor was not on any of the candidates for the %s; still watching.", d.TargetName))
		s.mu.Lock()
		d.Windows = append(d.Windows, newWindow.Rect)
		s.mu.Unlock()
	}
	return false
}
