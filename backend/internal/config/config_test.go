package config

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGetAvailableModelsMarksFreeModels(t *testing.T) {
	rt.mu.Lock()
	rt.providers = defaultProviderCatalog()
	rt.providerOrder = []string{"deepseek", "zai", "gemini", "openai", "anthropic", "qwen", "minimax", "groq", "openrouter"}
	rt.mu.Unlock()

	models := GetAvailableModels()
	free := make(map[string]bool)
	for _, m := range models {
		if m.Free {
			free[m.Provider+"/"+m.ID] = true
		}
	}

	for _, want := range []string{
		"openrouter/z-ai/glm-5.3:free",
		"openrouter/nvidia/nemotron-3.5-super-vl:free",
	} {
		if !free[want] {
			t.Fatalf("expected %s to be marked free; free set: %v", want, free)
		}
	}

	// A model whose free tier only depends on the account's billing/plan is
	// billed under the same ID on the paid tier: it is a paid model, not FREE.
	for _, paid := range []string{
		"deepseek-chat", "gpt-4o", "glm-5.3",
		"zai/glm-5.3-flash", "zai/glm-4-flash",
		"gemini/gemini-4-hydrogen", "gemini/gemini-3.8-flash",
		"qwen/qwen3.8-flash", "groq/openai/gpt-oss-120b", "groq/moonshotai/kimi-k2-instruct",
	} {
		for _, m := range models {
			if paid != m.ID && paid != m.Provider+"/"+m.ID {
				continue
			}
			if m.Free {
				t.Fatalf("did not expect paid model %s to be marked free", paid)
			}
		}
	}
}

