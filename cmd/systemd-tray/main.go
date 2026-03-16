// Package main is the entry point for systemd-tray.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/diamondburned/gotk4/pkg/glib/v2"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/config"
	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	sysd "codeberg.org/daniel-ciaglia/systemd-tray/internal/systemd"
	traypkg "codeberg.org/daniel-ciaglia/systemd-tray/internal/tray"
	"codeberg.org/daniel-ciaglia/systemd-tray/internal/ui"
)

// version is set at build time via -ldflags "-X main.version=..."
var version = "dev"

// Application-level state — only accessed on the GTK main thread,
// except where noted. backoffMs is only touched from idle/timeout callbacks
// (also the GTK main thread).
var (
	gtkApp    *gtk.Application
	appCtx    context.Context
	appCancel context.CancelFunc

	cfgStore config.Store
	cfg      config.Config

	trayIcon      traypkg.Icon
	watcher       sysd.Watcher
	userCtrl      sysd.Controller
	systemCtrl    sysd.Controller
	systemWatcher sysd.Watcher

	unitState         = map[string]string{} // unit name → ActiveState; GTK thread only
	sysUnitState      = map[string]string{} // system unit name → ActiveState
	backoffMs    uint = 1000                // reconnect delay; doubles on each failure

	settingsWin ui.SettingsWindow
)

func main() {
	app := gtk.NewApplication("com.example.systemd-tray", 0)
	app.ConnectActivate(func() {
		onActivate(app)
	})
	os.Exit(app.Run(os.Args))
}

// onActivate is called on the GTK main thread when the GLib event loop is ready.
func onActivate(app *gtk.Application) {
	gtkApp = app

	// Create a context cancelled on SIGTERM/SIGINT.
	appCtx, appCancel = signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	log.Printf("systemd-tray %s starting", version)

	// Keep the application alive without any windows.
	app.Hold()

	// Watch for OS signals; marshal shutdown to GTK thread.
	go func() {
		<-appCtx.Done()
		glib.IdleAdd(func() { shutdown() })
	}()

	// Load persisted configuration (returns defaults on first run).
	cfgStore = config.NewStore("")
	var err error
	cfg, err = cfgStore.Load()
	if err != nil {
		log.Printf("WARNING: config load: %v", err)
	}

	// Register the SNI tray icon.
	trayIcon, err = traypkg.NewIcon(appCtx)
	if err != nil {
		log.Fatalf("systemd-tray: register tray icon: %v", err)
	}

	// Create user D-Bus controller for start/stop actions.
	userCtrl, err = sysd.NewUserController(appCtx)
	if err != nil {
		log.Printf("systemd-tray: user controller unavailable: %v", err)
	}

	// System controller uses pkexec — no connection needed at startup.
	systemCtrl = sysd.NewSystemController()

	// Connect to systemd and begin watching.
	connectWatcher()
}

// connectWatcher opens a user-session D-Bus connection and streams unit events.
// On failure it enters RECONNECTING with exponential back-off.
func connectWatcher() {
	w, err := sysd.NewUserWatcher(appCtx)
	if err != nil {
		log.Printf("systemd-tray: D-Bus connect failed: %v", err)
		showErrorIcon()
		scheduleReconnect()
		return
	}

	ch, err := w.Subscribe(appCtx)
	if err != nil {
		_ = w.Close()
		log.Printf("systemd-tray: D-Bus subscribe failed: %v", err)
		showErrorIcon()
		scheduleReconnect()
		return
	}

	watcher = w
	backoffMs = 1000

	// Populate initial state.
	if snapshot, err := w.Units(appCtx, model.ScopeUser); err == nil {
		for _, s := range snapshot {
			unitState[s.Name] = s.ActiveState
		}
	} else {
		log.Printf("systemd-tray: initial snapshot failed: %v", err)
	}

	refreshDisplay()
	go watchUpdates(ch, w)

	// Periodic state sync: poll every 2 s as a reliable fallback for missed events.
	glib.TimeoutAdd(2000, func() bool {
		if watcher == nil || appCtx.Err() != nil {
			return false
		}
		snap := watcher
		go func() {
			snapshot, err := snap.Units(appCtx, model.ScopeUser)
			if err != nil {
				return
			}
			glib.IdleAdd(func() {
				for _, s := range snapshot {
					unitState[s.Name] = s.ActiveState
				}
				refreshDisplay()
			})
		}()
		return true
	})
}

