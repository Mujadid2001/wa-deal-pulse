package config

import "testing"

func TestRunMigrationsDefaults(t *testing.T) {
	setValidConfigEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load development config: %v", err)
	}
	if cfg.RunMigrations {
		t.Fatal("RUN_MIGRATIONS should default to false in development")
	}

	setValidConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("LLM_MODE", "live")
	t.Setenv("WA_MODE", "live")
	t.Setenv("SHEETS_MODE", "live")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("load production config: %v", err)
	}
	if !cfg.RunMigrations {
		t.Fatal("RUN_MIGRATIONS should default to true in production")
	}
}

func TestRunMigrationsExplicitValues(t *testing.T) {
	setValidConfigEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("LLM_MODE", "live")
	t.Setenv("WA_MODE", "live")
	t.Setenv("SHEETS_MODE", "live")
	t.Setenv("RUN_MIGRATIONS", "false")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.RunMigrations {
		t.Fatal("RUN_MIGRATIONS=false should disable startup migrations")
	}

	t.Setenv("RUN_MIGRATIONS", "not-a-bool")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid RUN_MIGRATIONS")
	}
}
