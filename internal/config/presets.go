package config

import "sort"

var presets = map[string]Provider{
	"anthropic":   {API: "anthropic", BaseURL: "https://api.anthropic.com/v1", KeyEnv: "ANTHROPIC_API_KEY", Catalog: "anthropic"},
	"openai":      {API: "openai", BaseURL: "https://api.openai.com/v1", KeyEnv: "OPENAI_API_KEY", CacheKey: "prompt_cache_key", MaxTokensField: "max_completion_tokens", Catalog: "openai"},
	"openrouter":  {API: "openai", BaseURL: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY", Catalog: "openrouter"},
	"gemini":      {API: "openai", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", KeyEnv: "GEMINI_API_KEY", Catalog: "google"},
	"deepseek":    {API: "openai", BaseURL: "https://api.deepseek.com/v1", KeyEnv: "DEEPSEEK_API_KEY", Catalog: "deepseek"},
	"groq":        {API: "openai", BaseURL: "https://api.groq.com/openai/v1", KeyEnv: "GROQ_API_KEY", Catalog: "groq"},
	"mistral":     {API: "openai", BaseURL: "https://api.mistral.ai/v1", KeyEnv: "MISTRAL_API_KEY", Catalog: "mistral"},
	"xai":         {API: "openai", BaseURL: "https://api.x.ai/v1", KeyEnv: "XAI_API_KEY", Catalog: "xai"},
	"ollama":      {API: "openai", BaseURL: "http://localhost:11434/v1"},
	"lmstudio":    {API: "openai", BaseURL: "http://localhost:1234/v1"},
	"opencode-go": {API: "openai", BaseURL: "https://opencode.ai/inference/go/openai/v1", KeyEnv: "OPENCODE_API_KEY", SessionHeader: "x-opencode-session"},
	"opencode":    {API: "openai", BaseURL: "https://opencode.ai/zen/v1", KeyEnv: "OPENCODE_API_KEY", SessionHeader: "x-opencode-session", Catalog: "opencode"},
}

var presetModels = map[string][2]string{
	"anthropic": {"claude-sonnet-5-6", "claude-haiku-5-5"},
}

func PresetModels(provider string) (main, fast string, ok bool) {
	m, ok := presetModels[provider]
	return m[0], m[1], ok
}

func Presets() []string {
	var out []string
	for k := range presets {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func IsPreset(name string) bool {
	_, ok := presets[name]
	return ok
}
