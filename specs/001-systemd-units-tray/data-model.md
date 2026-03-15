# Data Model: systemd Units Tray

**Date**: 2026-03-15
**Branch**: `001-systemd-units-tray`

---

## Entities

### MonitoredUnit

A unit the user has explicitly chosen to include in the tray monitoring view.
Persisted in AppConfiguration.

| Field | Type | Constraints |
|---|---|---|
| `Name` | `string` | Non-empty; valid systemd unit name including suffix (e.g., `foo.service`) |
| `Scope` | `UnitScope` (enum) | `ScopeUser` or `ScopeSystem` |
| `Enabled` | `bool` | `true` = shown in tray; `false` = saved but hidden (for future use) |

**Invariants**:
- `Name` MUST include the unit type suffix (`.service`, `.socket`, `.timer`, etc.).
- `Scope` MUST be set correctly; mixing session-bus and system-bus lookups for the
  same entry is not permitted.
- The combination `(Name, Scope)` is unique within a configuration — no duplicates.

**State transitions** (for `Enabled`):
```
hidden (Enabled=false) ──enable──► shown (Enabled=true)
shown  (Enabled=true)  ──disable──► hidden (Enabled=false)
shown/hidden           ──remove──► deleted from list
```

---

### UnitState

The live runtime state of a systemd unit, derived from the systemd D-Bus interface.
Not persisted — always refreshed from systemd.

| Field | Type | Source |
|---|---|---|
| `Name` | `string` | `UnitStatus.Name` from go-systemd |
| `ActiveState` | `ActiveState` (enum) | `UnitStatus.ActiveState` |
| `SubState` | `string` | `UnitStatus.SubState` (e.g., `running`, `exited`) |
| `LoadState` | `string` | `UnitStatus.LoadState` (e.g., `loaded`, `not-found`) |
| `Description` | `string` | `UnitStatus.Description` |
| `Path` | `dbus.ObjectPath` | D-Bus object path for the unit |

**ActiveState enum values**:

| Value | Tray dot color | Meaning |
|---|---|---|
| `active` | Green `#23c45e` | Unit is running/listening/mounted |
| `inactive` | Grey `#6b7280` | Unit is stopped, not running |
| `failed` | Red `#e5534b` | Unit failed to start or exited abnormally |
| `activating` | Amber `#f0a030` | Unit is in the process of starting |
| `deactivating` | Amber `#f0a030` | Unit is in the process of stopping |
| `maintenance` | Amber `#f0a030` | Unit is in maintenance/reloading state |
| `unknown` | Grey `#6b7280` | State cannot be determined (D-Bus unavailable) |

---

### UnitFilter

User-defined criteria for narrowing the unit list shown in the settings window.
Ephemeral (not persisted — resets when the settings window closes).

| Field | Type | Default |
|---|---|---|
| `Types` | `[]UnitType` | All types (empty slice = no filter) |
| `NamePattern` | `string` | Empty = no name filter |
| `Scope` | `UnitScope` | `ScopeUser` (system units require explicit switch) |

**UnitType enum values**: `service`, `socket`, `timer`, `path`, `mount`,
`target`, `scope`. (Extensible — unknown types are passed through unchanged.)

**Filter logic** (AND conditions):
- If `Types` is non-empty: only units whose suffix matches one of the listed types.
- If `NamePattern` is non-empty: only units whose name contains the pattern
  (case-insensitive substring match).
- `Scope` selects which D-Bus connection is queried.

**System-unit filter constraint**: When `Scope = ScopeSystem`, `NamePattern` MUST
be non-empty before results are returned. This prevents displaying the full list of
hundreds of system units.

---

### AppConfiguration

The persisted settings document. Stored as JSON at
`$XDG_CONFIG_HOME/systemd-tray/config.json`.

| Field | Type | Default | Notes |
|---|---|---|---|
| `Version` | `int` | `1` | Schema version for future migration |
| `MonitoredUnits` | `[]MonitoredUnit` | `[]` | Empty on first launch |
| `NotificationsEnabled` | `bool` | `true` | Desktop notification on action failure |
| `IconMaxUnits` | `int` | `100` | Max dots rendered in matrix (0 = unlimited) |

**Persistence rules**:
- File MUST be written atomically (write to temp file → rename) to prevent
  corruption on crash.
- If the file does not exist, defaults are used and the file is created on first
  config change.
- If the file cannot be parsed (corrupt JSON, schema mismatch), the application
  falls back to defaults and logs a warning; it MUST NOT crash.
- Config MUST be written whenever `MonitoredUnits` changes or preferences change.

---

## State Transitions

### Unit lifecycle in the monitored set

```
[All system units]
       │
       │ user adds unit in settings
       ▼
[MonitoredUnit, Enabled=true]
       │                    │
       │ user disables      │ unit uninstalled from OS
       ▼                    ▼
[MonitoredUnit,      [auto-removed from
 Enabled=false]       MonitoredUnits list]
       │
       │ user re-enables
       ▼
[MonitoredUnit, Enabled=true]
       │
       │ user removes
       ▼
     (gone)
```

### Application startup state machine

```
INITIALIZING
    │ D-Bus session bus available?
    ├─no──► ERROR_STATE (icon shows error indicator)
    │            │ bus becomes available
    │            ▼
    │       INITIALIZING (retry)
    │
    ▼
LOADING_CONFIG ($XDG_CONFIG_HOME/systemd-tray/config.json)
    │
    ▼
SUBSCRIBING_TO_SYSTEMD (call Subscribe() + SubscribeUnits)
    │
    ▼
RUNNING (normal operation — icon visible, events flowing)
    │
    │ D-Bus connection lost
    ▼
RECONNECTING (back-off retry, icon shows grey/error state)
    │ reconnected
    ▼
RUNNING
```

---

## Relationships

```
AppConfiguration
  └── []MonitoredUnit (1..N)
           │
           │ matched by (Name, Scope)
           ▼
        UnitState (0..1 — may be nil if unit is not loaded)

UnitFilter (transient, used in settings window only)
  └── filters → []UnitStatus (from systemd D-Bus ListUnits)
```

---

## Configuration File Schema (JSON)

```json
{
  "version": 1,
  "monitored_units": [
    {
      "name": "ssh-agent.service",
      "scope": "user",
      "enabled": true
    },
    {
      "name": "NetworkManager.service",
      "scope": "system",
      "enabled": true
    }
  ],
  "notifications_enabled": true,
  "icon_max_units": 100
}
```

**Scope values in JSON**: `"user"` | `"system"`.

**Migration policy**: If `version` < current schema version, the application
applies in-memory migrations before use and writes the upgraded file. Each
migration step MUST be documented in the source code alongside the version bump.
