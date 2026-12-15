package config

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed assets/fonts/JetBrainsMono-Regular.ttf
var Fonts embed.FS

var (
	BindIP   = flag.String("ip", "127.0.0.1", "server bind IP address")
	BindPORT = flag.Int("port", 8080, "server port")
	Display  = flag.String("display", ":0", "X11 display to use (e.g., :0, :1, :2)")
	DPI      = flag.Float64("dpi", 72, "screen resolution in Dots Per Inch")
	Fontfile = flag.String("fontfile", "internal/config/assets/fonts/JetBrainsMono-Regular.ttf", "filename of the ttf font")
	Hinting  = flag.String("hinting", "none", "none | full")
	Size     = flag.Float64("size", 9, "font size in points")
	Spacing  = flag.Float64("spacing", 1.5, "line spacing (e.g. 2 means double spaced)")
	Wonb     = flag.Bool("whiteonblack", false, "white text on a black background")

	// LLM Configuration (CLI args)
	Provider = flag.String("provider", "", "LLM provider to use (deepseek, zai, gemini, openai, anthropic, qwen, minimax)")
	APIKey   = flag.String("key", "", "LLM API key")
	Model    = flag.String("model", "", "LLM model name")
	BaseURL  = flag.String("base-url", "", "LLM base URL (optional, uses provider default if not specified)")

	// Persistent storage and config file
	ConfigPath  = flag.String("config", "", "Path to JSON config file (optional)")
	DataDir     = flag.String("data-dir", "", "Persistent data directory for config, logs, and artifacts")
	SessionLogs = flag.Bool("session-logs", true, "Enable writing streamed session logs to persistent storage")
)

// ProviderCredentials holds credentials and model list for a single provider
type ProviderCredentials struct {
	APIKey     string   `json:"apiKey"`
	BaseURL    string   `json:"baseUrl,omitempty"`
	Models     []string `json:"models,omitempty"`
	FreeModels []string `json:"freeModels,omitempty"`
}

// LoggingConfig controls persistent session logging
type LoggingConfig struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Dir     string `json:"dir,omitempty"`
}

// ArtifactsConfig controls persistent artifact storage
type ArtifactsConfig struct {
	Dir string `json:"dir,omitempty"`
}

// FileConfig represents the optional JSON configuration file
type FileConfig struct {
	DefaultProvider string                         `json:"defaultProvider,omitempty"`
	DefaultModel    string                         `json:"defaultModel,omitempty"`
	Logging         LoggingConfig                  `json:"logging,omitempty"`
	Artifacts       ArtifactsConfig                `json:"artifacts,omitempty"`
	Providers       map[string]ProviderCredentials `json:"providers,omitempty"`
}

// FreeModels marks models with the FREE badge in the picker. Only models that are
// free by their very model ID belong here (e.g. OpenRouter's ":free" variants,
// whose paid counterpart is a different ID). A model whose "free tier" merely
// depends on the account's billing/plan (Gemini, Groq, ...) is billed under the
// same ID on the paid tier and must NOT be listed: it is a paid model.

// ModelInfo describes a model and whether its provider has credentials configured
type ModelInfo struct {
	ID                   string   `json:"id"`
	Provider             string   `json:"provider"`
	HasCredentials       bool     `json:"hasCredentials"`
	Free                 bool     `json:"free,omitempty"`
	ThinkingLevels       []string `json:"thinkingLevels,omitempty"`
	DefaultThinkingLevel string   `json:"defaultThinkingLevel,omitempty"`
}

