package config

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestLoad_RequiredVarsMissing_AllTogether(t *testing.T) {
	cases := []struct {
		name            string
		unsetVars       []string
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
			required := []string{
				"DATABASE_URL",
				"REDIS_URL",
				"MASTER_KEY",
				"SESSION_SECRET",
				"ADMIN_EMAIL",
				"ADMIN_PASSWORD_HASH",
			}

			for _, key := range required {
				t.Setenv(key, "test_value")
			}

			for _, key := range tc.unsetVars {
				if err := os.Unsetenv(key); err != nil {
					t.Fatalf("unset %s: %v", key, err)
				}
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

func TestLoad_InvalidIntReturnsError(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("REDIS_URL", "redis://test")
	t.Setenv("MASTER_KEY", validTestMasterKey())
	t.Setenv("SESSION_SECRET", "testsecret")
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD_HASH", "testhash")
	t.Setenv("FIRST_FOLLOWUP_HOURS", "not-a-number")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid FIRST_FOLLOWUP_HOURS, got nil")
	}
}

func TestLoad_PORTOverridesHTTPAddr(t *testing.T) {
	t.Setenv("PORT", "9000")
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("REDIS_URL", "redis://test")
	t.Setenv("MASTER_KEY", validTestMasterKey())
	t.Setenv("SESSION_SECRET", "testsecret")
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD_HASH", "testhash")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HTTPAddr != ":9000" {
		t.Errorf("expected HTTPAddr=:9000, got=%s", cfg.HTTPAddr)
	}
}

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("REDIS_URL", "redis://test")
	t.Setenv("MASTER_KEY", validTestMasterKey())
	t.Setenv("SESSION_SECRET", "testsecret")
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD_HASH", "testhash")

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
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("REDIS_URL", "redis://test")
	t.Setenv("MASTER_KEY", validTestMasterKey())
	t.Setenv("SESSION_SECRET", "testsecret")
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD_HASH", "testhash")
	t.Setenv("APP_ENV", "production")
	t.Setenv("HTTP_ADDR", ":3000")
	t.Setenv("PUBLIC_BASE_URL", "https://example.com")
	t.Setenv("LLM_MODE", "live")
	t.Setenv("WA_MODE", "live")
	t.Setenv("SHEETS_MODE", "live")
	t.Setenv("ANTHROPIC_MODEL", "claude-opus-4-8")
	t.Setenv("ANTHROPIC_FALLBACK_MODEL", "claude-sonnet-4-6")
	t.Setenv("WA_GRAPH_VERSION", "v24.0")
	t.Setenv("FIRST_FOLLOWUP_HOURS", "24")
	t.Setenv("TAKEOVER_HOURS", "36")
	t.Setenv("WA_TEMPLATE_FOLLOWUP", "custom_followup")
	t.Setenv("WA_TEMPLATE_BRIEF", "custom_brief")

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
	if cfg.LLMMode != "live" {
		t.Errorf("expected LLMMode=real, got=%s", cfg.LLMMode)
	}
	if cfg.WAMode != "live" {
		t.Errorf("expected WAMode=real, got=%s", cfg.WAMode)
	}
	if cfg.SheetsMode != "live" {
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

func validTestMasterKey() string {
	return base64.StdEncoding.EncodeToString(make([]byte, 32))
}

func setValidConfigEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://test")
	t.Setenv("REDIS_URL", "redis://test")
	t.Setenv("MASTER_KEY", validTestMasterKey())
	t.Setenv("SESSION_SECRET", "testsecret")
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD_HASH", "testhash")
}

func TestLoadRejectsInvalidMasterKey(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"not base64", "testkey", "valid base64"},
		{"too short", base64.StdEncoding.EncodeToString(make([]byte, 16)), "must decode to 32 bytes"},
		{"too long", base64.StdEncoding.EncodeToString(make([]byte, 33)), "must decode to 32 bytes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setValidConfigEnv(t)
			t.Setenv("MASTER_KEY", tc.value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "MASTER_KEY") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want MASTER_KEY error containing %q", err, tc.want)
			}
		})
	}
}

func TestLoadRejectsNonLiveModesInProduction(t *testing.T) {
	for _, envName := range []string{"LLM_MODE", "WA_MODE", "SHEETS_MODE"} {
		t.Run(envName, func(t *testing.T) {
			setValidConfigEnv(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("LLM_MODE", "live")
			t.Setenv("WA_MODE", "live")
			t.Setenv("SHEETS_MODE", "live")
			t.Setenv(envName, "fake")
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), envName) || !strings.Contains(err.Error(), `"live"`) {
				t.Fatalf("error = %v, want clear production error for %s", err, envName)
			}
		})
	}
}

func TestLoadAllowsFakeModesInDevelopment(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("LLM_MODE", "fake")
	t.Setenv("WA_MODE", "fake")
	t.Setenv("SHEETS_MODE", "fake")
	if _, err := Load(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
