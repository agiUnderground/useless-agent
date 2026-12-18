package conceptspace

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// TrackedConcept is a concept instance tracked across frames and tasks in
// working memory (pure symbolic/spatial state — never raw images).
type TrackedConcept struct {
	ID          string         `json:"id"`
	ConceptID   string         `json:"conceptId"`
	ConceptName string         `json:"conceptName"`
	Rect        Rect           `json:"rect"`
	PrevRect    Rect           `json:"prevRect,omitempty"`
	Posterior   float64        `json:"posterior"`
	State       string         `json:"state"` // present | gone
	FirstSeen   time.Time      `json:"firstSeen"`
	LastSeen    time.Time      `json:"lastSeen"`
	LastChanged time.Time      `json:"lastChanged"`
	SeenCount   int            `json:"seenCount"`
	Label       string         `json:"label,omitempty"`
	Meta        map[string]any `json:"meta,omitempty"`
}

// MemoryFact is a compact, timestamped fact the engine knows about the current
// desktop session (installed programs, last opened app, last created folder,
// last found files, detected DE, etc.).
type MemoryFact struct {
	Key        string    `json:"key"`
	ConceptID  string    `json:"conceptId,omitempty"`
	Value      any       `json:"value"`
	Confidence float64   `json:"confidence"`
	Source     string    `json:"source"` // observe | probe | action | user
	UpdatedAt  time.Time `json:"updatedAt"`
	ExpiresAt  time.Time `json:"expiresAt,omitempty"`
}

// WorldEvent is a structured, causally-linked entry in the cross-episode world
// timeline (concept appeared/moved/disappeared, action taken, fact learned).
type WorldEvent struct {
	Seq         int64     `json:"seq"`
	At          time.Time `json:"at"`
	Kind        string    `json:"kind"` // appeared | disappeared | moved | resized | action | fact | goal-met | goal-missed | task-start | task-end
	ConceptID   string    `json:"conceptId,omitempty"`
	ConceptName string    `json:"conceptName,omitempty"`
	EntityID    string    `json:"entityId,omitempty"`
	Rect        *Rect     `json:"rect,omitempty"`
	Summary     string    `json:"summary"`
	CauseSeq    int64     `json:"causeSeq,omitempty"`
	DurationMs  int64     `json:"durationMs,omitempty"`
}

// MemoryView is the compact JSON snapshot of working memory and world timeline
// exposed to the UI and API.
type MemoryView struct {
	Entities []TrackedConcept `json:"entities"`
	Facts    []MemoryFact     `json:"facts"`
	Timeline []WorldEvent     `json:"timeline"`
}

// ConceptMemory holds the engine's live working memory of concepts, facts, and
// the structured world timeline across observations and tasks.
type ConceptMemory struct {
	mu            sync.RWMutex
	entities      map[string]*TrackedConcept
	facts         map[string]MemoryFact
	timeline      []WorldEvent
	nextEntityID  int64
	nextEventSeq  int64
	lastActionSeq int64
	lastActionAt  time.Time
	maxEntities   int
	maxTimeline   int
}

// NewConceptMemory creates a bounded working memory for a Space.
func NewConceptMemory() *ConceptMemory {
	return &ConceptMemory{
		entities:    map[string]*TrackedConcept{},
		facts:       map[string]MemoryFact{},
		maxEntities: 64,
		maxTimeline: 160,
	}
}