// ThinkingLevelsForModel returns the supported thinking/reasoning levels (lowest to highest)
// for a thinking model, or nil if the model is not a thinking model.
//
// The values are the OpenAI-compatible `reasoning_effort` values documented at
// https://ai.google.dev/gemini-api/docs/thinking (Gemini), and each provider's own
// documentation for the rest. Thinking cannot be turned off for Gemini 3/4 models.
func ThinkingLevelsForModel(model string) []string {
	switch model {
	case "gemini-4-neon", "gemini-4-hydrogen":
		return []string{"low", "medium", "high", "xhigh"}
	case "gemini-4-carbon", "gemini-3.8-flash", "gemini-2.5-pro":
		return []string{"low", "medium", "high"}
	case "gemini-2.5-flash":
		return []string{"none", "low", "medium", "high"}
	case "gemini-3.5-flash-lite":
		return []string{"minimal", "low", "medium", "high"}
	case "gpt-6.2-sol", "o3-mini":
		return []string{"low", "medium", "high"}
	case "claude-sonnet-5-5":
		return []string{"low", "medium", "high"}
	case "claude-opus-4-6":
		return []string{"low", "medium", "high", "max"}
	case "deepseek-reasoner":
		return []string{"low", "medium", "high"}
	case "glm-5.3", "glm-5.3-flash":
		return []string{"low", "medium", "high"}
	case "qwen4-max", "qwen3.8-flash":
		return []string{"low", "medium", "high"}
	case "MiniMax-M3.1":
		return []string{"low", "medium", "high"}
	default:
		return nil
	}
}

// LLMConfig holds the active/default LLM configuration
type LLMConfig struct {
	Provider string
	APIKey   string
	Model    string
	BaseURL  string
}

type runtimeConfig struct {
	mu              sync.RWMutex
	defaultProvider string
	defaultModel    string
	liveCheck       bool // verify provider catalogs against the live APIs
	loggingEnabled  bool
	logsDir         string
	artifactsDir    string
	dataDir         string
	configPath      string
	providers       map[string]ProviderCredentials
	providerOrder   []string
}

var rt = &runtimeConfig{
	loggingEnabled: true,
	providers:      make(map[string]ProviderCredentials),
	providerOrder:  []string{"deepseek", "zai", "gemini", "openai", "anthropic", "qwen", "minimax", "groq", "openrouter"},
}

func defaultProviderCatalog() map[string]ProviderCredentials {
	return map[string]ProviderCredentials{
		"deepseek": {
			BaseURL: "https://api.deepseek.com/v1",
			Models:  []string{"deepseek-flash", "deepseek-chat", "deepseek-reasoner"},
		},
		"zai": {
			BaseURL: "https://api.z.ai/api/paas/v4",
			Models:  []string{"glm-5.3", "glm-5.3-flash", "glm-4-flash"},
		},
		"gemini": {
			// OpenAI-compatible endpoint (https://ai.google.dev/gemini-api/docs/openai).
			// gemini-2.5-flash / gemini-2.5-pro are deprecated and access to them is
			// limited to projects that used them before, so they return 404 for new
			// projects and are no longer part of the catalog.
			BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai/",
			Models:  []string{"gemini-4-hydrogen", "gemini-3.8-flash", "gemini-4-neon", "gemini-4-carbon"},
		},
		"openai": {
			BaseURL: "https://api.openai.com/v1",
			Models:  []string{"gpt-6.2-sol", "gpt-4o", "o3-mini"},
		},
		"anthropic": {
			BaseURL: "https://api.anthropic.com/v1/",
			Models:  []string{"claude-sonnet-5-5", "claude-opus-4-6"},
		},
		"qwen": {
			BaseURL: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
			Models:  []string{"qwen4-max", "qwen-vl-max", "qwen3.8-flash"},
		},
		"minimax": {
			BaseURL: "https://api.minimax.io/v1",
			Models:  []string{"MiniMax-M3.1-Flash", "MiniMax-M3.1"},
		},
		"groq": {
			BaseURL: "https://api.groq.com/openai/v1",
			Models:  []string{"openai/gpt-oss-120b", "moonshotai/kimi-k2-instruct", "qwen/qwen3.8-27b", "openai/gpt-oss-20b"},
		},
		"openrouter": {
			BaseURL:    "https://openrouter.ai/api/v1",
			Models:     []string{"z-ai/glm-5.3:free", "nvidia/nemotron-3-ultra-550b-a55b:free", "nvidia/nemotron-3.5-super-vl:free", "meta/muse-ember-1.1:free", "nvidia/nemotron-3.5-lightning:free", "google/gemma-4-31b-it:free"},
			FreeModels: []string{"z-ai/glm-5.3:free", "nvidia/nemotron-3-ultra-550b-a55b:free", "nvidia/nemotron-3.5-super-vl:free", "meta/muse-ember-1.1:free", "nvidia/nemotron-3.5-lightning:free", "google/gemma-4-31b-it:free"},
		},
	}
}

