package conceptspace

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LabeledSample is a screenshot with the expected boxes of concepts.
type LabeledSample struct {
	Name   string
	Image  image.Image
	Labels map[string][]Rect
}

// SampleSet is a collection of labeled samples.
type SampleSet struct {
	Samples []LabeledSample
}

// LoadSamples reads a sample directory: PNG files plus a labels.json of the
// form {"samples":[{"image":"a.png","labels":{"desktop.panel":[{"x0":0,"y0":0,"x1":1920,"y1":27}]}}]}.
func LoadSamples(dir string) (*SampleSet, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "labels.json"))
	if err != nil {
		return nil, fmt.Errorf("read labels.json: %w", err)
	}
	var spec struct {
		Samples []struct {
			Image  string            `json:"image"`
			Labels map[string][]Rect `json:"labels"`
		} `json:"samples"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, fmt.Errorf("parse labels.json: %w", err)
	}
	set := &SampleSet{}
	for _, s := range spec.Samples {
		f, err := os.Open(filepath.Join(dir, s.Image))
		if err != nil {
			return nil, err
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("decode %s: %w", s.Image, err)
		}
		if len(s.Labels) == 0 {
			for concept, boxes := range labelsFromFilename(s.Image) {
				s.Labels[concept] = boxes
			}
		}
		set.Samples = append(set.Samples, LabeledSample{Name: strings.TrimSuffix(s.Image, filepath.Ext(s.Image)), Image: img, Labels: s.Labels})
	}
	return set, nil
}

// labelsFromFilename is reserved for convention-based labels; samples use labels.json.
func labelsFromFilename(string) map[string][]Rect { return nil }

// BenchmarkProbers runs every prober that can produce evidence for the
// labeled concepts and scores its predictions against the labels
// (IoU >= 0.3 counts as a hit). Scores are persisted with source "benchmark".
func (s *Space) BenchmarkProbers(ctx context.Context, set *SampleSet) ([]ProberScore, error) {
	acc := map[string]*ProberScore{}
	runs := map[string]int{}
	for _, sample := range set.Samples {
		obs := NewObservation(0, sample.Image, nil)
		for conceptID := range sample.Labels {
			if err := s.ensureEvidence(ctx, obs, conceptID, 0); err != nil && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			preds := obs.Evidence(conceptID)
			labels := append([]Rect(nil), sample.Labels[conceptID]...)
			// Greedy matching: best IoU first.
			type pair struct {
				i, j   int
				iou    float64
				prober string
			}
			var pairs []pair
			for i, p := range preds {
				for j, l := range labels {
					if iou := p.Rect.IoU(l); iou >= 0.3 {
						pairs = append(pairs, pair{i, j, iou, p.ProberID})
					}
				}
			}
			sort.Slice(pairs, func(a, b int) bool { return pairs[a].iou > pairs[b].iou })
			matchedPred := map[int]bool{}
			matchedLabel := map[int]bool{}
			for _, pr := range pairs {
				if matchedPred[pr.i] || matchedLabel[pr.j] {
					continue
				}
				matchedPred[pr.i] = true
				matchedLabel[pr.j] = true
				sc := accFor(acc, pr.prober, conceptID)
				sc.TP++
			}
			for i, p := range preds {
				if !matchedPred[i] {
					accFor(acc, p.ProberID, conceptID).FP++
				}
			}
			for j := range labels {
				if !matchedLabel[j] {
					// A missed label counts against every prober of the concept.
					for _, pid := range proberIDsFor(s, conceptID) {
						accFor(acc, pid, conceptID).FN++
					}
				}
			}
		}
		for _, run := range obs.Runs() {
			runs[run.ProberID+"|"+run.ConceptID] += int(run.LatencyMs)
			accFor(acc, run.ProberID, run.ConceptID).Runs++
		}
	}
	var out []ProberScore
	for key, sc := range acc {
		parts := strings.SplitN(key, "|", 2)
		sc.Samples = len(set.Samples)
		sc.TotalLatency = time.Duration(runs[key]) * time.Millisecond
		if err := s.store.SaveScore(*sc); err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.scores[scoreKey(parts[0], parts[1], "benchmark")] = *sc
		s.mu.Unlock()
		out = append(out, *sc)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProberID != out[j].ProberID {
			return out[i].ProberID < out[j].ProberID
		}
		return out[i].ConceptID < out[j].ConceptID
	})
	return out, nil
}

func accFor(acc map[string]*ProberScore, prober, concept string) *ProberScore {
	key := prober + "|" + concept
	sc := acc[key]
	if sc == nil {
		sc = &ProberScore{ProberID: prober, ConceptID: concept, Source: "benchmark", UpdatedAt: time.Now()}
		acc[key] = sc
	}
	return sc
}

// proberIDsFor lists the probers of a concept and of the concepts that scope them.
func proberIDsFor(s *Space, conceptID string) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(id string, depth int)
	walk = func(id string, depth int) {
		if depth > 6 {
			return
		}
		c, ok := s.graph.Get(id)
		if !ok {
			return
		}
		for _, pid := range c.Probers {
			if !seen[pid] {
				seen[pid] = true
				out = append(out, pid)
			}
			if p := s.registry.Get(pid); p != nil && len(p.Needs()) > 0 {
				walk(p.Needs()[0], depth+1)
			}
		}
		for _, aid := range s.graph.AnchorConcepts(id) {
			if aid != id {
				walk(aid, depth+1)
			}
		}
	}
	walk(conceptID, 0)
	return out
}

// FormatScoreTable renders benchmark scores as an aligned text table.
func FormatScoreTable(scores []ProberScore) string {
	var b strings.Builder
	b.WriteString("PROBER            CONCEPT                       TP    FP    FN  PREC   REC     F1   AVG(ms)  SAMPLES\n")
	for _, sc := range scores {
		fmt.Fprintf(&b, "%-17s %-28s %4d %5d %5d  %.3f  %.3f  %.3f  %7.1f  %6d\n",
			sc.ProberID, sc.ConceptID, sc.TP, sc.FP, sc.FN, sc.Precision(), sc.Recall(), sc.F1(), float64(sc.AvgLatency().Microseconds())/1000, sc.Samples)
	}
	return b.String()
}
