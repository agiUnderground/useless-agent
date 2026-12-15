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
