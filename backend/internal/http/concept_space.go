package http

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net/http"
	"runtime"
	"strconv"
	"time"

	conceptspace "useless-agent/internal/execution-engine/concept-space/v1"
)

// conceptSpace returns the process-wide concept space or writes an error.
func conceptSpace(w http.ResponseWriter) (*conceptspace.Space, bool) {
	s, err := conceptspace.Default()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, fmt.Sprintf("concept space unavailable: %v", err))
		return nil, false
	}
	return s, true
}

// ConceptSpaceStateHandler handles GET /concept-space/state: the live
// snapshot, recent episodes and the catalog summary.
func ConceptSpaceStateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"snapshot":     s.Snapshot(nil),
		"episodes":     s.RecentEpisodes(30),
		"probers":      s.Registry().List(),
		"conceptCount": s.Graph().ConceptCount(),
		"memory": map[string]interface{}{
			"heapAllocMB": ms.HeapAlloc / 1048576, "heapSysMB": ms.HeapSys / 1048576, "sysMB": ms.Sys / 1048576,
			"objects": ms.HeapObjects, "goroutines": runtime.NumGoroutine(), "framesKept": s.FramesKept(),
		},
	})
}

// ConceptSpaceGoroutinesHandler handles GET /concept-space/goroutines: a
// stack dump of every goroutine, for finding leaks.
func ConceptSpaceGoroutinesHandler(w http.ResponseWriter, r *http.Request) {
	buf := make([]byte, 1<<20)
	n := runtime.Stack(buf, true)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(buf[:n])
}

// ConceptSpaceFrameHandler handles GET /concept-space/frame?id=N: a JPEG of
// the observation (the latest frame when id is omitted).
func ConceptSpaceFrameHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	obs := s.LatestFrame()
	if id := r.URL.Query().Get("id"); id != "" {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil {
			if f := s.Frame(n); f != nil {
				obs = f
			}
		}
	}
	if obs == nil {
		writeJSONError(w, http.StatusNotFound, "no observation yet")
		return
	}
	data, err := obs.Thumbnail(960)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Id", strconv.FormatInt(obs.ID, 10))
	w.Header().Set("X-Frame-Width", strconv.Itoa(obs.W))
	w.Header().Set("X-Frame-Height", strconv.Itoa(obs.H))
	w.Write(data)
}

// ConceptSpaceGraphHandler handles GET /concept-space/graph?concept=ID&depth=N:
// the concept neighborhood with effective probabilities, plus the concept's
// full state when "detail" is requested.
func ConceptSpaceGraphHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Get("all") == "1" {
		writeJSON(w, http.StatusOK, s.AllView())
		return
	}
	conceptID := q.Get("concept")
	depth := 2
	if d, err := strconv.Atoi(q.Get("depth")); err == nil && d > 0 && d <= 4 {
		depth = d
	}
	resp := map[string]interface{}{"graph": s.GraphView(conceptID, depth)}
	if detail := s.ConceptDetail(resp["graph"].(map[string]interface{})["root"].(string)); detail != nil {
		resp["detail"] = detail
	}
	writeJSON(w, http.StatusOK, resp)
}

// ConceptSpaceObserveHandler handles POST /concept-space/observe[?concept=ID]:
// one full observation of the live screen (salient concepts plus the optional
// concept), without acting.
func ConceptSpaceObserveHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s.StartSentinel(conceptspace.HostCapture, conceptspace.DefaultSentinelConfig())
	rn := conceptspace.NewRunner(conceptspace.RunnerDeps{
		Space: s, Capture: conceptspace.HostCapture, Cursor: conceptspace.HostCursor, Windows: conceptspace.HostWindows,
	})
	if err := rn.ObserveOnce(ctx, r.URL.Query().Get("concept")); err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.Snapshot(nil))
}

// ConceptSpaceTeachHandler handles POST /concept-space/teach: stores the
// pixel pattern of a rectangle of the latest observation as a concept's
// example ("this icon is the file manager").
//
//	{"concept":"desktop.file-manager","rect":{"x0":920,"y0":1035,"x1":952,"y1":1078}}
func ConceptSpaceTeachHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	var req struct {
		Concept string `json:"concept"`
		Rect    struct {
			X0 int `json:"x0"`
			Y0 int `json:"y0"`
			X1 int `json:"x1"`
			Y1 int `json:"y1"`
		} `json:"rect"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}
	if req.Concept == "" || req.Rect.X1 <= req.Rect.X0 || req.Rect.Y1 <= req.Rect.Y0 {
		writeJSONError(w, http.StatusBadRequest, "concept and a non-empty rect are required")
		return
	}
	obs := s.LatestFrame()
	if obs == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		img, err := conceptspace.HostCapture(ctx)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, err.Error())
			return
		}
		obs = s.NewObservation(img, "", image.Point{}, false, 0)
	}
	rect := conceptspace.Rect{X0: req.Rect.X0, Y0: req.Rect.Y0, X1: req.Rect.X1, Y1: req.Rect.Y1}
	if err := s.TeachFrame(req.Concept, obs, rect); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Flush(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": "taught", "concept": req.Concept, "patterns": s.CountPrototypes(req.Concept)})
}

// ConceptSpaceTeachImportHandler handles POST /concept-space/teach/import:
// learns from the labeled examples in the samples directory.
func ConceptSpaceTeachImportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}
	s, ok := conceptSpace(w)
	if !ok {
		return
	}
	dir := s.SamplesDir()
	if dir == "" {
		writeJSONError(w, http.StatusConflict, "no samples directory configured")
		return
	}
	n, err := s.ImportSamples(dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.Flush()
	writeJSON(w, http.StatusOK, map[string]interface{}{"result": "imported", "patterns": n, "dir": dir})
}