// connectSystemWatcher opens the system D-Bus for read-only monitoring.
// Called lazily when the first ScopeSystem unit is added.
func connectSystemWatcher() {
	if systemWatcher != nil {
		return
	}
	w, err := sysd.NewSystemWatcher(appCtx)
	if err != nil {
		log.Printf("systemd-tray: system watcher unavailable: %v", err)
		return
	}
	ch, err := w.Subscribe(appCtx)
	if err != nil {
		_ = w.Close()
		log.Printf("systemd-tray: system subscribe failed: %v", err)
		return
	}
	systemWatcher = w

	if snapshot, err := w.Units(appCtx, model.ScopeSystem); err == nil {
		for _, s := range snapshot {
			sysUnitState[s.Name] = s.ActiveState
		}
	}

	go watchSystemUpdates(ch, w)
}

func watchUpdates(ch <-chan model.UnitUpdate, w sysd.Watcher) {
	defer func() { _ = w.Close() }()
	for update := range ch {
		u := update
		glib.IdleAdd(func() { handleUpdate(u) })
	}
	glib.IdleAdd(func() {
		if appCtx.Err() != nil {
			return
		}
		log.Printf("systemd-tray: D-Bus connection lost; will reconnect")
		scheduleReconnect()
	})
}

func watchSystemUpdates(ch <-chan model.UnitUpdate, w sysd.Watcher) {
	defer func() { _ = w.Close() }()
	for update := range ch {
		u := update
		glib.IdleAdd(func() { handleSystemUpdate(u) })
	}
}

// handleUpdate applies a UnitUpdate to user unitState and refreshes display.
// T016: when Removed==true and the unit is monitored, remove it from config.
func handleUpdate(u model.UnitUpdate) {
	if u.Removed {
		delete(unitState, u.Name)
		// T016: auto-remove from MonitoredUnits if it was tracked.
		removed := false
		filtered := cfg.MonitoredUnits[:0]
		for _, mu := range cfg.MonitoredUnits {
			m := mu.ToModel()
			if m.Name == u.Name && m.Scope == model.ScopeUser {
				removed = true
				continue
			}
			filtered = append(filtered, mu)
		}
		if removed {
			cfg.MonitoredUnits = filtered
			if err := cfgStore.Save(cfg); err != nil {
				log.Printf("systemd-tray: save config after unit removal: %v", err)
			}
		}
	} else {
		unitState[u.Name] = u.ActiveState
	}
	refreshDisplay()
}

func handleSystemUpdate(u model.UnitUpdate) {
	if u.Removed {
		delete(sysUnitState, u.Name)
	} else {
		sysUnitState[u.Name] = u.ActiveState
	}
	refreshDisplay()
}

func scheduleReconnect() {
	showErrorIcon()
	delay := min(backoffMs, 30_000)
	backoffMs = delay * 2
	glib.TimeoutAdd(delay, func() bool {
		connectWatcher()
		return false
	})
}

// refreshDisplay refreshes both the icon pixmap and the context menu.
func refreshDisplay() {
	refreshIcon()
	refreshMenu()
}

func refreshIcon() {
	if trayIcon == nil {
		return
	}
	states := buildDisplayStates()
	if err := trayIcon.Update(states); err != nil {
		log.Printf("systemd-tray: icon update failed: %v", err)
	}
}

func refreshMenu() {
	if trayIcon == nil {
		return
	}
	unitStates := buildMenuUnitStates()
	items := traypkg.BuildMenuItems(unitStates, onStart, onStop)

	// Wire the Settings and Quit sentinel entries.
	for i := range items {
		switch items[i].Label {
		case "Settings":
			items[i].OnStart = func() {
				glib.IdleAdd(func() { openSettings() })
			}
		case "Quit":
			items[i].OnStart = func() {
				glib.IdleAdd(func() { shutdown() })
			}
		}
	}

	if err := trayIcon.SetMenu(items); err != nil {
		log.Printf("systemd-tray: menu update failed: %v", err)
	}
}