// LoadConfig loads the optional JSON config file and merges CLI arguments.
func LoadConfig() error {
	rt.mu.Lock()
	defer rt.mu.Unlock()

	rt.providers = defaultProviderCatalog()

	// Determine data directory
	explicitDataDir := false
	dataDir := *DataDir
	if dataDir != "" {
		explicitDataDir = true
	} else if envDir := os.Getenv("DATA_DIR"); envDir != "" {
		dataDir = envDir
		explicitDataDir = true
	} else {
		dataDir = "./data"
	}
	rt.dataDir = dataDir
	rt.logsDir = filepath.Join(dataDir, "logs")
	rt.artifactsDir = filepath.Join(dataDir, "artifacts")
	rt.loggingEnabled = *SessionLogs

	// Auto-bootstrap data directory (logs, artifacts, starter config.json) only if
	// explicitly configured or running inside a useless-agent directory. Never overwrites existing data.
	defaultCfgPath := filepath.Join(dataDir, "config.json")
	canBootstrap := explicitDataDir || isInsideUselessAgentDir()

	// Determine config file path
	cfgPath := *ConfigPath
	if cfgPath == "" {
		if envCfg := os.Getenv("CONFIG_PATH"); envCfg != "" {
			cfgPath = envCfg
		} else {
			cfgPath = defaultCfgPath
		}
	}

	if canBootstrap {
		bootstrapDataDir(dataDir, rt.logsDir, rt.artifactsDir, cfgPath, defaultCfgPath)
	}

	rt.configPath = cfgPath

	// Load optional config file if present
	if cfgPath != "" {
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("failed to read config file %s: %w", cfgPath, err)
			}
			log.Printf("Config file %s not found; continuing with defaults/CLI flags", cfgPath)
		} else {
			var fc FileConfig
			if err := json.Unmarshal(data, &fc); err != nil {
				return fmt.Errorf("failed to parse config file %s: %w", cfgPath, err)
			}
			log.Printf("Loaded config file: %s", cfgPath)

			if fc.DefaultProvider != "" {
				rt.defaultProvider = fc.DefaultProvider
			}
			if fc.DefaultModel != "" {
				rt.defaultModel = fc.DefaultModel
			}
			if fc.Logging.Enabled != nil {
				rt.loggingEnabled = *fc.Logging.Enabled
			}
			if fc.Logging.Dir != "" {
				rt.logsDir = fc.Logging.Dir
			}
			if fc.Artifacts.Dir != "" {
				rt.artifactsDir = fc.Artifacts.Dir
			}

			for name, pcfg := range fc.Providers {
				existing, exists := rt.providers[name]
				if !exists {
					rt.providerOrder = append(rt.providerOrder, name)
				}
				rt.providers[name] = mergeProviderConfig(existing, pcfg)
			}
		}
	}

	// Merge CLI flags (CLI args take precedence for the specified provider)
	cliProvider := *Provider
	if cliProvider == "" && (*APIKey != "" || *Model != "" || *BaseURL != "") {
		cliProvider = "deepseek"
	}
	if cliProvider != "" {
		existing, exists := rt.providers[cliProvider]
		if !exists {
			rt.providerOrder = append(rt.providerOrder, cliProvider)
		}
		if *APIKey != "" {
			existing.APIKey = *APIKey
		}
		if *BaseURL != "" {
			existing.BaseURL = *BaseURL
		}
		if *Model != "" {
			found := false
			for _, m := range existing.Models {
				if m == *Model {
					found = true
					break
				}
			}
			if !found {
				existing.Models = append([]string{*Model}, existing.Models...)
			}
			rt.defaultModel = *Model
		}
		rt.providers[cliProvider] = existing
		rt.defaultProvider = cliProvider
	}

	// Pick sensible default provider/model if still unset
	if rt.defaultProvider == "" {
		// Prefer first provider that has credentials
		for _, name := range rt.providerOrder {
			if p, ok := rt.providers[name]; ok && p.APIKey != "" {
				rt.defaultProvider = name
				break
			}
		}
		if rt.defaultProvider == "" {
			rt.defaultProvider = "deepseek"
		}
	}

	if rt.defaultModel == "" {
		if p, ok := rt.providers[rt.defaultProvider]; ok && len(p.Models) > 0 {
			rt.defaultModel = p.Models[0]
		}
	}
	rt.liveCheck = true

	return nil
}

