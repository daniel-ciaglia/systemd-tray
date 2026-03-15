# Contract: systemd D-Bus Interface

**Interface**: `org.freedesktop.systemd1`
**Object path**: `/org/freedesktop/systemd1`
**Library**: `github.com/coreos/go-systemd/v22/dbus`

---

## Connection Contract

| Scope | Bus | Function |
|---|---|---|
| User units | Session bus (`$DBUS_SESSION_BUS_ADDRESS`) | `dbus.NewUserConnectionContext(ctx)` |
| System units | System bus (`/run/dbus/system_bus_socket`) | `dbus.NewSystemConnectionContext(ctx)` |

Both connections MUST be closed via `conn.Close()` when the application exits.
Each connection is long-lived (created at startup, reused for all operations).

---

## Methods Used

### List all loaded units

```
Manager.ListUnits() → []UnitStatus
```
- Returns all currently *loaded* units (not all installed units).
- Filtering by state: `Manager.ListUnitsFiltered(states []string)`.
- Filtering by name: `Manager.ListUnitsByNames(names []string)`.

### Start a unit

```
Manager.StartUnit(name string, mode string) → jobID
```
- `mode`: `"replace"` (cancel conflicting pending job).
- Returns a D-Bus job object path; completion signaled via `JobRemoved`.
- Caller MUST pass a result channel: `conn.StartUnitContext(ctx, name, "replace", ch)`.
- Result values in channel: `"done"`, `"failed"`, `"cancelled"`, `"timeout"`.

### Stop a unit

```
Manager.StopUnit(name string, mode string) → jobID
```
- Same pattern as `StartUnit`; result values same.

### Get unit property

```
Unit.Get("ActiveState") → string
```
- Via `conn.GetUnitPropertyContext(ctx, unitName, propertyName)`.

---

## Signals Contract

`Subscribe()` MUST be called once per connection before any signals are delivered.

| Signal | Interface | Trigger |
|---|---|---|
| `UnitNew(name, path)` | `org.freedesktop.systemd1.Manager` | Unit loaded into systemd |
| `UnitRemoved(name, path)` | `org.freedesktop.systemd1.Manager` | Unit unloaded |
| `JobNew(id, job, unit)` | `org.freedesktop.systemd1.Manager` | Job queued (start/stop initiated) |
| `JobRemoved(id, job, unit, result)` | `org.freedesktop.systemd1.Manager` | Job finished |
| `PropertiesChanged(iface, changed, invalidated)` | `org.freedesktop.DBus.Properties` | Unit state changed |

Preferred subscription method for the tray watcher:
```
conn.SubscribeUnitsContext(ctx, interval) → (updateCh, errCh)
```
`updateCh` delivers `map[string]*UnitStatus` — keys are unit names; a `nil` value
means the unit was removed. The `interval` parameter sets debounce duration (1 second
is appropriate for a tray application).

---

## Error Handling Contract

| Error condition | Required behaviour |
|---|---|
| Connection refused at startup | Enter `ERROR_STATE`; retry with exponential back-off |
| `StartUnit`/`StopUnit` result = `"failed"` | Emit desktop notification; set dot to red |
| `StartUnit`/`StopUnit` result = `"cancelled"` | Show brief in-menu indicator; no notification |
| `GetUnitProperty` returns not-found | Treat `ActiveState` as `"unknown"` |
| D-Bus connection dropped during operation | Enter `RECONNECTING`; queue pending operations |

---

## System Unit Privilege Contract

- All system-bus `StartUnitContext` / `StopUnitContext` calls MUST be preceded by
  a polkit privilege check/prompt.
- The application MUST NOT send a start/stop command on the system bus without
  explicit user confirmation via the polkit dialog.
- Implementation: wrap the action in `exec.Command("pkexec", "systemctl", verb, name)`.
  Do not call the system-bus `StartUnit` D-Bus method directly from the main process.
- Monitoring (read-only `GetUnitProperty`, `SubscribeUnits`) on the system bus does
  NOT require elevated privileges and MUST NOT trigger a polkit prompt.
