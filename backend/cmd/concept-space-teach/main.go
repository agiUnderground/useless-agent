// Command concept-space-teach gives the Concept space engine knowledge about
// a desktop from examples: labeled rectangles of screenshots become the pixel
// prototypes of concepts, stored in the concept space database.
//
//	go run ./cmd/concept-space-teach -samples <dir> [-db <path>] [-env 1920x1080]
//
// The samples directory holds PNG screenshots and a labels.json:
//
//	{"samples":[{"image":"a.png","labels":{"desktop.file-manager":[{"x0":920,"y0":1035,"x1":952,"y1":1078}]}}]}
//
// With -capture <file.png> it saves the current screen first, so a sample can
// be labeled from a real observation.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"useless-agent/internal/config"
	conceptspace "useless-agent/internal/execution-engine/concept-space/v1"
)

func main() {
	samples := flag.String("samples", "", "directory with PNG samples and labels.json")
	db := flag.String("db", "", "concept space database (default <data-dir>/concept-space.db)")
	env := flag.String("env", "", "environment key (default 1920x1080)")
	capture := flag.String("capture", "", "save the current screen to this PNG file first (to label it)")
	flag.Parse()
	if *db == "" {
		*db = filepath.Join(config.GetDataDir(), "concept-space.db")
	}
	if *env == "" {
		*env = "1920x1080"
	}
	if *capture != "" {
		img, err := conceptspace.HostCapture(context.Background())
		if err != nil {
			log.Fatalf("capture: %v", err)
		}
		if err := conceptspace.SaveSamplePNG(*capture, img); err != nil {
			log.Fatalf("save capture: %v", err)
		}
		b := img.Bounds()
		fmt.Printf("saved %s (%dx%d)\n", *capture, b.Dx(), b.Dy())
		if *samples == "" {
			return
		}
	}
	if *samples == "" {
		fmt.Fprintln(os.Stderr, "-samples is required (or -capture to save a screenshot to label)")
		flag.Usage()
		os.Exit(2)
	}
	s, err := conceptspace.Open(*db, *env)
	if err != nil {
		log.Fatalf("open concept space: %v", err)
	}
	defer s.Close()
	start := time.Now()
	n, err := s.ImportSamples(*samples)
	if err != nil {
		log.Fatalf("teach: %v", err)
	}
	if err := s.Flush(); err != nil {
		log.Fatalf("flush: %v", err)
	}
	fmt.Printf("learned %d pixel patterns from %s in %s\n", n, *samples, time.Since(start).Round(time.Millisecond))
}