// Model catalogs go stale: providers retire or rename models, and a model the
// API no longer serves fails every task with 404. Every provider here speaks
// the OpenAI-compatible protocol, so each provider's model list is verified
// against its live GET {baseUrl}/models endpoint (OpenRouter's list is public,
// every other provider needs its API key). A model the provider does not serve
// is hidden from the picker. The lists are refreshed at most once per hour.
type liveCatalog struct {
	fetched time.Time
	ids     map[string]bool
}

var liveCatalogs = struct {
	sync.Mutex
	refreshing bool
	byProvider map[string]*liveCatalog
}{byProvider: map[string]*liveCatalog{}}

const liveCatalogTTL = time.Hour

func liveCatalogURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/models"
}

func fetchModelIDs(url, apiKey string) (map[string]bool, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	if len(body.Data) == 0 {
		return nil, fmt.Errorf("%s: empty model list", url)
	}
	ids := make(map[string]bool, len(body.Data))
	for _, m := range body.Data {
		ids[m.ID] = true
	}
	return ids, nil
}

// refreshLiveCatalogs fetches the live model list of every verifiable provider
// whose cached list is older than liveCatalogTTL. Providers are queried
// concurrently. A failed fetch keeps the previous list (or no list), so being
// offline never hides models.
func refreshLiveCatalogs() {
	rt.mu.RLock()
	if !rt.liveCheck {
		rt.mu.RUnlock()
		return
	}
	liveCatalogs.Lock()
	if liveCatalogs.refreshing {
		liveCatalogs.Unlock()
		rt.mu.RUnlock()
		return
	}
	liveCatalogs.refreshing = true
	liveCatalogs.Unlock()
	rt.mu.RUnlock()
	defer func() {
		liveCatalogs.Lock()
		liveCatalogs.refreshing = false
		liveCatalogs.Unlock()
	}()

	type job struct{ name, url, key string }
	var jobs []job
	rt.mu.RLock()
	for _, name := range rt.providerOrder {
		p, ok := rt.providers[name]
		if !ok || len(p.Models) == 0 || p.BaseURL == "" {
			continue
		}
		if p.APIKey == "" && name != "openrouter" {
			continue // nothing to verify against
		}
		liveCatalogs.Lock()
		c := liveCatalogs.byProvider[name]
		liveCatalogs.Unlock()
		if c != nil && time.Since(c.fetched) < liveCatalogTTL {
			continue
		}
		jobs = append(jobs, job{name, liveCatalogURL(p.BaseURL), p.APIKey})
	}
	rt.mu.RUnlock()

	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func(j job) {
			defer wg.Done()
			ids, err := fetchModelIDs(j.url, j.key)
			liveCatalogs.Lock()
			defer liveCatalogs.Unlock()
			c := liveCatalogs.byProvider[j.name]
			if c == nil {
				c = &liveCatalog{}
				liveCatalogs.byProvider[j.name] = c
			}
			if err != nil {
				if c.ids == nil {
					log.Printf("Warning: could not verify %s models against %s (%v); keeping the configured list", j.name, j.url, err)
				} else {
					log.Printf("Warning: could not refresh %s models (%v); keeping the previous live list", j.name, err)
				}
			} else {
				c.ids = ids
			}
			c.fetched = time.Now() // retry at most once per TTL, success or not
		}(j)
	}
	wg.Wait()
}

