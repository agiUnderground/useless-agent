package conceptspace

import (
	"context"
	"image"
	"os"
	"testing"
	"time"
)

func TestZZGate(t *testing.T) {
	f, err := os.Open("/tmp/kde-app-shot.png")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	img, _, _ := image.Decode(f)
	s, _ := Open(":memory:", "1920x1080")
	defer s.Close()
	s.graph.SetDE("kde")
	for i := 0; i < 2; i++ {
		obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
		for _, c := range s.graph.Concepts() {
			if c.Salient && !c.Hidden && len(s.graph.AnchorConcepts(c.ID)) > 0 {
				s.NewEvaluator(obs).Evaluate(context.Background(), c.ID, 8)
			}
		}
		s.ObserveEnv(obs)
		time.Sleep(10 * time.Millisecond)
	}
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	count := map[string]int{}
	for _, c := range s.graph.Concepts() {
		if c.Salient && !c.Hidden && len(s.graph.AnchorConcepts(c.ID)) > 0 {
			for _, inst := range s.NewEvaluator(obs).Evaluate(context.Background(), c.ID, 8) {
				if inst.Identified {
					count[inst.ConceptID]++
					if inst.ConceptID == "desktop.label" || inst.ConceptID == "desktop.icon" {
						t.Logf("GATE %s rect=%+v", inst.ConceptID, inst.Rect)
					}
				}
			}
		}
	}
	t.Logf("GATE identified=%v", count)
}