// SyncObservation updates tracked concept entities from a full observation's
// identified instances, emitting structured appeared/moved/resized/disappeared
// events on the world timeline.
func (m *ConceptMemory) SyncObservation(at time.Time, instances []*Instance, g *Graph) {
	if m == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	cause := m.recentActionCauseLocked(at)
	matched := map[string]bool{}

	for _, inst := range instances {
		if inst == nil || !inst.Identified {
			continue
		}
		var best *TrackedConcept
		bestScore := 0.0
		for _, ent := range m.entities {
			if matched[ent.ID] || ent.ConceptID != inst.ConceptID {
				continue
			}
			// Prefer matching already-present entities with spatial overlap or proximity.
			iou := ent.Rect.IoU(inst.Rect)
			score := iou
			if ent.State == "present" {
				score += 0.2
			}
			if iou < 0.25 && ent.State == "present" {
				// Allow matching a moved window/element of the same concept if similar size.
				dw := abs64(ent.Rect.W() - inst.Rect.W())
				dh := abs64(ent.Rect.H() - inst.Rect.H())
				if ent.Rect.W() > 0 && ent.Rect.H() > 0 && dw <= ent.Rect.W()/5 && dh <= ent.Rect.H()/5 {
					score = 0.25
				} else {
					continue
				}
			} else if iou < 0.25 {
				continue
			}
			if score > bestScore {
				bestScore = score
				best = ent
			}
		}

		if best != nil {
			matched[best.ID] = true
			wasGone := best.State != "present"
			dx := abs64(best.Rect.X0 - inst.Rect.X0)
			dy := abs64(best.Rect.Y0 - inst.Rect.Y0)
			dw := abs64(best.Rect.W() - inst.Rect.W())
			dh := abs64(best.Rect.H() - inst.Rect.H())
			moved := dx > 18 || dy > 18
			resized := dw > 24 || dh > 24

			best.PrevRect = best.Rect
			best.Rect = inst.Rect
			best.Posterior = round(inst.Posterior, 3)
			best.State = "present"
			best.LastSeen = at
			best.SeenCount++
			if wasGone {
				best.LastChanged = at
				rc := inst.Rect
				m.appendEventLocked(WorldEvent{
					At: at, Kind: "appeared", ConceptID: best.ConceptID, ConceptName: best.ConceptName,
					EntityID: best.ID, Rect: &rc, CauseSeq: cause,
					Summary: fmt.Sprintf("%s reappeared at (%d,%d)", best.ConceptName, rc.X0, rc.Y0),
				})
			} else if resized {
				best.LastChanged = at
				rc := inst.Rect
				m.appendEventLocked(WorldEvent{
					At: at, Kind: "resized", ConceptID: best.ConceptID, ConceptName: best.ConceptName,
					EntityID: best.ID, Rect: &rc, CauseSeq: cause,
					Summary: fmt.Sprintf("%s resized to %dx%d", best.ConceptName, rc.W(), rc.H()),
				})
			} else if moved {
				best.LastChanged = at
				rc := inst.Rect
				m.appendEventLocked(WorldEvent{
					At: at, Kind: "moved", ConceptID: best.ConceptID, ConceptName: best.ConceptName,
					EntityID: best.ID, Rect: &rc, CauseSeq: cause,
					Summary: fmt.Sprintf("%s moved to (%d,%d)", best.ConceptName, rc.X0, rc.Y0),
				})
			}
			continue
		}

		// New concept entity appeared.
		m.nextEntityID++
		id := fmt.Sprintf("mem-%d", m.nextEntityID)
		ent := &TrackedConcept{
			ID:          id,
			ConceptID:   inst.ConceptID,
			ConceptName: inst.ConceptName,
			Rect:        inst.Rect,
			Posterior:   round(inst.Posterior, 3),
			State:       "present",
			FirstSeen:   at,
			LastSeen:    at,
			LastChanged: at,
			SeenCount:   1,
		}
		m.entities[id] = ent
		matched[id] = true
		rc := inst.Rect
		m.appendEventLocked(WorldEvent{
			At: at, Kind: "appeared", ConceptID: ent.ConceptID, ConceptName: ent.ConceptName,
			EntityID: ent.ID, Rect: &rc, CauseSeq: cause,
			Summary: fmt.Sprintf("%s appeared at (%d,%d %dx%d)", ent.ConceptName, rc.X0, rc.Y0, rc.W(), rc.H()),
		})
	}

	// Mark previously present entities not seen in this full observation as gone.
	for _, ent := range m.entities {
		if ent.State == "present" && !matched[ent.ID] {
			ent.State = "gone"
			ent.LastChanged = at
			rc := ent.Rect
			m.appendEventLocked(WorldEvent{
				At: at, Kind: "disappeared", ConceptID: ent.ConceptID, ConceptName: ent.ConceptName,
				EntityID: ent.ID, Rect: &rc, CauseSeq: cause,
				Summary: fmt.Sprintf("%s gone (was at %d,%d)", ent.ConceptName, rc.X0, rc.Y0),
			})
		}
	}
	m.pruneEntitiesLocked()
}

// RecordAction logs an action on the world timeline and marks it as the active
// causal anchor for subsequent screen transitions.
func (m *ConceptMemory) RecordAction(conceptID, conceptName, summary string) int64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	seq := m.appendEventLocked(WorldEvent{
		At: now, Kind: "action", ConceptID: conceptID, ConceptName: conceptName, Summary: summary,
	})
	m.lastActionSeq = seq
	m.lastActionAt = now
	return seq
}

// RecordEvent logs a structured event (task-start, task-end, goal-met, goal-missed).
func (m *ConceptMemory) RecordEvent(kind, conceptID, conceptName, summary string, durMs int64) int64 {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	cause := int64(0)
	if kind == "goal-met" || kind == "goal-missed" {
		cause = m.recentActionCauseLocked(now)
	}
	return m.appendEventLocked(WorldEvent{
		At: now, Kind: kind, ConceptID: conceptID, ConceptName: conceptName,
		Summary: summary, CauseSeq: cause, DurationMs: durMs,
	})
}

