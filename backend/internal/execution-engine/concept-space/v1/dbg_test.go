package conceptspace

import (
	"context"
	"image"
	"image/png"
	"os"
	"testing"
)

func TestDbgDemoLive(t *testing.T) {
	sp := newTestSpace(t)
	sp.SetCursorFunc(func() (image.Point, bool) { return image.Pt(887, 1055), true })
	var notes []string
	sp.RequestDemonstration("desktop.terminal", []Rect{{866, 1031, 908, 1080}}, nil, func(s string) { notes = append(notes, s) })
	f, err := os.Open("/tmp/cs/term2.png")
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Skip(err)
	}
	obs := sp.NewObservation(img, "", image.Pt(887, 1055), true, 0)
	_ = sp.ensureEvidence(context.Background(), obs, "desktop.window", 0)
	for _, w := range sp.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 12) {
		t.Logf("window %+v p=%.3f ident=%v anchor=%s", w.Rect, w.Posterior, w.Identified, w.Anchor.ProberID)
	}
	obs.StaticOnly = true
	for _, w := range sp.NewEvaluator(obs).Evaluate(context.Background(), CWindow, 12) {
		t.Logf("static window %+v p=%.3f ident=%v", w.Rect, w.Posterior, w.Identified)
	}
	obs.StaticOnly = false
	learned := sp.CheckDemonstration(context.Background(), obs)
	t.Logf("learned=%v notes=%v prototypes=%d", learned, notes, sp.countPrototypes("desktop.terminal"))
}
