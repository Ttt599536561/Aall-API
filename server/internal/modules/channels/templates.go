package channels

import "github.com/example/aall-api/server/internal/model"

// ProviderModelTemplates provides default model lists for each supported provider.
var ProviderModelTemplates = map[string][]string{
	model.ProviderOpenAI:    {"gpt-4o", "gpt-4o-mini", "gpt-4-turbo", "gpt-3.5-turbo", "o1", "o1-mini", "o3-mini"},
	model.ProviderAnthropic: {"claude-sonnet-4-20250514", "claude-3-5-haiku-20241022", "claude-3-haiku-20240307"},
	model.ProviderGemini:    {"gemini-2.0-flash", "gemini-2.0-flash-lite", "gemini-1.5-pro", "gemini-1.5-flash"},
	model.ProviderDeepSeek:  {"deepseek-chat", "deepseek-coder", "deepseek-reasoner"},
	model.ProviderGLM:       {"glm-4-plus", "glm-4-flash", "glm-4-long"},
	model.ProviderQwen:      {"qwen-max", "qwen-plus", "qwen-turbo", "qwen-long"},
	model.ProviderKimi:      {"moonshot-v1-8k", "moonshot-v1-32k", "moonshot-v1-128k"},
	model.ProviderMiniMax:   {"MiniMax-Text-01", "abab6.5s-chat"},
}

// ProviderDefaultBaseURLs provides default API base URLs for each provider.
var ProviderDefaultBaseURLs = map[string]string{
	model.ProviderOpenAI:    "https://api.openai.com",
	model.ProviderAnthropic: "https://api.anthropic.com",
	model.ProviderGemini:    "https://generativelanguage.googleapis.com",
	model.ProviderDeepSeek:  "https://api.deepseek.com",
	model.ProviderGLM:       "https://open.bigmodel.cn/api/paas",
	model.ProviderQwen:      "https://dashscope.aliyuncs.com/compatible-mode",
	model.ProviderKimi:      "https://api.moonshot.cn",
	model.ProviderMiniMax:   "https://api.minimax.chat",
}

// validProviders is the set of allowed provider type strings.
var validProviders = map[string]bool{
	model.ProviderOpenAI:    true,
	model.ProviderAnthropic: true,
	model.ProviderGemini:    true,
	model.ProviderDeepSeek:  true,
	model.ProviderGLM:       true,
	model.ProviderQwen:      true,
	model.ProviderKimi:      true,
	model.ProviderMiniMax:   true,
}

func isValidProvider(provider string) bool {
	return validProviders[provider]
}
