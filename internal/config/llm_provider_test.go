package config

import (
	"strings"
	"testing"
)

func TestLoadLLMDefaults(t *testing.T) {
	setValidConfigEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LLMProvider != "claude" || cfg.LLMModel != "claude-haiku-5-5" {
		t.Fatalf("LLM defaults = provider %q, model %q", cfg.LLMProvider, cfg.LLMModel)
	}
}

func TestLoadOpenAICompatibleProvider(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("LLM_MODE", "live")
	t.Setenv("LLM_PROVIDER", "openai-compatible")
	t.Setenv("LLM_BASE_URL", "https://generativelanguage.googleapis.com/v1beta/openai/")
	t.Setenv("LLM_MODEL", "gemini-test")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LLMProvider != "openai-compatible" ||
		cfg.LLMBaseURL != "https://generativelanguage.googleapis.com/v1beta/openai/" ||
		cfg.LLMModel != "gemini-test" {
		t.Fatalf("LLM settings = provider %q, base URL %q, model %q",
			cfg.LLMProvider, cfg.LLMBaseURL, cfg.LLMModel)
	}
}

func TestLoadRejectsUnknownLLMProvider(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("LLM_PROVIDER", "unknown")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LLM_PROVIDER") {
		t.Fatalf("Load() error = %v, want invalid LLM_PROVIDER", err)
	}
}

func TestLoadRequiresModelForLiveOpenAICompatibleProvider(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("LLM_MODE", "live")
	t.Setenv("LLM_PROVIDER", "openai-compatible")
	t.Setenv("LLM_MODEL", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "LLM_MODEL") {
		t.Fatalf("Load() error = %v, want missing LLM_MODEL", err)
	}
}

func TestLoadRejectsHTTPBaseURLInProduction(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("LLM_MODE", "live")
	t.Setenv("LLM_PROVIDER", "openai-compatible")
	t.Setenv("LLM_MODEL", "test-model")
	t.Setenv("LLM_BASE_URL", "http://example.test/v1")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("Load() error = %v, want HTTPS requirement", err)
	}
}
