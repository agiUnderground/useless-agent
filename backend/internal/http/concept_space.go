package http

import (
	"context"
	"fmt"
	"net/http"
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
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"snapshot": s.Snapshot(nil),
		"episodes": s.RecentEpisodes(30),
		"probers":  s.Registry().List(),
		"concepts": s.Graph().Concepts(),
	})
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
