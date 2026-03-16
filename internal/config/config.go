// Package config handles reading and writing application configuration.
package config

import (
	"encoding/json"
	"fmt"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
)

// Store reads and writes AppConfiguration atomically.
type Store interface {
	// Load reads the configuration from disk. Returns DefaultConfig if the
	// file does not exist. Logs a warning and returns defaults on parse error.
	Load() (Config, error)

	// Save writes the configuration atomically via a temp-file rename.
	Save(cfg Config) error
}

// Config is the in-memory representation of AppConfiguration.
// JSON tags use snake_case to match data-model.md §Configuration File Schema.
type Config struct {
	Version              int             `json:"version"`
	MonitoredUnits       []MonitoredUnit `json:"monitored_units"`
	NotificationsEnabled bool            `json:"notifications_enabled"`
	IconMaxUnits         int             `json:"icon_max_units"`
}

// MonitoredUnit is the config-layer view of a monitored unit. The Scope field
// marshals/unmarshals as "user"/"system" strings.
type MonitoredUnit struct {
	Name    string      `json:"name"`
	Scope   scopeString `json:"scope"`
	Enabled bool        `json:"enabled"`
}

// ToModel converts to the domain model type.
func (m MonitoredUnit) ToModel() model.MonitoredUnit {
	return model.MonitoredUnit{
		Name:    m.Name,
		Scope:   model.UnitScope(m.Scope),
		Enabled: m.Enabled,
	}
}

// MonitoredUnitFromModel converts from the domain model type.
func MonitoredUnitFromModel(mu model.MonitoredUnit) MonitoredUnit {
	return MonitoredUnit{
		Name:    mu.Name,
		Scope:   scopeString(mu.Scope),
		Enabled: mu.Enabled,
	}
}

// scopeString is a model.UnitScope that marshals as "user"/"system".
type scopeString model.UnitScope

func (s scopeString) MarshalJSON() ([]byte, error) {
	if model.UnitScope(s) == model.ScopeSystem {
		return json.Marshal("system")
	}
	return json.Marshal("user")
}

func (s *scopeString) UnmarshalJSON(data []byte) error {
	var str string
	if err := json.Unmarshal(data, &str); err != nil {
		return err
	}
	switch str {
	case "system":
		*s = scopeString(model.ScopeSystem)
	case "user":
		*s = scopeString(model.ScopeUser)
	default:
		return fmt.Errorf("unknown scope %q", str)
	}
	return nil
}

// DefaultConfig returns the default configuration for a first launch.
func DefaultConfig() Config {
	return Config{
		Version:              1,
		MonitoredUnits:       []MonitoredUnit{},
		NotificationsEnabled: true,
		IconMaxUnits:         100,
	}
}
