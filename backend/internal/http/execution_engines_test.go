package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExecutionEnginesHandlerListsDefaultEngine(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/execution-engines", nil)
	rec := httptest.NewRecorder()

	ExecutionEnginesHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		DefaultEngine  string `json:"defaultEngine"`
		DefaultVersion string `json:"defaultVersion"`
		Engines        []struct {
			Name      string `json:"name"`
			Version   string `json:"version"`
			IsDefault bool   `json:"isDefault"`
		} `json:"engines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if resp.DefaultEngine != "Default" || resp.DefaultVersion != "1" {
		t.Fatalf("expected default Default/1, got %s/%s", resp.DefaultEngine, resp.DefaultVersion)
	}
	if len(resp.Engines) == 0 {
		t.Fatal("expected at least one registered engine")
	}
	found := false
	for _, e := range resp.Engines {
		if e.Name == "Default" && e.Version == "1" && e.IsDefault {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Default/1 marked as default, got %+v", resp.Engines)
	}
}
