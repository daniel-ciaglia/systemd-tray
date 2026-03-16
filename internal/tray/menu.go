package tray

import (
	"fmt"
	"sync"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	"github.com/godbus/dbus/v5"
)

// inFlight tracks unit names for which a start/stop action is already running,
// preventing double-clicks from dispatching duplicate commands.
var inFlight sync.Map

// pastTense maps action verbs to their past-tense form for notification messages.
var pastTense = map[string]string{
	"start": "started",
	"stop":  "stopped",
}

// BuildMenuItems builds the context menu item slice for the given unit states.
// onStart and onStop are called with the unit name and scope when the user
// clicks the corresponding action; they run in a goroutine (see T019).
//
// Menu structure:
//
//	<one entry per unit>
//	── separator ──
//	Settings
//	Quit
//
// The "Settings" and "Quit" entries have nil OnStart/OnStop; the caller (main.go)
// fills their callbacks by replacing the sentinel entries after the call.
func BuildMenuItems(
	units []model.UnitState,
	onStart func(name string, scope model.UnitScope),
	onStop func(name string, scope model.UnitScope),
) []MenuItem {
	items := make([]MenuItem, 0, len(units)+3)

	for _, u := range units {
		scope := u.Scope
		name := u.Name

		var start, stop func()

		// Only set callbacks when no action is already in flight for this unit.
		if _, busy := inFlight.Load(name); !busy {
			switch u.ActiveState {
			case model.ActiveStateActive:
				stop = func() {
					inFlight.Store(name, struct{}{})
					onStop(name, scope)
				}
			case model.ActiveStateInactive, model.ActiveStateFailed:
				start = func() {
					inFlight.Store(name, struct{}{})
					onStart(name, scope)
				}
				// activating/deactivating: both nil (debounce)
			}
		}

		items = append(items, MenuItem{
			Label:   name,
			State:   u.ActiveState,
			OnStart: start,
			OnStop:  stop,
		})
	}

	items = append(items,
		MenuItem{IsSep: true},
		MenuItem{Label: "Settings"},
		MenuItem{Label: "Quit"},
	)
	return items
}

// ClearInFlight removes name from the in-flight set once a start/stop
// action has completed (success or failure). Called by main.go after
// the goroutine finishes.
func ClearInFlight(name string) {
	inFlight.Delete(name)
}

// NotifyError sends a desktop notification for a failed unit action.
// Does nothing if enabled is false.
// Uses org.freedesktop.Notifications on the session bus (fire-and-forget).
func NotifyError(unitName, verb, detail string, enabled bool) {
	if !enabled {
		return
	}
	body := fmt.Sprintf("Failed to %s %s: %s", verb, unitName, detail)
	sendNotification("dialog-error", "systemd-tray", body, 5000)
}

// NotifyInfo sends a desktop notification confirming a completed unit action.
// Does nothing if enabled is false.
func NotifyInfo(unitName, verb string, enabled bool) {
	if !enabled {
		return
	}
	action, ok := pastTense[verb]
	if !ok {
		action = verb + "ed"
	}
	sendNotification("dialog-information", unitName, action, 3000)
}

// sendNotification sends a desktop notification via org.freedesktop.Notifications.
// Fire-and-forget: errors are silently discarded.
func sendNotification(icon, summary, body string, timeoutMs int32) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	obj := conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications")
	call := obj.Call(
		"org.freedesktop.Notifications.Notify", 0,
		"systemd-tray",            // app_name
		uint32(0),                 // replaces_id
		icon,                      // app_icon
		summary,                   // summary
		body,                      // body
		[]string(nil),             // actions
		map[string]dbus.Variant{}, // hints
		timeoutMs,                 // expire_timeout (ms)
	)
	_ = call.Err
}
