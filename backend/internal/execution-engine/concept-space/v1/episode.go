package conceptspace

import (
	"time"
)

// Engine identity.
const (
	EngineName        = "Concept space"
	EngineFullName    = "Probabilistic concept space"
	EngineVersion     = "1"
	EngineDescription = "Recognizes concepts through a probabilistic requirement chain of local probers (pixels, OCR, X11), acts on them and learns from every outcome."
)

// EngineInfo identifies the engine in snapshots.
type EngineInfo struct {
	Name     string `json:"name"`
	FullName string `json:"fullName"`
	Version  string `json:"version"`
}

// Engine phases.
const (
	PhaseResolve  = "resolve"
	PhaseObserve  = "observe"
	PhaseRecognze = "recognize"
	PhaseAct      = "act"
	PhaseVerify   = "verify"
	PhaseLearn    = "learn"
	PhaseDone     = "done"
	PhaseIdle     = "idle"
)

// Resolution is the result of mapping a request to a target concept and an
// action: the object of the request and what should happen to it.
type Resolution struct {
	ConceptID   string         `json:"conceptId"`
	ConceptName string         `json:"conceptName"`
	ActionID    string         `json:"actionId"`
	ActionName  string         `json:"actionName"`
	By          string         `json:"by"` // "local" or "llm"
	Confidence  float64        `json:"confidence"`
	Tokens      []string       `json:"tokens,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	Params      map[string]any `json:"params,omitempty"` // key, mods, text named by the request
	ActOn       string         `json:"actOn,omitempty"`  // concept acted on when it differs from the named one
}

// Attempt is one try of acting on a recognized instance and verifying the
// expected outcome. Failed attempts are kept with the reason they failed so
// successful and failed branches can both be reused later.
type Attempt struct {
	Index      int          `json:"index"`
	InstanceID string       `json:"instanceId"`
	Rect       Rect         `json:"rect"`
	Posterior  float64      `json:"posterior"`
	ActionID   string       `json:"actionId"`
	At         time.Time    `json:"at"`
	Outcome    string       `json:"outcome"` // met | missed | error
	Note       string       `json:"note,omitempty"`
	Chain      []*ChainItem `json:"chain,omitempty"`
	LatencyMs  int64        `json:"latencyMs"` // action to verification
}

// ExpectationState tracks one expected consequence of an action over time.
type ExpectationState struct {
	ConceptID   string    `json:"conceptId"`
	ConceptName string    `json:"conceptName"`
	Relation    string    `json:"relation,omitempty"`
	Gone        bool      `json:"gone,omitempty"` // the concept must have disappeared
	MinMs       int64     `json:"minMs"`
	MaxMs       int64     `json:"maxMs"`
	Status      string    `json:"status"` // pending | waiting | met | missed
	ActualMs    int64     `json:"actualMs"`
	Posterior   float64   `json:"posterior"`
	Rect        Rect      `json:"rect"`
	Test        *TestView `json:"test,omitempty"` // sequential confirmation state
	Polls       int       `json:"polls"`
}

// TimelineEvent is a dated step of an episode; expectation events carry the
// time window they were expected in and the time they actually took.
type TimelineEvent struct {
	Seq         int       `json:"seq"`
	At          time.Time `json:"at"`
	OffsetMs    int64     `json:"offsetMs"`
	Type        string    `json:"type"`
	Concept     string    `json:"concept,omitempty"`
	Prober      string    `json:"prober,omitempty"`
	Note        string    `json:"note,omitempty"`
	ExpectMinMs int64     `json:"expectMinMs,omitempty"`
	ExpectMaxMs int64     `json:"expectMaxMs,omitempty"`
	ActualMs    int64     `json:"actualMs,omitempty"`
}

// Episode is one engine run: the request, how it was conceptualized, what
// was recognized, which actions were tried and what came of them.
type Episode struct {
	ID           string              `json:"id"`
	TaskID       string              `json:"taskId"`
	Request      string              `json:"request"`
	Phase        string              `json:"phase"`
	Outcome      string              `json:"outcome"`
	Summary      string              `json:"summary"`
	StartedAt    time.Time           `json:"startedAt"`
	UpdatedAt    time.Time           `json:"updatedAt"`
	Target       *Resolution         `json:"target,omitempty"`
	Attempts     []Attempt           `json:"attempts"`
	Plans        []Plan              `json:"plans,omitempty"`
	Expectations []*ExpectationState `json:"expectations"`
	OnScreen     []*Instance         `json:"onScreen"`
	Instances    []*Instance         `json:"instances"`
	Chain        []*ChainItem        `json:"chain"`
	Frame        *FrameInfo          `json:"frame,omitempty"`
	Timeline     []TimelineEvent     `json:"timeline"`
	LLMRequests  int                 `json:"llmRequests"`
}

// ScoreView is a compact prober score.
type ScoreView struct {
	TP        int     `json:"tp"`
	FP        int     `json:"fp"`
	FN        int     `json:"fn"`
	Precision float64 `json:"precision"`
	Recall    float64 `json:"recall"`
	F1        float64 `json:"f1"`
	Samples   int     `json:"samples"`
}

func scoreView(s *ProberScore) *ScoreView {
	if s == nil || (s.TP+s.FP+s.FN) == 0 {
		return nil
	}
	return &ScoreView{TP: s.TP, FP: s.FP, FN: s.FN, Precision: round(s.Precision(), 3), Recall: round(s.Recall(), 3), F1: round(s.F1(), 3), Samples: s.Samples}
}

// ProberView describes a prober for the UI.
type ProberView struct {
	ID           string     `json:"id"`
	Kind         string     `json:"kind"`
	Description  string     `json:"description"`
	Concepts     []string   `json:"concepts"`
	Runs         int        `json:"runs"`
	AvgLatencyMs float64    `json:"avgLatencyMs"`
	Hits         int        `json:"hits"`
	Runtime      *ScoreView `json:"runtime,omitempty"`
	Benchmark    *ScoreView `json:"benchmark,omitempty"`
}

// BeliefView is a fluid probability: a learned edge or an observed frequency.
type BeliefView struct {
	Kind      string  `json:"kind"` // edge | stat
	Key       string  `json:"key"`
	From      string  `json:"from,omitempty"`
	To        string  `json:"to,omitempty"`
	FromName  string  `json:"fromName,omitempty"`
	ToName    string  `json:"toName,omitempty"`
	Relation  string  `json:"relation,omitempty"`
	P         float64 `json:"p"`
	PBase     float64 `json:"pBase"`
	Successes float64 `json:"successes,omitempty"`
	Failures  float64 `json:"failures,omitempty"`
}

// Snapshot is the complete live state of the engine for the UI.
type Snapshot struct {
	Engine     EngineInfo     `json:"engine"`
	Env        string         `json:"env"`
	Phase      string         `json:"phase"`
	UpdatedAt  time.Time      `json:"updatedAt"`
	Concepts   int            `json:"concepts"`
	Edges      int            `json:"edges"`
	Task       *Episode       `json:"task"`
	Frame      *FrameInfo     `json:"frame"`
	OnScreen   []*Instance    `json:"onScreen"`
	Probers    []ProberView   `json:"probers"`
	Beliefs    []BeliefView   `json:"beliefs"`
	Entropy    *EntropyReport `json:"entropy,omitempty"` // latest whole-screen entropy map
	Foci       []Focus        `json:"foci,omitempty"`    // region watchers and their frequencies
	Prototypes int            `json:"prototypes"`        // learned pixel patterns
	Memory     *MemoryView    `json:"memory,omitempty"`  // working concept memory & world timeline
	Thresholds struct {
		Identify float64 `json:"identify"`
		Hard     float64 `json:"hard"`
	} `json:"thresholds"`
}
