package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

type jsonStore struct {
	path string
}

// NewStore returns a Store that persists configuration as JSON at the given
// path. If path is empty, it resolves to $XDG_CONFIG_HOME/systemd-tray/config.json
// (falling back to ~/.config/systemd-tray/config.json).
func NewStore(path string) Store {
	if path == "" {
		path = defaultConfigPath()
	}
	return &jsonStore{path: path}
}

func defaultConfigPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "systemd-tray", "config.json")
}

// Load reads the configuration from disk.
// Returns DefaultConfig if the file does not exist.
// Returns DefaultConfig (with a logged warning) if the file is corrupt.
func (s *jsonStore) Load() (Config, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return DefaultConfig(), fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Printf("WARNING: config file %s is corrupt (%v); using defaults", s.path, err)
		return DefaultConfig(), nil
	}

	cfg = migrate(cfg)
	return cfg, nil
}

// Save writes the configuration atomically (write temp → rename).
// The temp file is created in the same directory as the config file to
// guarantee the rename is within the same filesystem.
func (s *jsonStore) Save(cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(s.path), "config-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}

	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("rename config: %w", err)
	}
	return nil
}

// migrate applies in-memory schema migrations for older config versions.
// Each migration step is documented alongside its version bump.
func migrate(cfg Config) Config {
	// Version 1 is the initial schema; no migrations needed yet.
	if cfg.Version < 1 {
		cfg.Version = 1
	}
	// Ensure defaults for fields that may be zero in older files.
	if cfg.IconMaxUnits == 0 {
		cfg.IconMaxUnits = 100
	}
	if cfg.MonitoredUnits == nil {
		cfg.MonitoredUnits = []MonitoredUnit{}
	}
	return cfg
}
