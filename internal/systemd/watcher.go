// Package systemd wraps go-systemd/v22/dbus to observe and control systemd units.
// It imports internal/model for shared domain types.
package systemd

import (
	"context"
	"time"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	godbus "github.com/coreos/go-systemd/v22/dbus"
)

// Watcher observes systemd unit state changes in real time.
// See contracts/internal-packages.md §Package: internal/systemd.
type Watcher interface {
	// Units returns a snapshot of the current state of all loaded units.
	Units(ctx context.Context, scope model.UnitScope) ([]model.UnitState, error)

	// Subscribe returns a channel delivering state updates whenever any unit's
	// ActiveState changes. The channel is closed when ctx is cancelled.
	Subscribe(ctx context.Context) (<-chan model.UnitUpdate, error)

	// Close shuts down the D-Bus connection.
	Close() error
}

// NewUserWatcher creates a Watcher connected to the systemd --user session bus.
// See contracts/systemd-dbus.md §Connection Contract.
func NewUserWatcher(ctx context.Context) (Watcher, error) {
	conn, err := godbus.NewUserConnectionContext(ctx)
	if err != nil {
		return nil, err
	}
	return &watcher{conn: conn, scope: model.ScopeUser}, nil
}

// NewSystemWatcher creates a Watcher connected to the system D-Bus.
// Used for read-only monitoring of system units (no privilege needed for reads).
func NewSystemWatcher(ctx context.Context) (Watcher, error) {
	conn, err := godbus.NewSystemConnectionContext(ctx)
	if err != nil {
		return nil, err
	}
	return &watcher{conn: conn, scope: model.ScopeSystem}, nil
}

type watcher struct {
	conn  *godbus.Conn
	scope model.UnitScope
}

// Units returns a snapshot of all currently loaded units on this watcher's bus.
func (w *watcher) Units(ctx context.Context, _ model.UnitScope) ([]model.UnitState, error) {
	statuses, err := w.conn.ListUnitsContext(ctx)
	if err != nil {
		return nil, err
	}
	units := make([]model.UnitState, len(statuses))
	for i, s := range statuses {
		units[i] = model.UnitState{
			Name:        s.Name,
			ActiveState: s.ActiveState,
			SubState:    s.SubState,
			LoadState:   s.LoadState,
			Description: s.Description,
			Path:        string(s.Path),
		}
	}
	return units, nil
}

// Subscribe starts watching for unit state changes.
// conn.Subscribe() MUST be called before signals are delivered —
// see contracts/systemd-dbus.md §Signals Contract.
func (w *watcher) Subscribe(ctx context.Context) (<-chan model.UnitUpdate, error) {
	if err := w.conn.Subscribe(); err != nil {
		return nil, err
	}

	// SubscribeUnitsContext delivers a map[string]*UnitStatus on every change.
	// interval=1s debounces rapid successive changes.
	updateCh, errCh := w.conn.SubscribeUnitsCustomContext(ctx, time.Second, 0,
		func(u1, u2 *godbus.UnitStatus) bool {
			if u1 == nil || u2 == nil {
				return u1 != u2
			}
			return u1.ActiveState != u2.ActiveState
		},
		func(_ string) bool { return true }, // watch all units
	)

	out := make(chan model.UnitUpdate, 32)

	go func() {
		defer close(out)
		for {
			select {
			case changes, ok := <-updateCh:
				if !ok {
					return
				}
				for name, status := range changes {
					update := model.UnitUpdate{
						Name:  name,
						Scope: w.scope,
					}
					if status == nil {
						update.Removed = true
					} else {
						update.ActiveState = status.ActiveState
					}
					select {
					case out <- update:
					case <-ctx.Done():
						return
					}
				}
			case <-errCh:
				// non-fatal subscription error; continue
			case <-ctx.Done():
				return
			}
		}
	}()

	return out, nil
}

// Close unsubscribes and closes the D-Bus connection.
func (w *watcher) Close() error {
	_ = w.conn.Unsubscribe()
	w.conn.Close()
	return nil
}
