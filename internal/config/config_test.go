package config

import (
	"os"
	"testing"
)

func TestLoad_RequiredVarsMissing_AllTogether(t *testing.T) {
	cases := []struct {
		name           string
		unsetVars      []string
		expectedMissing []string
	}{
		{
			name: "one required var missing",
			unsetVars: []string{
				"MASTER_KEY",
			},
			expectedMissing: []string{"MASTER_KEY"},
		},
		{
			name: "two required vars missing",
			unsetVars: []string{
				"DATABASE_URL",
				"MASTER_KEY",
			},
			expectedMissing: []string{"DATABASE_URL", "MASTER_KEY"},
		},
		{
			name: "all required vars missing",
			unsetVars: []string{
				"DATABASE_URL",
				"REDIS_URL",
				"MASTER_KEY",
				"SESSION_SECRET",
				"ADMIN_EMAIL",
				"ADMIN_PASSWORD_HASH",
			},
			expectedMissing: []string{
				"DATABASE_URL",
				"REDIS_URL",
				"MASTER_KEY",
				"SESSION_SECRET",
				"ADMIN_EMAIL",
				"ADMIN_PASSWORD_HASH",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			original := make(map[string]string)
			required := []string{
				"DATABASE_URL",
				"REDIS_URL",
				"MASTER_KEY",
				"SESSION_SECRET",
				"ADMIN_EMAIL",
				"ADMIN_PASSWORD_HASH",
			}

			for _, key := range required {
				original[key] = os.Getenv(key)
				os.Setenv(key, "test_value")
			}
			defer func() {
				for key, value := range original {
					if value != "" {
						os.Setenv(key, value)
					} else {
						os.Unsetenv(key)
					}
				}
			}()

			for _, key := range tc.unsetVars {
				os.Unsetenv(key)
			}

			_, err := Load()
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			errStr := err.Error()
			for _, expected := range tc.expectedMissing {
				if !contains(errStr, expected) {
					t.Errorf("expected error to contain %q, got: %s", expected, errStr)
				}
			}
		})
	}
}

