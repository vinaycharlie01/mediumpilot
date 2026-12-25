package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func load(t *testing.T, file string, env map[string]string) (Config, string, error) {
	t.Helper()
	home := t.TempDir()
	if file != "" {
		if err := os.Mkdir(filepath.Join(home, ".mediumpilot"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".mediumpilot", "config.json"), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load(func(name string) string { return env[name] }, home)
	return cfg, home, err
}

func TestDefaults(t *testing.T) {
	cfg, home, err := load(t, "", nil)
	want := Config{DraftsDir: filepath.Join(home, ".mediumpilot", "drafts"), HTTPTimeout: 15 * time.Second}
	if err != nil || cfg != want {
		t.Errorf("cfg = %+v, err = %v, want %+v", cfg, err, want)
	}
}

func TestEnvironmentOverridesFile(t *testing.T) {
	file := `{"username":"@ada","http_timeout":"5s","log_level":"warn"}`
	cfg, _, err := load(t, file, nil)
	if err != nil || cfg.Username != "ada" || cfg.HTTPTimeout != 5*time.Second || cfg.LogLevel != slog.LevelWarn {
		t.Errorf("cfg = %+v, err = %v", cfg, err)
	}
	cfg, home, err := load(t, file, map[string]string{
		"MEDIUMPILOT_TOPIC": "golang", "MEDIUMPILOT_LOG_LEVEL": "debug", "MEDIUMPILOT_DRAFTS_DIR": "~/writing",
	})
	if err != nil || cfg.Username != "" || cfg.Topic != "golang" || cfg.LogLevel != slog.LevelDebug {
		t.Errorf("cfg = %+v, err = %v", cfg, err)
	}
	if want := filepath.Join(home, "writing"); cfg.DraftsDir != want {
		t.Errorf("DraftsDir = %q, want %q", cfg.DraftsDir, want)
	}
}

func TestInvalidSettings(t *testing.T) {
	tests := map[string]struct {
		file string
		env  map[string]string
	}{
		"two feeds":        {file: `{"username":"a","topic":"b"}`},
		"unknown key":      {file: `{"user":"a"}`},
		"broken json":      {file: `{`},
		"relative drafts":  {file: `{"drafts_dir":"drafts"}`},
		"bad timeout":      {file: `{"http_timeout":"soon"}`},
		"negative timeout": {file: `{"http_timeout":"-1s"}`},
		"bad level":        {file: `{"log_level":"loud"}`},
		"missing file":     {env: map[string]string{"MEDIUMPILOT_CONFIG": "/does/not/exist.json"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if cfg, _, err := load(t, tt.file, tt.env); err == nil {
				t.Errorf("no error, cfg = %+v", cfg)
			}
		})
	}
}