// buildDisplayStates returns UnitDisplayState slice for all enabled monitored units.
func buildDisplayStates() []model.UnitDisplayState {
	var states []model.UnitDisplayState
	for _, mu := range cfg.MonitoredUnits {
		mmu := mu.ToModel()
		if !mmu.Enabled {
			continue
		}
		var activeState string
		var ok bool
		if mmu.Scope == model.ScopeUser {
			activeState, ok = unitState[mmu.Name]
		} else {
			activeState, ok = sysUnitState[mmu.Name]
		}
		if !ok {
			activeState = model.ActiveStateUnknown
		}
		states = append(states, model.UnitDisplayState{
			Name:        mmu.Name,
			ActiveState: activeState,
		})
		if cfg.IconMaxUnits > 0 && len(states) >= cfg.IconMaxUnits {
			break
		}
	}
	return states
}

// buildMenuUnitStates returns UnitState slice for all enabled monitored units.
func buildMenuUnitStates() []model.UnitState {
	var states []model.UnitState
	for _, mu := range cfg.MonitoredUnits {
		mmu := mu.ToModel()
		if !mmu.Enabled {
			continue
		}
		var activeState string
		var ok bool
		if mmu.Scope == model.ScopeUser {
			activeState, ok = unitState[mmu.Name]
		} else {
			activeState, ok = sysUnitState[mmu.Name]
		}
		if !ok {
			activeState = model.ActiveStateUnknown
		}
		states = append(states, model.UnitState{
			Name:        mmu.Name,
			ActiveState: activeState,
			Scope:       mmu.Scope,
		})
	}
	return states
}

// onStart runs a start action for the given unit in a goroutine.
// Called from the tray library's goroutine (not the GTK thread).
func onStart(name string, scope model.UnitScope) {
	// Optimistic feedback: show activating state immediately.
	glib.IdleAdd(func() {
		if scope == model.ScopeUser {
			unitState[name] = model.ActiveStateActivating
		} else {
			sysUnitState[name] = model.ActiveStateActivating
		}
		refreshDisplay()
	})

	ctrl := controllerFor(scope)
	go func() {
		err := ctrl.StartUnit(appCtx, name, scope)
		traypkg.ClearInFlight(name)
		if err != nil && !errors.Is(err, sysd.ErrAuthCancelled) {
			traypkg.NotifyError(name, "start", err.Error(), cfg.NotificationsEnabled)
		} else if err == nil {
			traypkg.NotifyInfo(name, "start", cfg.NotificationsEnabled)
		}
		go syncStateAndRefresh(scope)
	}()
}

// onStop runs a stop action for the given unit in a goroutine.
// Called from the tray library's goroutine (not the GTK thread).
func onStop(name string, scope model.UnitScope) {
	// Optimistic feedback: show deactivating state immediately.
	glib.IdleAdd(func() {
		if scope == model.ScopeUser {
			unitState[name] = model.ActiveStateDeactivating
		} else {
			sysUnitState[name] = model.ActiveStateDeactivating
		}
		refreshDisplay()
	})

	ctrl := controllerFor(scope)
	go func() {
		err := ctrl.StopUnit(appCtx, name, scope)
		traypkg.ClearInFlight(name)
		if err != nil && !errors.Is(err, sysd.ErrAuthCancelled) {
			traypkg.NotifyError(name, "stop", err.Error(), cfg.NotificationsEnabled)
		} else if err == nil {
			traypkg.NotifyInfo(name, "stop", cfg.NotificationsEnabled)
		}
		go syncStateAndRefresh(scope)
	}()
}

// syncStateAndRefresh re-queries the watcher for the given scope and refreshes the display.
// Must be called from a goroutine (performs blocking D-Bus calls).
func syncStateAndRefresh(scope model.UnitScope) {
	if scope == model.ScopeUser {
		if watcher == nil {
			return
		}
		snapshot, err := watcher.Units(appCtx, model.ScopeUser)
		if err == nil {
			glib.IdleAdd(func() {
				for _, s := range snapshot {
					unitState[s.Name] = s.ActiveState
				}
				refreshDisplay()
			})
		}
	} else {
		if systemWatcher == nil {
			return
		}
		snapshot, err := systemWatcher.Units(appCtx, model.ScopeSystem)
		if err == nil {
			glib.IdleAdd(func() {
				for _, s := range snapshot {
					sysUnitState[s.Name] = s.ActiveState
				}
				refreshDisplay()
			})
		}
	}
}