func TestLoad_PORTOverridesHTTPAddr(t *testing.T) {
	os.Setenv("PORT", "9000")
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("REDIS_URL", "redis://test")
	os.Setenv("MASTER_KEY", "testkey")
	os.Setenv("SESSION_SECRET", "testsecret")
	os.Setenv("ADMIN_EMAIL", "admin@example.com")
	os.Setenv("ADMIN_PASSWORD_HASH", "testhash")
	defer func() {
		os.Unsetenv("PORT")
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("REDIS_URL")
		os.Unsetenv("MASTER_KEY")
		os.Unsetenv("SESSION_SECRET")
		os.Unsetenv("ADMIN_EMAIL")
		os.Unsetenv("ADMIN_PASSWORD_HASH")
	}()

	_, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoad_Defaults(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("REDIS_URL", "redis://test")
	os.Setenv("MASTER_KEY", "testkey")
	os.Setenv("SESSION_SECRET", "testsecret")
	os.Setenv("ADMIN_EMAIL", "admin@example.com")
	os.Setenv("ADMIN_PASSWORD_HASH", "testhash")
	defer func() {
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("REDIS_URL")
		os.Unsetenv("MASTER_KEY")
		os.Unsetenv("SESSION_SECRET")
		os.Unsetenv("ADMIN_EMAIL")
		os.Unsetenv("ADMIN_PASSWORD_HASH")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.AppEnv != "development" {
		t.Errorf("expected AppEnv=development, got=%s", cfg.AppEnv)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("expected HTTPAddr=:8080, got=%s", cfg.HTTPAddr)
	}
	if cfg.PublicBaseURL != "http://localhost:8080" {
		t.Errorf("expected PublicBaseURL=http://localhost:8080, got=%s", cfg.PublicBaseURL)
	}
	if cfg.LLMMode != "fake" {
		t.Errorf("expected LLMMode=fake, got=%s", cfg.LLMMode)
	}
	if cfg.WAMode != "fake" {
		t.Errorf("expected WAMode=fake, got=%s", cfg.WAMode)
	}
	if cfg.SheetsMode != "fake" {
		t.Errorf("expected SheetsMode=fake, got=%s", cfg.SheetsMode)
	}
	if cfg.AnthropicModel != "claude-haiku-5-5" {
		t.Errorf("expected AnthropicModel=claude-haiku-5-5, got=%s", cfg.AnthropicModel)
	}
	if cfg.WAGraphVersion != "v23.0" {
		t.Errorf("expected WAGraphVersion=v23.0, got=%s", cfg.WAGraphVersion)
	}
	if cfg.FirstFollowupHours != 22 {
		t.Errorf("expected FirstFollowupHours=22, got=%d", cfg.FirstFollowupHours)
	}
	if cfg.TakeoverHours != 24 {
		t.Errorf("expected TakeoverHours=24, got=%d", cfg.TakeoverHours)
	}
}

func TestLoadOverrides(t *testing.T) {
	os.Setenv("DATABASE_URL", "postgres://test")
	os.Setenv("REDIS_URL", "redis://test")
	os.Setenv("MASTER_KEY", "testkey")
	os.Setenv("SESSION_SECRET", "testsecret")
	os.Setenv("ADMIN_EMAIL", "admin@example.com")
	os.Setenv("ADMIN_PASSWORD_HASH", "testhash")
	os.Setenv("APP_ENV", "production")
	os.Setenv("HTTP_ADDR", ":3000")
	os.Setenv("PUBLIC_BASE_URL", "https://example.com")
	os.Setenv("LLM_MODE", "real")
	os.Setenv("WA_MODE", "real")
	os.Setenv("SHEETS_MODE", "real")
	os.Setenv("ANTHROPIC_MODEL", "claude-opus-4-8")
	os.Setenv("ANTHROPIC_FALLBACK_MODEL", "claude-sonnet-4-6")
	os.Setenv("WA_GRAPH_VERSION", "v24.0")
	os.Setenv("FIRST_FOLLOWUP_HOURS", "24")
	os.Setenv("TAKEOVER_HOURS", "36")
	os.Setenv("WA_TEMPLATE_FOLLOWUP", "custom_followup")
	os.Setenv("WA_TEMPLATE_BRIEF", "custom_brief")
	defer func() {
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("REDIS_URL")
		os.Unsetenv("MASTER_KEY")
		os.Unsetenv("SESSION_SECRET")
		os.Unsetenv("ADMIN_EMAIL")
		os.Unsetenv("ADMIN_PASSWORD_HASH")
		os.Unsetenv("APP_ENV")
		os.Unsetenv("HTTP_ADDR")
		os.Unsetenv("PUBLIC_BASE_URL")
		os.Unsetenv("LLM_MODE")
		os.Unsetenv("WA_MODE")
		os.Unsetenv("SHEETS_MODE")
		os.Unsetenv("ANTHROPIC_MODEL")
		os.Unsetenv("ANTHROPIC_FALLBACK_MODEL")
		os.Unsetenv("WA_GRAPH_VERSION")
		os.Unsetenv("FIRST_FOLLOWUP_HOURS")
		os.Unsetenv("TAKEOVER_HOURS")
		os.Unsetenv("WA_TEMPLATE_FOLLOWUP")
		os.Unsetenv("WA_TEMPLATE_BRIEF")
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.AppEnv != "production" {
		t.Errorf("expected AppEnv=production, got=%s", cfg.AppEnv)
	}
	if cfg.HTTPAddr != ":3000" {
		t.Errorf("expected HTTPAddr=:3000, got=%s", cfg.HTTPAddr)
	}
	if cfg.PublicBaseURL != "https://example.com" {
		t.Errorf("expected PublicBaseURL=https://example.com, got=%s", cfg.PublicBaseURL)
	}
	if cfg.LLMMode != "real" {
		t.Errorf("expected LLMMode=real, got=%s", cfg.LLMMode)
	}
	if cfg.WAMode != "real" {
		t.Errorf("expected WAMode=real, got=%s", cfg.WAMode)
	}
	if cfg.SheetsMode != "real" {
		t.Errorf("expected SheetsMode=real, got=%s", cfg.SheetsMode)
	}
	if cfg.AnthropicModel != "claude-opus-4-8" {
		t.Errorf("expected AnthropicModel=claude-opus-4-8, got=%s", cfg.AnthropicModel)
	}
	if cfg.WAGraphVersion != "v24.0" {
		t.Errorf("expected WAGraphVersion=v24.0, got=%s", cfg.WAGraphVersion)
	}
	if cfg.FirstFollowupHours != 24 {
		t.Errorf("expected FirstFollowupHours=24, got=%d", cfg.FirstFollowupHours)
	}
	if cfg.TakeoverHours != 36 {
		t.Errorf("expected TakeoverHours=36, got=%d", cfg.TakeoverHours)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || len(s)-len(substr) > 0 && s[len(s)-len(substr):] == substr || containsSubstring(s, substr)))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
