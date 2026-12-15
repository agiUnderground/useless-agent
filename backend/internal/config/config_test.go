package config

import "testing"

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
		"zai/glm-5.3-flash",
		"zai/glm-4-flash",
		"gemini/gemini-4-hydrogen",
		"gemini/gemini-3.8-flash",
		"qwen/qwen3.8-flash",
		"groq/llama-3.3-70b-versatile",
		"openrouter/deepseek/deepseek-chat:free",
	} {
		if !free[want] {
			t.Fatalf("expected %s to be marked free; free set: %v", want, free)
		}
	}

	for _, m := range models {
		if m.Free && (m.ID == "deepseek-chat" || m.ID == "gpt-4o" || m.ID == "glm-5.3") {
			t.Fatalf("did not expect paid model %s to be marked free", m.ID)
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
	for _, want := range []string{"gemini-4-hydrogen", "gemini-3.8-flash"} {
		if !containsString(gemini.FreeModels, want) {
			t.Fatalf("expected %s to be a free Gemini model; free: %v", want, gemini.FreeModels)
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
