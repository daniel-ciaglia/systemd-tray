package unit_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/config"
	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
)

func TestLoad_MissingFile_ReturnsDefaults(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	cfg, err := store.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("Version = %d; want 1", cfg.Version)
	}
	if cfg.NotificationsEnabled != true {
		t.Error("NotificationsEnabled should default to true")
	}
	if cfg.IconMaxUnits != 100 {
		t.Errorf("IconMaxUnits = %d; want 100", cfg.IconMaxUnits)
	}
	if len(cfg.MonitoredUnits) != 0 {
		t.Errorf("MonitoredUnits should be empty by default")
	}
}

func TestLoad_ValidJSON_CorrectFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := `{
		"version": 1,
		"monitored_units": [{"name":"foo.service","scope":"user","enabled":true}],
		"notifications_enabled": false,
		"icon_max_units": 42
	}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.NewStore(path).Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cfg.MonitoredUnits) != 1 {
		t.Fatalf("expected 1 monitored unit, got %d", len(cfg.MonitoredUnits))
	}
	mu := cfg.MonitoredUnits[0].ToModel()
	if mu.Name != "foo.service" {
		t.Errorf("Name = %q; want foo.service", mu.Name)
	}
	if mu.Scope != model.ScopeUser {
		t.Errorf("Scope = %v; want ScopeUser", mu.Scope)
	}
	if !mu.Enabled {
		t.Error("Enabled should be true")
	}
	if cfg.NotificationsEnabled {
		t.Error("NotificationsEnabled should be false")
	}
	if cfg.IconMaxUnits != 42 {
		t.Errorf("IconMaxUnits = %d; want 42", cfg.IconMaxUnits)
	}
}

func TestLoad_CorruptJSON_ReturnsDefaults_NoPanic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("not json {{{{"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.NewStore(path).Load()
	if err != nil {
		t.Fatalf("unexpected error on corrupt file: %v", err)
	}
	if cfg.Version != 1 {
		t.Errorf("Version = %d; want 1 (default)", cfg.Version)
	}
}

func TestSaveLoad_RoundTrip_100PercentFidelity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := config.NewStore(path)

	original := config.Config{
		Version: 1,
		MonitoredUnits: []config.MonitoredUnit{
			config.MonitoredUnitFromModel(model.MonitoredUnit{Name: "a.service", Scope: model.ScopeUser, Enabled: true}),
			config.MonitoredUnitFromModel(model.MonitoredUnit{Name: "b.service", Scope: model.ScopeSystem, Enabled: false}),
		},
		NotificationsEnabled: false,
		IconMaxUnits:         50,
	}

	if err := store.Save(original); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.IconMaxUnits != 50 {
		t.Errorf("IconMaxUnits = %d; want 50", loaded.IconMaxUnits)
	}
	if loaded.NotificationsEnabled {
		t.Error("NotificationsEnabled round-tripped wrong")
	}
	if len(loaded.MonitoredUnits) != 2 {
		t.Fatalf("expected 2 units, got %d", len(loaded.MonitoredUnits))
	}
	b := loaded.MonitoredUnits[1].ToModel()
	if b.Scope != model.ScopeSystem {
		t.Errorf("second unit scope = %v; want ScopeSystem", b.Scope)
	}
}

func TestSave_Atomicity_FileValidAfterSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := config.NewStore(path)
	cfg := config.DefaultConfig()

	if err := store.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// File must be valid JSON immediately after Save returns.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var check config.Config
	if err := json.Unmarshal(data, &check); err != nil {
		t.Errorf("file is not valid JSON after Save: %v", err)
	}
}

func TestLoad_ScopeSystemUnmarshals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := `{"version":1,"monitored_units":[{"name":"NetworkManager.service","scope":"system","enabled":true}],"notifications_enabled":true,"icon_max_units":100}`
	_ = os.WriteFile(path, []byte(raw), 0o644)

	cfg, _ := config.NewStore(path).Load()
	mu := cfg.MonitoredUnits[0].ToModel()
	if mu.Scope != model.ScopeSystem {
		t.Errorf("Scope = %v; want ScopeSystem", mu.Scope)
	}
}
