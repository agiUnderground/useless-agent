package conceptspace

import (
	"context"
	"image"
	"os"
	"strings"
	"testing"
)

// tessdataAvailable reports whether Tesseract can run on this machine.
func tessdataAvailable() bool {
	if os.Getenv("TESSDATA_PREFIX") != "" {
		return true
	}
	for _, p := range []string{"/usr/share/tesseract-ocr/5/tessdata/eng.traineddata", "/usr/share/tessdata/eng.traineddata", "/usr/share/tesseract-ocr/4.00/tessdata/eng.traineddata"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// TestRealXFCEProbers runs the pixel probers against a real screenshot of the
// Xfce desktop (regression sample for the scoring harness).
func TestRealXFCEProbers(t *testing.T) {
	s := newTestSpace(t)
	set, err := LoadSamples("testdata/samples")
	if err != nil {
		t.Fatal(err)
	}
	scores, err := s.BenchmarkProbers(context.Background(), set)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + FormatScoreTable(scores))
	byKey := map[string]ProberScore{}
	for _, sc := range scores {
		byKey[sc.ProberID+"|"+sc.ConceptID] = sc
	}
	if sc := byKey["pixel.panel|desktop.panel"]; sc.F1() < 0.9 {
		t.Fatalf("panel score = %+v", sc)
	}
	if sc := byKey["pixel.panel-items|desktop.panel-button"]; sc.F1() < 0.9 {
		t.Fatalf("panel-items score = %+v", sc)
	}
}

// TestRealXFCEApplicationsButton recognizes the applications button on the
// real screenshot end to end (needs Tesseract language data).
func TestRealXFCEApplicationsButton(t *testing.T) {
	if !tessdataAvailable() {
		t.Skip("tesseract language data not available")
	}
	s, err := Open(":memory:", "1920x1080")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	set, err := LoadSamples("testdata/samples")
	if err != nil {
		t.Fatal(err)
	}
	img := set.Samples[0].Image
	obs := s.NewObservation(img, "", image.Pt(960, 540), true, 0)
	insts := s.NewEvaluator(obs).Evaluate(context.Background(), CApplicationsButton, 8)
	var best *Instance
	for _, it := range insts {
		if best == nil || it.Posterior > best.Posterior {
			best = it
		}
	}
	if best == nil || !best.Identified {
		for _, it := range insts {
			t.Logf("candidate %+v p=%.2f identified=%v", it.Rect, it.Posterior, it.Identified)
			for _, c := range it.Chain {
				t.Logf("  %s %s p=%.2f status=%s conf=%.2f note=%s", c.Relation, c.ConceptID, c.P, c.Status, c.Conf, c.Note)
			}
		}
		t.Fatalf("applications button not identified on the real screenshot")
	}
	if best.Rect.X0 > 20 || best.Rect.Y0 > 5 || best.Rect.X1 > 130 || best.Rect.Y1 > 30 {
		t.Fatalf("identified at wrong place: %+v", best.Rect)
	}
	var labelText string
	for _, c := range best.Chain {
		if c.ConceptID == CLabel && len(c.Evidence) > 0 {
			labelText = c.Evidence[0].DetailString("text")
		}
	}
	if !strings.Contains(strings.ToLower(labelText), "applic") {
		t.Fatalf("label evidence = %q", labelText)
	}
	for _, e := range obs.Evidence(CLabel) {
		t.Logf("ocr: %q conf=%.2f rect=%+v ocr=%v", e.DetailString("text"), e.Conf, e.Rect, e.Details["ocrConf"])
	}
}
