// Command concept-space-score benchmarks the concept-space probers against
// labeled screenshots and stores the scores in the concept space database.
//
//	go run ./cmd/concept-space-score -samples <dir> [-db <path|:memory:>] [-env 1920x1080]
//
// The samples directory holds PNG screenshots and a labels.json:
//
//	{"samples":[{"image":"a.png","labels":{"desktop.panel":[{"x0":0,"y0":0,"x1":1920,"y1":27}]}}]}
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
	db := flag.String("db", "", "concept space database (default <data-dir>/concept-space.db; :memory: for none)")
	env := flag.String("env", "", "environment key (default 1920x1080)")
	flag.Parse()
	if *samples == "" {
		fmt.Fprintln(os.Stderr, "-samples is required")
		flag.Usage()
		os.Exit(2)
	}
	if *db == "" {
		*db = filepath.Join(config.GetDataDir(), "concept-space.db")
	}
	if *env == "" {
		*env = "1920x1080"
	}
	set, err := conceptspace.LoadSamples(*samples)
	if err != nil {
		log.Fatalf("load samples: %v", err)
	}
	s, err := conceptspace.Open(*db, *env)
	if err != nil {
		log.Fatalf("open concept space: %v", err)
	}
	defer s.Close()
	start := time.Now()
	scores, err := s.BenchmarkProbers(context.Background(), set)
	if err != nil {
		log.Fatalf("benchmark: %v", err)
	}
	fmt.Print(conceptspace.FormatScoreTable(scores))
	fmt.Printf("%d samples, %d scores, total %s\n", len(set.Samples), len(scores), time.Since(start).Round(time.Millisecond))
}
