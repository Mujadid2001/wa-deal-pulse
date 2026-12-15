package config

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	SESSION_SECRET      = "SESSION_SECRET"
	ADMIN_EMAIL         = "ADMIN_EMAIL"
	ADMIN_PASSWORD_HASH = "ADMIN_PASSWORD_HASH"
)

type Config struct {
	AppEnv             string
	HTTPAddr           string
	RunMigrations      bool
	PublicBaseURL      string
	DatabaseURL        string
	RedisURL           string
	TestDatabaseURL    string
	TestRedisURL       string
	MasterKey          string
	SessionSecret      string
	AdminEmail         string
	AdminPasswordHash  string
	LLMMode            string
	LLMProvider        string
	LLMBaseURL         string
	LLMModel           string
	WAMode             string
	SheetsMode         string
	AnthropicModel     string
	AnthropicFallback  string
	WAGraphVersion     string
	GoogleSAJSONB64    string
	FirstFollowupHours int
	TakeoverHours      int
	WATemplateFollowup string
	WATemplateBrief    string
	LLMFallbackText    string
}

func Load() (*Config, error) {
	required := []string{
		"DATABASE_URL",
		"REDIS_URL",
		"MASTER_KEY",
		SESSION_SECRET,
		ADMIN_EMAIL,
		ADMIN_PASSWORD_HASH,
	}

	var missing []string
	for _, varName := range required {
		if strings.TrimSpace(os.Getenv(varName)) == "" {
			missing = append(missing, varName)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required environment variables: %v", missing)
	}

	firstFollowupHours, err := getEnvInt("FIRST_FOLLOWUP_HOURS", 22)
	if err != nil {
		return nil, err
	}
	takeoverHours, err := getEnvInt("TAKEOVER_HOURS", 24)
	if err != nil {
		return nil, err
	}

	cfg := buildConfig(firstFollowupHours, takeoverHours)
	defaultMigrations := strings.EqualFold(strings.TrimSpace(cfg.AppEnv), "production")
	runMigrations, err := getEnvBool("RUN_MIGRATIONS", defaultMigrations)
	if err != nil {
		return nil, err
	}
	cfg.RunMigrations = runMigrations
	if err := validate(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func buildConfig(firstFollowupHours, takeoverHours int) *Config {
	httpAddr := getEnv("HTTP_ADDR", ":8080")
	if port := os.Getenv("PORT"); port != "" {
		httpAddr = ":" + port
	}
	llmProvider := strings.TrimSpace(getEnv("LLM_PROVIDER", "claude"))
	defaultLLMModel := getEnv("ANTHROPIC_MODEL", "claude-haiku-5-5")
	if strings.EqualFold(llmProvider, "openai-compatible") {
		defaultLLMModel = ""
	}
	return &Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		HTTPAddr:           httpAddr,
		PublicBaseURL:      getEnv("PUBLIC_BASE_URL", "http://localhost:8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		RedisURL:           os.Getenv("REDIS_URL"),
		TestDatabaseURL:    getEnv("TEST_DATABASE_URL", ""),
		TestRedisURL:       getEnv("TEST_REDIS_URL", ""),
		MasterKey:          os.Getenv("MASTER_KEY"),
		SessionSecret:      os.Getenv("SESSION_SECRET"),
		AdminEmail:         os.Getenv("ADMIN_EMAIL"),
		AdminPasswordHash:  os.Getenv("ADMIN_PASSWORD_HASH"),
		LLMMode:            getEnv("LLM_MODE", "fake"),
		LLMProvider:        llmProvider,
		LLMBaseURL:         getEnv("LLM_BASE_URL", ""),
		LLMModel:           getEnv("LLM_MODEL", defaultLLMModel),
		WAMode:             getEnv("WA_MODE", "fake"),
		SheetsMode:         getEnv("SHEETS_MODE", "fake"),
		AnthropicModel:     getEnv("ANTHROPIC_MODEL", "claude-haiku-5-5"),
		AnthropicFallback:  getEnv("ANTHROPIC_FALLBACK_MODEL", "claude-sonnet-5-5"),
		WAGraphVersion:     getEnv("WA_GRAPH_VERSION", "v23.0"),
		GoogleSAJSONB64:    getEnv("GOOGLE_SA_JSON_B64", ""),
		FirstFollowupHours: firstFollowupHours,
		TakeoverHours:      takeoverHours,
		WATemplateFollowup: getEnv("WA_TEMPLATE_FOLLOWUP", "followup_nudge"),
		WATemplateBrief:    getEnv("WA_TEMPLATE_BRIEF", "daily_brief"),
		LLMFallbackText:    getEnv("LLM_FALLBACK_TEXT", "Thanks for your message! A team member will reply shortly."),
	}
}

func validate(cfg *Config) error {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(cfg.MasterKey))
	if err != nil {
		return fmt.Errorf("MASTER_KEY must be valid base64 that decodes to 32 bytes: %w", err)
	}
	if len(decoded) != 32 {
		return fmt.Errorf("MASTER_KEY must decode to 32 bytes, got %d", len(decoded))
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.LLMMode), "fake") &&
		!strings.EqualFold(strings.TrimSpace(cfg.LLMMode), "live") {
		return fmt.Errorf(`LLM_MODE must be "fake" or "live" (got %q)`, cfg.LLMMode)
	}
	switch strings.ToLower(strings.TrimSpace(cfg.LLMProvider)) {
	case "claude":
	case "openai-compatible":
		if strings.EqualFold(cfg.LLMMode, "live") && strings.TrimSpace(cfg.LLMModel) == "" {
			return fmt.Errorf("LLM_MODEL must be set when LLM_PROVIDER is openai-compatible")
		}
		if err := validateLLMBaseURL(cfg.LLMBaseURL, cfg.AppEnv); err != nil {
			return err
		}
	default:
		return fmt.Errorf(`LLM_PROVIDER must be "claude" or "openai-compatible" (got %q)`, cfg.LLMProvider)
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.AppEnv), "production") {
		return nil
	}
	var problems []string
	for _, item := range []struct{ name, value string }{
		{"LLM_MODE", cfg.LLMMode},
		{"WA_MODE", cfg.WAMode},
		{"SHEETS_MODE", cfg.SheetsMode},
	} {
		if !strings.EqualFold(strings.TrimSpace(item.value), "live") {
			problems = append(problems, fmt.Sprintf(`%s must be "live" in production (got %q)`, item.name, item.value))
		}
	}
	if strings.TrimSpace(cfg.AdminPasswordHash) == "" {
		problems = append(problems, "ADMIN_PASSWORD_HASH must be set in production")
	}
	if len(problems) > 0 {
		return fmt.Errorf("invalid production configuration: %s", strings.Join(problems, "; "))
	}
	return nil
}

func validateLLMBaseURL(rawURL, appEnv string) error {
	if strings.TrimSpace(rawURL) == "" {
		return nil
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" ||
		(parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("LLM_BASE_URL must be an http(s) URL without user info, query, or fragment")
	}
	if strings.EqualFold(strings.TrimSpace(appEnv), "production") && parsed.Scheme != "https" {
		return fmt.Errorf("LLM_BASE_URL must use https in production")
	}
	return nil
}

func getEnv(key, defaultVal string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return defaultVal, nil
	}
	intVal, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return intVal, nil
}

func getEnvBool(key string, defaultVal bool) (bool, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return defaultVal, nil
	}
	boolVal, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", key, err)
	}
	return boolVal, nil
}
