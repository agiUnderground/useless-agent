package conceptspace

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
)

// HealthReport summarizes engine-internal resource usage and self-healing
// activity (for engine self-monitoring, not user clutter).
type HealthReport struct {
	HeapAllocMB    uint64    `json:"heapAllocMB"`
	Goroutines     int       `json:"goroutines"`
	FramesKept     int       `json:"framesKept"`
	MemoryEntities int       `json:"memoryEntities"`
	MemoryFacts    int       `json:"memoryFacts"`
	ProberPanics   int64     `json:"proberPanics"`
	HealCount      int64     `json:"healCount"`
	LastHealAt     time.Time `json:"lastHealAt,omitempty"`
}

var (
	proberPanicCount atomic.Int64
	healCount        atomic.Int64
)

// safeProbe runs a prober with panic recovery so an unexpected pixel/slice
// panic in any local prober never crashes the backend server or aborts a task.
func safeProbe(p Prober, ctx context.Context, obs *Observation, px *Pixels, scope Scope) (evs []*Evidence, err error) {
	defer func() {
		if r := recover(); r != nil {
			proberPanicCount.Add(1)
			logf("self-heal: prober %s panicked and was recovered: %v", p.ID(), r)
			evs = nil
			err = fmt.Errorf("prober %s recovered from panic: %v", p.ID(), r)
		}
	}()
	return p.Probe(ctx, obs, px, scope)
}

// Health returns a lightweight snapshot of the engine's resource usage.
func (s *Space) Health() HealthReport {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s.mu.RLock()
	frames := len(s.frames)
	s.mu.RUnlock()
	ents, facts := 0, 0
	if s.memory != nil {
		s.memory.mu.RLock()
		ents = len(s.memory.entities)
		facts = len(s.memory.facts)
		s.memory.mu.RUnlock()
	}
	return HealthReport{
		HeapAllocMB:    ms.HeapAlloc / (1024 * 1024),
		Goroutines:     runtime.NumGoroutine(),
		FramesKept:     frames,
		MemoryEntities: ents,
		MemoryFacts:    facts,
		ProberPanics:   proberPanicCount.Load(),
		HealCount:      healCount.Load(),
	}
}

// SelfHeal trims stale frame references, expired working-memory facts, and
// excess gone entities so long-running sessions stay bounded in memory and
// never leak.
func (s *Space) SelfHeal() bool {
	if s == nil {
		return false
	}
	healed := false
	s.mu.Lock()
	// Break any lingering prev pointer on the oldest frame in the ring so GC
	// can reclaim old RGBA buffers immediately.
	if len(s.frames) > s.config.FrameRing {
		s.frames = s.frames[len(s.frames)-s.config.FrameRing:]
		healed = true
	}
	if len(s.frames) > 0 && s.frames[0].prev != nil {
		s.frames[0].prev = nil
		healed = true
	}
	s.mu.Unlock()

	if s.memory != nil {
		now := time.Now()
		s.memory.mu.Lock()
		for k, f := range s.memory.facts {
			if !f.ExpiresAt.IsZero() && now.After(f.ExpiresAt) {
				delete(s.memory.facts, k)
				healed = true
			}
		}
		// Drop gone entities older than 10 minutes to keep working memory crisp.
		for id, e := range s.memory.entities {
			if e.State == "gone" && now.Sub(e.LastSeen) > 10*time.Minute {
				delete(s.memory.entities, id)
				healed = true
			}
		}
		s.memory.pruneEntitiesLocked()
		s.memory.mu.Unlock()
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if ms.HeapAlloc > 512*1024*1024 {
		// High-water mark: drop all but the latest frame to reclaim memory fast.
		s.mu.Lock()
		if len(s.frames) > 1 {
			s.frames = s.frames[len(s.frames)-1:]
			s.frames[0].prev = nil
			healed = true
		}
		s.mu.Unlock()
		runtime.GC()
	}
	if healed {
		healCount.Add(1)
	}
	return healed
}