// SetFact stores or updates a lightweight symbolic fact in working memory.
func (m *ConceptMemory) SetFact(key, conceptID string, value any, conf float64, source string, ttl time.Duration) {
	if m == nil || key == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var exp time.Time
	if ttl > 0 {
		exp = now.Add(ttl)
	}
	prev, existed := m.facts[key]
	fact := MemoryFact{
		Key: key, ConceptID: conceptID, Value: value,
		Confidence: round(conf, 3), Source: source, UpdatedAt: now, ExpiresAt: exp,
	}
	m.facts[key] = fact
	if !existed || fmt.Sprint(prev.Value) != fmt.Sprint(value) {
		m.appendEventLocked(WorldEvent{
			At: now, Kind: "fact", ConceptID: conceptID,
			Summary: fmt.Sprintf("%s = %v", key, value),
		})
	}
	if len(m.facts) > 128 {
		// Drop oldest fact.
		var oldKey string
		var oldAt time.Time
		for k, f := range m.facts {
			if oldKey == "" || f.UpdatedAt.Before(oldAt) {
				oldKey, oldAt = k, f.UpdatedAt
			}
		}
		delete(m.facts, oldKey)
	}
}

// GetFact returns a non-expired fact from working memory.
func (m *ConceptMemory) GetFact(key string) (MemoryFact, bool) {
	if m == nil || key == "" {
		return MemoryFact{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	f, ok := m.facts[key]
	if !ok {
		return MemoryFact{}, false
	}
	if !f.ExpiresAt.IsZero() && time.Now().After(f.ExpiresAt) {
		return MemoryFact{}, false
	}
	return f, true
}

// Present returns currently present tracked entities matching conceptID (or IsA).
func (m *ConceptMemory) Present(conceptID string, g *Graph) []TrackedConcept {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []TrackedConcept
	for _, ent := range m.entities {
		if ent.State != "present" {
			continue
		}
		if ent.ConceptID == conceptID || (g != nil && g.IsA(ent.ConceptID, conceptID)) {
			out = append(out, *ent)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastSeen.After(out[j].LastSeen) })
	return out
}

// Remembered returns the most recently seen tracked entity for conceptID.
func (m *ConceptMemory) Remembered(conceptID string, g *Graph) *TrackedConcept {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	var best *TrackedConcept
	for _, ent := range m.entities {
		if ent.ConceptID != conceptID && (g == nil || !g.IsA(ent.ConceptID, conceptID)) {
			continue
		}
		if best == nil || (ent.State == "present" && best.State != "present") ||
			(ent.State == best.State && ent.LastSeen.After(best.LastSeen)) {
			cp := *ent
			best = &cp
		}
	}
	return best
}

// Snapshot returns a compact copy of working memory for API/UI inspection.
func (m *ConceptMemory) Snapshot() *MemoryView {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	ents := make([]TrackedConcept, 0, len(m.entities))
	for _, e := range m.entities {
		ents = append(ents, *e)
	}
	sort.SliceStable(ents, func(i, j int) bool {
		if (ents[i].State == "present") != (ents[j].State == "present") {
			return ents[i].State == "present"
		}
		return ents[i].LastSeen.After(ents[j].LastSeen)
	})
	if len(ents) > 32 {
		ents = ents[:32]
	}
	facts := make([]MemoryFact, 0, len(m.facts))
	for _, f := range m.facts {
		if !f.ExpiresAt.IsZero() && now.After(f.ExpiresAt) {
			continue
		}
		facts = append(facts, f)
	}
	sort.SliceStable(facts, func(i, j int) bool { return facts[i].UpdatedAt.After(facts[j].UpdatedAt) })
	if len(facts) > 32 {
		facts = facts[:32]
	}
	tl := m.timeline
	if len(tl) > 60 {
		tl = tl[len(tl)-60:]
	}
	tlCopy := make([]WorldEvent, len(tl))
	copy(tlCopy, tl)
	return &MemoryView{Entities: ents, Facts: facts, Timeline: tlCopy}
}

func (m *ConceptMemory) recentActionCauseLocked(at time.Time) int64 {
	if m.lastActionSeq > 0 && !m.lastActionAt.IsZero() && at.Sub(m.lastActionAt) <= 8*time.Second {
		return m.lastActionSeq
	}
	return 0
}

func (m *ConceptMemory) appendEventLocked(ev WorldEvent) int64 {
	m.nextEventSeq++
	ev.Seq = m.nextEventSeq
	m.timeline = append(m.timeline, ev)
	if len(m.timeline) > m.maxTimeline {
		m.timeline = m.timeline[len(m.timeline)-m.maxTimeline:]
	}
	return ev.Seq
}

func (m *ConceptMemory) pruneEntitiesLocked() {
	if len(m.entities) <= m.maxEntities {
		return
	}
	type pair struct {
		id string
		at time.Time
		on bool
	}
	list := make([]pair, 0, len(m.entities))
	for id, e := range m.entities {
		list = append(list, pair{id: id, at: e.LastSeen, on: e.State == "present"})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].on != list[j].on {
			return !list[i].on // drop gone entities first
		}
		return list[i].at.Before(list[j].at)
	})
	for i := 0; i < len(list)-m.maxEntities; i++ {
		delete(m.entities, list[i].id)
	}
}