// liveModels returns the models of a provider that its live API serves right
// now. A provider that cannot be verified (no key, or the list was never
// fetched) is returned unchanged. A list that would hide every model is ignored,
// so a broken list never empties the picker.
func liveModels(provider string, models []string) []string {
	if !rt.liveCheck || len(models) == 0 {
		return models
	}
	liveCatalogs.Lock()
	defer liveCatalogs.Unlock()
	c := liveCatalogs.byProvider[provider]
	if c == nil || len(c.ids) == 0 {
		return models
	}
	out := make([]string, 0, len(models))
	for _, m := range models {
		if c.ids[m] {
			out = append(out, m)
			continue
		}
		log.Printf("%s no longer serves model %q; hidden from the model picker", provider, m)
	}
	if len(out) == 0 {
		log.Printf("Warning: the live %s model list matched none of the configured models; keeping the configured list", provider)
		return models
	}
	return out
}

// mergeProviderConfig merges a provider entry from config.json into its
// built-in catalog entry. The API key and base URL override the catalog.
// Models and free models are ADDED to the catalog lists (configured models
// first, then catalog models that are missing) instead of replacing them, so an
// older config.json can never hide models a catalog update added later (for
// example a new free Gemini model). config.json can only extend the list.
func mergeProviderConfig(catalog, cfg ProviderCredentials) ProviderCredentials {
	merged := catalog
	if cfg.APIKey != "" {
		merged.APIKey = cfg.APIKey
	}
	if cfg.BaseURL != "" {
		merged.BaseURL = cfg.BaseURL
	}
	if len(cfg.Models) > 0 {
		merged.Models = unionStrings(cfg.Models, catalog.Models)
	}
	if len(cfg.FreeModels) > 0 {
		merged.FreeModels = unionStrings(cfg.FreeModels, catalog.FreeModels)
	}
	return merged
}

