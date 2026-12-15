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
		"gemini/gemini-2.5-flash",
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
