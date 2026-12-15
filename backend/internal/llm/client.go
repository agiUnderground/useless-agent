package llm

import (
	"fmt"
	"log"
	"sync"
	"time"

	"useless-agent/internal/config"
)

var (
	// Global LLM client instance (default) and cache of per-provider/model clients
	llmClient        Client
	clientCache      = make(map[string]Client)
	clientMu         sync.RWMutex
	providerRegistry map[string]Provider
)

// defaultModelForProvider returns the default model ID for the given provider
func defaultModelForProvider(provider string) (string, error) {
	switch provider {
	case "deepseek":
		return "deepseek-flash", nil
	case "zai":
		return "glm-5.3", nil
	case "gemini":
		return "gemini-4-neon", nil
	case "openai":
		return "gpt-6.2-sol", nil
	case "anthropic":
		return "claude-sonnet-5-5", nil
	case "qwen":
		return "qwen4-max", nil
	case "minimax":
		return "MiniMax-M3.1-Flash", nil
	case "groq":
		return "llama-3.3-70b-versatile", nil
	case "openrouter":
		return "deepseek/deepseek-chat:free", nil
	default:
		return "", fmt.Errorf("unknown LLM provider: %s", provider)
	}
}

// resolveModel returns the configured model or the provider's default model
func resolveModel(cfg config.LLMConfig) string {
	if cfg.Model != "" {
		return cfg.Model
	}
	model, _ := defaultModelForProvider(cfg.Provider)
	return model
}

// InitializeLLM initializes the LLM provider registry and optionally the default client.
// Missing credentials are allowed so the server can start with 0, 1, or many configured providers.
func InitializeLLM() error {
	clientMu.Lock()
	defer clientMu.Unlock()

	// Initialize provider registry
	providerRegistry = make(map[string]Provider)

	// Register available providers
	providerRegistry["deepseek"] = NewDeepSeekProvider()
	providerRegistry["zai"] = NewZAIProvider()
	providerRegistry["gemini"] = NewGeminiProvider()
	providerRegistry["openai"] = NewOpenAIProvider()
	providerRegistry["anthropic"] = NewAnthropicProvider()
	providerRegistry["qwen"] = NewQwenProvider()
	providerRegistry["minimax"] = NewMiniMaxProvider()
	// Groq and OpenRouter expose OpenAI-compatible chat completion APIs.
	providerRegistry["groq"] = NewOpenAIProvider()
	providerRegistry["openrouter"] = NewOpenAIProvider()

	// Get default configuration
	cfg := config.GetLLMConfig()
	if cfg.APIKey == "" {
		log.Printf("No default LLM API key configured at startup; providers with credentials in config will be used dynamically")
		return nil
	}

	model := resolveModel(cfg)
	client, err := createClientLocked(cfg.Provider, model)
	if err != nil {
		log.Printf("Warning: failed to initialize default LLM client (%s/%s): %v", cfg.Provider, model, err)
		return nil
	}

	llmClient = client
	return nil
}

func defaultBaseURLForProvider(provider string) string {
	switch provider {
	case "deepseek":
		return "https://api.deepseek.com/v1"
	case "zai":
		return "https://api.z.ai/api/paas/v4"
	case "gemini":
		return "https://generativelanguage.googleapis.com/v1beta/openai/"
	case "openai":
		return "https://api.openai.com/v1"
	case "anthropic":
		return "https://api.anthropic.com/v1/"
	case "qwen":
		return "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"
	case "minimax":
		return "https://api.minimax.io/v1"
	case "groq":
		return "https://api.groq.com/openai/v1"
	case "openrouter":
		return "https://openrouter.ai/api/v1"
	default:
		return ""
	}
}

func createClientLocked(providerName, model string) (Client, error) {
	if providerName == "" {
		if resolved, ok := config.ResolveProviderForModel(model); ok {
			providerName = resolved
		} else {
			providerName, _ = config.GetDefaultProviderAndModel()
		}
	}
	if model == "" {
		var err error
		model, err = defaultModelForProvider(providerName)
		if err != nil {
			return nil, err
		}
	}

	cacheKey := providerName + "::" + model
	if c, ok := clientCache[cacheKey]; ok && c != nil {
		return c, nil
	}

	pcfg, ok := config.GetProviderConfig(providerName)
	if !ok || pcfg.APIKey == "" {
		return nil, fmt.Errorf("no API credentials configured for provider %q", providerName)
	}

	baseURL := pcfg.BaseURL
	if baseURL == "" {
		baseURL = defaultBaseURLForProvider(providerName)
	}

	provider, exists := providerRegistry[providerName]
	if !exists {
		return nil, fmt.Errorf("unsupported LLM provider: %s", providerName)
	}

	client, err := provider.CreateClient(ProviderConfig{
		APIKey:     pcfg.APIKey,
		BaseURL:    baseURL,
		ModelID:    model,
		Timeout:    5 * time.Minute,
		MaxRetries: 2,
		MaxSize:    50 << 20, // 50 MB
		Debug:      true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create LLM client: %w", err)
	}

	clientCache[cacheKey] = client
	return client, nil
}

// GetClientFor returns a client and resolved model for the given provider/model (falling back to defaults).
func GetClientFor(providerName, model string) (Client, string, error) {
	clientMu.Lock()
	defer clientMu.Unlock()

	if providerRegistry == nil {
		return nil, "", fmt.Errorf("LLM provider registry not initialized")
	}

	if providerName == "" && model != "" {
		if resolved, ok := config.ResolveProviderForModel(model); ok {
			providerName = resolved
		}
	}
	if providerName == "" {
		defProv, defModel := config.GetDefaultProviderAndModel()
		providerName = defProv
		if model == "" {
			model = defModel
		}
	}
	if model == "" {
		m, err := defaultModelForProvider(providerName)
		if err != nil {
			return nil, "", err
		}
		model = m
	}

	client, err := createClientLocked(providerName, model)
	if err != nil {
		return nil, "", err
	}
	return client, model, nil
}

// GetLLMClient returns the current default LLM client
func GetLLMClient() Client {
	clientMu.RLock()
	defer clientMu.RUnlock()
	return llmClient
}