func TestGeminiCatalogUsesCurrentModels(t *testing.T) {
	gemini := defaultProviderCatalog()["gemini"]
	if gemini.BaseURL != "https://generativelanguage.googleapis.com/v1beta/openai/" {
		t.Fatalf("unexpected Gemini base URL %q", gemini.BaseURL)
	}
	// Deprecated 2.5 models return 404 for projects without legacy access.
	for _, m := range gemini.Models {
		if m == "gemini-2.5-flash" || m == "gemini-2.5-pro" {
			t.Fatalf("deprecated model %q must not be in the default catalog", m)
		}
	}
	for _, m := range gemini.FreeModels {
		if !containsString(gemini.Models, m) {
			t.Fatalf("free model %q is not in the Gemini model list", m)
		}
	}
	// Gemini's free tier depends on the project's billing status: same ID on the
	// paid tier, so no Gemini model is FREE.
	if len(gemini.FreeModels) != 0 {
		t.Fatalf("did not expect free Gemini models; free: %v", gemini.FreeModels)
	}
	for _, want := range []string{"gemini-4-hydrogen", "gemini-3.8-flash"} {
		if !containsString(gemini.Models, want) {
			t.Fatalf("expected %s to be in the Gemini model list; models: %v", want, gemini.Models)
		}
	}
	// Thinking levels per https://ai.google.dev/gemini-api/docs/thinking.
	if got := ThinkingLevelsForModel("gemini-4-hydrogen"); !equalStrings(got, []string{"low", "medium", "high", "xhigh"}) {
		t.Fatalf("unexpected thinking levels for gemini-4-hydrogen: %v", got)
	}
	if got := ThinkingLevelsForModel("gemini-3.8-flash"); !equalStrings(got, []string{"low", "medium", "high"}) {
		t.Fatalf("unexpected thinking levels for gemini-3.8-flash: %v", got)
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMergeProviderConfigExtendsCatalog(t *testing.T) {
	catalog := ProviderCredentials{
		BaseURL:    "https://catalog.example/v1",
		Models:     []string{"catalog-a", "catalog-free"},
		FreeModels: []string{"catalog-free"},
	}

	// An older config.json that pins its own model list must not hide the
	// catalog models (e.g. a free model added by a catalog update).
	merged := mergeProviderConfig(catalog, ProviderCredentials{
		APIKey:     "k",
		BaseURL:    "https://custom.example/v1",
		Models:     []string{"mine", "catalog-a"},
		FreeModels: []string{"mine"},
	})
	if got, want := merged.Models, []string{"mine", "catalog-a", "catalog-free"}; !equalStrings(got, want) {
		t.Fatalf("models = %v, want %v", got, want)
	}
	if got, want := merged.FreeModels, []string{"mine", "catalog-free"}; !equalStrings(got, want) {
		t.Fatalf("free models = %v, want %v", got, want)
	}
	if merged.APIKey != "k" || merged.BaseURL != "https://custom.example/v1" {
		t.Fatalf("API key/base URL not applied: %+v", merged)
	}

	// An empty entry leaves the catalog untouched.
	untouched := mergeProviderConfig(catalog, ProviderCredentials{})
	if untouched.APIKey != "" || untouched.BaseURL != catalog.BaseURL ||
		!equalStrings(untouched.Models, catalog.Models) || !equalStrings(untouched.FreeModels, catalog.FreeModels) {
		t.Fatalf("empty config changed the catalog: %+v", untouched)
	}

	// A provider unknown to the catalog keeps exactly its configured models.
	custom := mergeProviderConfig(ProviderCredentials{}, ProviderCredentials{
		BaseURL: "https://custom.example/v1",
		Models:  []string{"x", "x", "y"},
	})
	if got, want := custom.Models, []string{"x", "y"}; !equalStrings(got, want) {
		t.Fatalf("custom provider models = %v, want %v", got, want)
	}
}

func TestStarterProvidersDoNotPinCatalogContents(t *testing.T) {
	providers := starterProviders()
	if len(providers) != len(defaultProviderCatalog()) {
		t.Fatalf("starter has %d providers, catalog has %d", len(providers), len(defaultProviderCatalog()))
	}
	for name, p := range providers {
		if p.APIKey != "" || p.BaseURL != "" || len(p.Models) != 0 || len(p.FreeModels) != 0 {
			t.Fatalf("starter provider %s must only carry an API key slot: %+v", name, p)
		}
	}
}

// TestCatalogModelsAreLive is a development-time check (never run by the app):
// it verifies the built-in catalog, and every model list in a config file, against
// the providers' live GET /models endpoints. Opt in with UA_CHECK_LIVE_MODELS=1;
// optionally point UA_CONFIG at a config.json to check its (keyed) providers too.
//
//	UA_CHECK_LIVE_MODELS=1 UA_CONFIG=../data/config.json go test -run TestCatalogModelsAreLive ./internal/config
func TestCatalogModelsAreLive(t *testing.T) {
	if os.Getenv("UA_CHECK_LIVE_MODELS") == "" {
		t.Skip("set UA_CHECK_LIVE_MODELS=1 to verify catalogs against the live APIs")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	listIDs := func(url, key string) (map[string]bool, error) {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s", resp.Status)
		}
		var body struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return nil, err
		}
		ids := map[string]bool{}
		for _, m := range body.Data {
			ids[m.ID] = true
		}
		return ids, nil
	}

	providers := map[string]ProviderCredentials{"openrouter": defaultProviderCatalog()["openrouter"]}
	if path := os.Getenv("UA_CONFIG"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read config: %v", err)
		}
		var fc FileConfig
		if err := json.Unmarshal(raw, &fc); err != nil {
			t.Fatalf("parse config: %v", err)
		}
		for name, cfg := range fc.Providers {
			if cfg.APIKey == "" || cfg.BaseURL == "" || len(cfg.Models) == 0 {
				continue
			}
			providers[name] = cfg
		}
	}
	for name, p := range providers {
		ids, err := listIDs(strings.TrimRight(p.BaseURL, "/")+"/models", p.APIKey)
		if err != nil {
			t.Logf("%s: could not verify (%v)", name, err)
			continue
		}
		for _, m := range p.Models {
			if !ids[m] {
				t.Errorf("%s: model %q is NOT served by the provider (remove it from the catalog/config)", name, m)
			}
		}
	}
}
