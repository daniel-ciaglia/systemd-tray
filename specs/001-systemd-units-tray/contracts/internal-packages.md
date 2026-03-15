# Contract: Internal Package Interfaces

**Branch**: `001-systemd-units-tray`
**Date**: 2026-03-15

These are the Go interface contracts between internal packages. They define the
boundaries that MUST be stable between the packages; implementation details inside
each package may change freely.

---

## Package: `internal/systemd`

Wraps `go-systemd/v22/dbus`. Owns the D-Bus connection lifecycle.

```go
// Watcher observes systemd unit state changes in real time.
type Watcher interface {
    // Units returns a snapshot of the current state of all loaded units
    // matching the given scope.
    Units(ctx context.Context, scope UnitScope) ([]UnitStatus, error)

    // Subscribe returns a channel that delivers state updates whenever
    // a monitored unit's ActiveState changes.
    // The channel is closed when ctx is cancelled.
    Subscribe(ctx context.Context) (<-chan UnitUpdate, error)

    // Close shuts down the D-Bus connections.
    Close() error
}

// Controller sends start/stop commands to systemd.
type Controller interface {
    // StartUnit starts the named unit. For ScopeSystem units, the caller
    // MUST have already obtained polkit authorisation.
    StartUnit(ctx context.Context, name string, scope UnitScope) error

    // StopUnit stops the named unit. Same authorisation requirement.
    StopUnit(ctx context.Context, name string, scope UnitScope) error
}

// UnitUpdate carries a state change event.
type UnitUpdate struct {
    Name        string
    Scope       UnitScope
    ActiveState string // "active", "inactive", "failed", "activating", etc.
    Removed     bool   // true if the unit was unloaded from systemd
}
```

---

## Package: `internal/config`

Owns configuration persistence.

```go
// Store reads and writes AppConfiguration atomically.
type Store interface {
    // Load reads the configuration from disk.
    // Returns a zero-value Config with defaults if the file does not exist.
    Load() (Config, error)

    // Save writes the configuration atomically (write-rename).
    Save(cfg Config) error
}

// Config is the in-memory representation of AppConfiguration.
type Config struct {
    Version              int
    MonitoredUnits       []MonitoredUnit
    NotificationsEnabled bool
    IconMaxUnits         int
}

type MonitoredUnit struct {
    Name    string    // e.g., "ssh-agent.service"
    Scope   UnitScope // ScopeUser | ScopeSystem
    Enabled bool
}

type UnitScope int
const (
    ScopeUser   UnitScope = iota
    ScopeSystem
)
```

---

## Package: `internal/tray`

Owns the SNI tray icon and context menu.

```go
// Icon manages the system tray icon lifecycle.
type Icon interface {
    // Update replaces the icon's dot matrix with the current unit states.
    // Called whenever monitored unit states change.
    Update(units []UnitDisplayState) error

    // SetMenu rebuilds the context menu from the current unit list.
    SetMenu(items []MenuItem) error

    // Close unregisters the SNI item from the session bus.
    Close() error
}

// UnitDisplayState is the minimal data needed to render one dot.
type UnitDisplayState struct {
    Name        string
    ActiveState string
}

// MenuItem represents one entry in the tray context menu.
type MenuItem struct {
    Label    string
    State    string           // displayed as subtitle/state label
    OnStart  func()           // nil if not applicable (already active)
    OnStop   func()           // nil if not applicable (already inactive)
    IsSep    bool             // true for separator entries
}
```

---

## Package: `internal/ui`

Owns the GTK4 settings window.

```go
// SettingsWindow manages the GTK4 configuration interface.
type SettingsWindow interface {
    // Show opens the settings window. Idempotent — calling Show on an
    // already-visible window brings it to the foreground.
    Show()

    // Hide closes the settings window without destroying it (can be
    // re-opened via Show).
    Hide()
}

// SettingsController is the callback interface that the settings window
// uses to communicate changes back to the application core.
type SettingsController interface {
    // AddUnit adds a unit to the monitored set.
    AddUnit(name string, scope UnitScope) error

    // RemoveUnit removes a unit from the monitored set.
    RemoveUnit(name string, scope UnitScope) error

    // ListAvailable returns all units matching the given filter for display
    // in the settings unit browser.
    ListAvailable(ctx context.Context, filter UnitFilter) ([]UnitStatus, error)
}

type UnitFilter struct {
    Types       []string // unit type suffixes, e.g., ["service", "timer"]
    NamePattern string   // substring match; required for ScopeSystem
    Scope       UnitScope
}
```

---

## Dependency Graph

```
cmd/systemd-tray (main)
    ├── internal/config   (no deps on other internal packages)
    ├── internal/systemd  (no deps on other internal packages)
    ├── internal/tray     (no deps on internal/ui or internal/config)
    └── internal/ui       (depends on internal/systemd for ListAvailable)
```

`main` wires the packages together, injecting concrete implementations of each
interface. No package imports another internal package directly — all coupling goes
through interfaces passed via constructors.