func controllerFor(scope model.UnitScope) sysd.Controller {
	if scope == model.ScopeSystem {
		return systemCtrl
	}
	return userCtrl
}

func showErrorIcon() {
	if trayIcon == nil {
		return
	}
	_ = trayIcon.Update([]model.UnitDisplayState{
		{Name: "error", ActiveState: model.ActiveStateFailed},
	})
}

// openSettings shows the settings window. Lazily creates it on first call.
func openSettings() {
	if settingsWin == nil {
		settingsWin = ui.NewSettingsWindow(&appController{}, version)
	}
	settingsWin.Show()
}

// appController implements ui.SettingsController, bridging the settings window
// to the application's config store and watcher.
type appController struct{}

func (c *appController) AddUnit(name string, scope model.UnitScope) error {
	// Enforce (Name, Scope) uniqueness.
	for _, mu := range cfg.MonitoredUnits {
		existing := mu.ToModel()
		if existing.Name == name && existing.Scope == scope {
			return nil // already monitored
		}
	}
	cfg.MonitoredUnits = append(cfg.MonitoredUnits,
		config.MonitoredUnitFromModel(model.MonitoredUnit{Name: name, Scope: scope, Enabled: true}),
	)
	if err := cfgStore.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	// Lazily connect system watcher when the first system unit is added.
	if scope == model.ScopeSystem {
		connectSystemWatcher()
	}
	refreshDisplay()
	return nil
}

func (c *appController) RemoveUnit(name string, scope model.UnitScope) error {
	filtered := cfg.MonitoredUnits[:0]
	for _, mu := range cfg.MonitoredUnits {
		existing := mu.ToModel()
		if existing.Name == name && existing.Scope == scope {
			continue
		}
		filtered = append(filtered, mu)
	}
	cfg.MonitoredUnits = filtered
	if err := cfgStore.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	refreshDisplay()
	return nil
}

func (c *appController) NotificationsEnabled() bool {
	return cfg.NotificationsEnabled
}

func (c *appController) SetNotificationsEnabled(enabled bool) error {
	cfg.NotificationsEnabled = enabled
	if err := cfgStore.Save(cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}

func (c *appController) ListAvailable(ctx context.Context, filter model.UnitFilter) ([]model.UnitState, error) {
	var (
		units []model.UnitState
		err   error
	)
	if filter.Scope == model.ScopeSystem {
		if systemWatcher == nil {
			connectSystemWatcher()
		}
		if systemWatcher == nil {
			return nil, fmt.Errorf("system watcher unavailable")
		}
		units, err = systemWatcher.Units(ctx, model.ScopeSystem)
	} else {
		if watcher == nil {
			return nil, fmt.Errorf("user watcher not connected")
		}
		units, err = watcher.Units(ctx, model.ScopeUser)
	}
	if err != nil {
		return nil, err
	}

	result := filter.Apply(units)

	// Mark units that are already in the monitored set so the UI can
	// initialise checkboxes correctly.
	monitored := make(map[string]bool, len(cfg.MonitoredUnits))
	for _, mu := range cfg.MonitoredUnits {
		if mu.ToModel().Scope == filter.Scope {
			monitored[mu.Name] = true
		}
	}
	for i := range result {
		result[i].Monitored = monitored[result[i].Name]
	}
	return result, nil
}

func shutdown() {
	appCancel()
	if watcher != nil {
		_ = watcher.Close()
		watcher = nil
	}
	if systemWatcher != nil {
		_ = systemWatcher.Close()
		systemWatcher = nil
	}
	if userCtrl != nil {
		_ = userCtrl.Close()
		userCtrl = nil
	}
	if trayIcon != nil {
		_ = trayIcon.Close()
		trayIcon = nil
	}
	gtkApp.Release()
}
