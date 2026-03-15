package model

// UnitScope identifies whether a unit belongs to the user session or the system.
type UnitScope int

// UnitScope constants.
const (
	ScopeUser   UnitScope = iota // systemd --user session bus
	ScopeSystem                  // system bus (may require privilege for control)
)

// String returns the JSON/config string representation of the scope.
func (s UnitScope) String() string {
	if s == ScopeSystem {
		return "system"
	}
	return "user"
}

// ActiveState constants mirror systemd's unit ActiveState values.
const (
	ActiveStateActive       = "active"
	ActiveStateInactive     = "inactive"
	ActiveStateFailed       = "failed"
	ActiveStateActivating   = "activating"
	ActiveStateDeactivating = "deactivating"
	ActiveStateMaintenance  = "maintenance"
	ActiveStateUnknown      = "unknown"
)

// MonitoredUnit is a unit the user has explicitly chosen to include in the
// tray monitoring view. Persisted in AppConfiguration.
//
// Invariants:
//   - Name must include the unit type suffix (e.g. "foo.service").
//   - The combination (Name, Scope) must be unique within a configuration.
type MonitoredUnit struct {
	Name    string    // e.g. "ssh-agent.service"
	Scope   UnitScope // ScopeUser or ScopeSystem
	Enabled bool      // true = shown in tray; false = saved but hidden
}

// UnitState is the live runtime state of a systemd unit. Not persisted —
// always refreshed from systemd via D-Bus.
type UnitState struct {
	Name        string
	ActiveState string // one of the ActiveState* constants
	SubState    string // e.g. "running", "exited"
	LoadState   string // e.g. "loaded", "not-found"
	Description string
	Path        string    // D-Bus object path (stored as string to avoid importing dbus)
	Scope       UnitScope // ScopeUser or ScopeSystem; set by callers that know the scope
	Monitored   bool      // true if this unit is currently in the monitored set
}

// UnitDisplayState is the minimal information needed to render one dot in the
// tray icon matrix.
type UnitDisplayState struct {
	Name        string
	ActiveState string
}

// DotColor returns the hex color string for this unit's current state,
// per the color map defined in data-model.md §ActiveState enum values.
func (u UnitDisplayState) DotColor() string {
	switch u.ActiveState {
	case ActiveStateActive:
		return "#23c45e" // green
	case ActiveStateFailed:
		return "#e5534b" // red
	case ActiveStateActivating, ActiveStateDeactivating, ActiveStateMaintenance:
		return "#f0a030" // amber
	default: // inactive, unknown, or any unrecognised state
		return "#6b7280" // grey
	}
}

// UnitUpdate carries a state-change event from the systemd watcher.
// Used by both the systemd and tray packages.
type UnitUpdate struct {
	Name        string
	Scope       UnitScope
	ActiveState string // current state after the change
	Removed     bool   // true if the unit was unloaded from systemd entirely
}
