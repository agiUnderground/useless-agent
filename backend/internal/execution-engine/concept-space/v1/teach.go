package conceptspace

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// Teaching gives the engine knowledge about an environment from examples:
// a labeled rectangle of a screenshot becomes the pixel prototype of a
// concept ("this icon is the file manager", "this window is the terminal").
// Prototypes are stored per environment and are how a concept that is not on
// screen is found through what represents it. Nothing about a desktop is
// written in code: the engine learns it from examples or from its own
// confirmed experience.

// Teach stores the pixel pattern of a rect of an image as a prototype of a
// concept (its "this is what it looks like" example).
func (s *Space) Teach(conceptID string, img image.Image, r Rect) error {
	if _, ok := s.graph.Get(conceptID); !ok {
		return fmt.Errorf("unknown concept %q", conceptID)
	}
	obs := NewObservation(0, img, nil)
	r = r.Clamp(obs.W, obs.H)
	if r.W() < 4 || r.H() < 4 {
		return fmt.Errorf("rect %v is too small to teach", r)
	}
	px := &Pixels{obs: obs, prober: "pixel.prototype"}
	_, err := s.CapturePrototype(conceptID, px, r)
	return err
}

// TeachFrame teaches from an observation the engine already holds.
func (s *Space) TeachFrame(conceptID string, obs *Observation, r Rect) error {
	if obs == nil {
		return fmt.Errorf("no observation to teach from")
	}
	if _, ok := s.graph.Get(conceptID); !ok {
		return fmt.Errorf("unknown concept %q", conceptID)
	}
	px := &Pixels{obs: obs, prober: "pixel.prototype"}
	_, err := s.CapturePrototype(conceptID, px, r.Clamp(obs.W, obs.H))
	return err
}

// ImportSamples teaches every labeled rectangle of a sample directory
// (PNG files plus a labels.json, the same format the scoring harness uses)
// and returns how many patterns were learned.
func (s *Space) ImportSamples(dir string) (int, error) {
	set, err := LoadSamples(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, sample := range set.Samples {
		for conceptID, rects := range sample.Labels {
			if _, ok := s.graph.Get(conceptID); !ok {
				continue
			}
			for _, r := range rects {
				obs := NewObservation(0, sample.Image, nil)
				px := &Pixels{obs: obs, prober: "pixel.prototype"}
				added, err := s.CapturePrototype(conceptID, px, r.Clamp(obs.W, obs.H))
				if err == nil && added {
					n++
				}
			}
		}
	}
	return n, nil
}

// SaveSamplePNG writes an image as PNG (for tools that capture teaching samples).
func SaveSamplePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
