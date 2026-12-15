package conceptspace

import (
	"encoding/json"
	"time"
)

// Learned holds environment-specific outcome counts for one (edge, prober)
// pair. The effective probability of an edge is a Beta-style posterior:
// (priorStrength*p + successes) / (priorStrength + successes + failures).
type Learned struct {
	Successes float64   `json:"successes"`
	Failures  float64   `json:"failures"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PriorStrength is the weight of the seeded probability against observations.
const PriorStrength = 20.0

// Ratio returns successes/(successes+failures) (0 with no observations).
func (l Learned) Ratio() float64 {
	n := l.Successes + l.Failures
	if n <= 0 {
		return 0
	}
	return l.Successes / n
}

// Count returns the number of observations.
func (l Learned) Count() float64 { return l.Successes + l.Failures }

// ProberScore accumulates hit/miss statistics of a prober for a concept.
type ProberScore struct {
	ProberID     string        `json:"proberId"`
	ConceptID    string        `json:"conceptId"`
	Source       string        `json:"source"` // "runtime" or "benchmark"
	TP           int           `json:"tp"`
	FP           int           `json:"fp"`
	FN           int           `json:"fn"`
	Runs         int           `json:"runs"`
	TotalLatency time.Duration `json:"totalLatency"`
	Samples      int           `json:"samples"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// Precision returns TP/(TP+FP).
func (s ProberScore) Precision() float64 {
	if s.TP+s.FP == 0 {
		return 0
	}
	return float64(s.TP) / float64(s.TP+s.FP)
}

// Recall returns TP/(TP+FN).
func (s ProberScore) Recall() float64 {
	if s.TP+s.FN == 0 {
		return 0
	}
	return float64(s.TP) / float64(s.TP+s.FN)
}

// F1 returns the harmonic mean of precision and recall.
func (s ProberScore) F1() float64 {
	p, r := s.Precision(), s.Recall()
	if p+r == 0 {
		return 0
	}
	return 2 * p * r / (p + r)
}

// AvgLatency returns the mean latency per run.
func (s ProberScore) AvgLatency() time.Duration {
	if s.Runs == 0 {
		return 0
	}
	return s.TotalLatency / time.Duration(s.Runs)
}

// MarshalLatency is a helper for JSON consumers that want milliseconds.
func (s ProberScore) MarshalLatency() float64 {
	return float64(s.AvgLatency().Microseconds()) / 1000.0
}

// EpisodeRecord is the persisted summary of one engine run.
type EpisodeRecord struct {
	ID        string          `json:"id"`
	TaskID    string          `json:"taskId"`
	Target    string          `json:"target"`
	Action    string          `json:"action"`
	Status    string          `json:"status"`
	Attempts  int             `json:"attempts"`
	StartedAt time.Time       `json:"startedAt"`
	EndedAt   time.Time       `json:"endedAt"`
	Duration  time.Duration   `json:"duration"`
	Detail    json.RawMessage `json:"detail,omitempty"`
}

// Store persists the concept graph and everything learned about an
// environment. The engine keeps the graph in memory; the store is the
// durable graph database behind it.
type Store interface {
	Close() error

	// SaveCatalog upserts the concepts and edges of the seeded graph.
	SaveCatalog(g *Graph) error

	// Learned weights, scoped per environment.
	LoadLearned(env string) (map[string]Learned, error)
	SaveLearned(env, key string, l Learned) error

	// Environment statistics (observed frequencies that keep the
	// configuration fluid).
	LoadEnvStats(env string) (map[string]float64, error)
	SaveEnvStat(env, key string, value float64) error

	// Prober scores from runtime outcomes and benchmarks.
	LoadScores() ([]ProberScore, error)
	SaveScore(s ProberScore) error

	// Episode history (efficiency of configurations over time).
	AppendEpisode(ep EpisodeRecord) error
	ListEpisodes(limit int) ([]EpisodeRecord, error)

	// Learned pixel prototypes of concepts.
	SavePrototype(env string, pt Prototype) error
	LoadPrototypes(env string) ([]Prototype, error)
}
