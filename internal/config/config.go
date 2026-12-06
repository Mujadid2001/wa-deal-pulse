package config

import (
	"fmt"
	"os"
	"strconv"
)

const (
	SESSION_SECRET      = "SESSION_SECRET"
	ADMIN_EMAIL         = "ADMIN_EMAIL"
	ADMIN_PASSWORD_HASH = "ADMIN_PASSWORD_HASH"
)

type Config struct {
	AppEnv             string
	HTTPAddr           string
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
		if os.Getenv(varName) == "" {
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

	var port string
	if port = os.Getenv("PORT"); port != "" {
		return &Config{
			AppEnv:             getEnv("APP_ENV", "development"),
			HTTPAddr:           ":" + port,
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
		}, nil
	}

	return &Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		HTTPAddr:           getEnv("HTTP_ADDR", ":8080"),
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
	}, nil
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