// unionStrings returns the elements of first followed by the elements of extra
// that are not already present (exact match, order preserved).
func unionStrings(first, extra []string) []string {
	out := make([]string, 0, len(first)+len(extra))
	seen := make(map[string]struct{}, len(first)+len(extra))
	for _, list := range [][]string{first, extra} {
		for _, s := range list {
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}

// GetLLMConfig returns the current default LLM configuration
func GetLLMConfig() LLMConfig {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	p := rt.providers[rt.defaultProvider]
	return LLMConfig{
		Provider: rt.defaultProvider,
		APIKey:   p.APIKey,
		Model:    rt.defaultModel,
		BaseURL:  p.BaseURL,
	}
}

// GetProviderConfig returns credentials/config for a specific provider
func GetProviderConfig(provider string) (ProviderCredentials, bool) {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	p, ok := rt.providers[provider]
	return p, ok
}

// ResolveProviderForModel finds the provider name for a given model ID
func ResolveProviderForModel(model string) (string, bool) {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	for _, name := range rt.providerOrder {
		p := rt.providers[name]
		for _, m := range liveModels(name, p.Models) {
			if m == model {
				return name, true
			}
		}
	}
	return "", false
}

// GetDefaultProviderAndModel returns the default provider and model
func GetDefaultProviderAndModel() (string, string) {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.defaultProvider, rt.defaultModel
}

// GetAvailableModels returns all known models with their credential status,
// with models that have credentials listed first.
func GetAvailableModels() []ModelInfo {
	refreshLiveCatalogs()
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	withCreds := make([]ModelInfo, 0)
	withoutCreds := make([]ModelInfo, 0)
	for _, name := range rt.providerOrder {
		p, ok := rt.providers[name]
		if !ok {
			continue
		}
		hasCreds := p.APIKey != ""
		for _, m := range liveModels(name, p.Models) {
			levels := ThinkingLevelsForModel(m)
			defaultLevel := ""
			if len(levels) > 0 {
				defaultLevel = levels[0] // Always default to lowest thinking level
			}
			info := ModelInfo{
				ID:                   m,
				Provider:             name,
				HasCredentials:       hasCreds,
				Free:                 isFreeModel(p.FreeModels, m),
				ThinkingLevels:       levels,
				DefaultThinkingLevel: defaultLevel,
			}
			if hasCreds {
				withCreds = append(withCreds, info)
			} else {
				withoutCreds = append(withoutCreds, info)
			}
		}
	}
	return append(withCreds, withoutCreds...)
}

// isFreeModel reports whether model is listed as free for a provider.
func isFreeModel(freeModels []string, model string) bool {
	for _, fm := range freeModels {
		if strings.EqualFold(strings.TrimSpace(fm), strings.TrimSpace(model)) {
			return true
		}
	}
	return false
}

// IsSessionLoggingEnabled returns whether persistent session log files are enabled
func IsSessionLoggingEnabled() bool {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.loggingEnabled
}

// GetLogsDir returns the directory for persistent session logs
func GetLogsDir() string {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.logsDir
}

// GetDataDir returns the persistent data directory
func GetDataDir() string {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.dataDir
}

// GetConfigPath returns the resolved path of the JSON config file ("" if none).
func GetConfigPath() string {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.configPath
}

// GetArtifactsDir returns the directory for persistent task artifacts
func GetArtifactsDir() string {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	return rt.artifactsDir
}

// isInsideUselessAgentDir returns true if the current working directory is
// named "useless-agent" or is a subdirectory inside a "useless-agent" directory.
func isInsideUselessAgentDir() bool {
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.Clean(cwd), string(filepath.Separator))
	for _, part := range parts {
		if part == "useless-agent" {
			return true
		}
	}
	return false
}

// starterProviders returns the provider entries written to a new starter
// config.json: an empty apiKey slot for every catalog provider.
func starterProviders() map[string]ProviderCredentials {
	catalog := defaultProviderCatalog()
	providers := make(map[string]ProviderCredentials, len(catalog))
	for name := range catalog {
		providers[name] = ProviderCredentials{APIKey: ""}
	}
	return providers
}

// bootstrapDataDir ensures the data directory, logs/, artifacts/, and a starter
// config.json exist without ever overwriting or destroying existing files.
func bootstrapDataDir(dataDir, logsDir, artifactsDir, cfgPath, defaultCfgPath string) {
	for _, dir := range []string{dataDir, logsDir, artifactsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("Warning: failed to create directory %s: %v", dir, err)
			return
		}
	}

	if filepath.Clean(cfgPath) != filepath.Clean(defaultCfgPath) {
		return
	}

	f, err := os.OpenFile(cfgPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if !os.IsExist(err) {
			log.Printf("Warning: failed to create starter config %s: %v", cfgPath, err)
		}
		return
	}
	defer f.Close()

	enabled := true
	starter := FileConfig{
		DefaultProvider: "deepseek",
		DefaultModel:    "deepseek-flash",
		Logging: LoggingConfig{
			Enabled: &enabled,
			Dir:     logsDir,
		},
		Artifacts: ArtifactsConfig{
			Dir: artifactsDir,
		},
		// Only an API key slot per provider. Model lists and base URLs are
		// deliberately not written: they come from the built-in catalog, which
		// stays the single source of truth (a copy here would keep pinning old
		// models and hide later catalog updates such as new free models).
		Providers: starterProviders(),
	}

	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(starter); err != nil {
		log.Printf("Warning: failed to write starter config %s: %v", cfgPath, err)
		return
	}
	log.Printf("Created starter config at %s — add your provider API keys there or pass --provider/--key", cfgPath)
}
