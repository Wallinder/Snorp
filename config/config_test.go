package config

import (
	"log/slog"
	"os"
	"strings"
	"testing"
)

func TestConfig(t *testing.T) {
	logger := slog.Default()
	t.Cleanup(func() { slog.SetDefault(logger) })
	t.Chdir(t.TempDir())
	if err := os.WriteFile("config.json", []byte(`{"storage":{"file":{"path":"cache"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISCORD_TOKEN", "  ")
	if _, err := NewConfig(); err == nil || !strings.Contains(err.Error(), "DISCORD_TOKEN") {
		t.Fatalf("missing token error: %v", err)
	}
	t.Setenv("DISCORD_TOKEN", " test-token\n")
	cfg, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Bot.Identity.Token != "test-token" || cfg.Storage.FileStorage.Path != "cache" || cfg.Bot.Identity.Intents != 3 {
		t.Fatal("configuration overrides were not applied")
	}
	mode, err := cfg.Storage.FileStorage.DirectoryMode()
	if mode != 0o755 || err != nil {
		t.Fatalf("default mode = %o, %v", mode, err)
	}
}

func TestInvalidDirectoryMode(t *testing.T) {
	for _, p := range []uint32{758, 1777} {
		if _, err := (FileStorageOpts{Permissions: p}).DirectoryMode(); err == nil {
			t.Errorf("expected invalid permissions for %d", p)
		}
	}
}
