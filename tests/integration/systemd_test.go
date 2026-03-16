// Package integration contains tests that require a live systemd --user session.
// All tests are skipped automatically if $DBUS_SESSION_BUS_ADDRESS is unset or
// if -short is passed to go test.
package integration_test

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	"codeberg.org/daniel-ciaglia/systemd-tray/internal/systemd"
)

const testUnit = "systemd-tray-test.service"

func TestMain(m *testing.M) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		// No user session bus — skip integration suite entirely.
		os.Exit(0)
	}

	// Create a transient test service.
	if err := exec.Command("systemd-run",
		"--user", "--unit="+testUnit, "sleep", "3600",
	).Run(); err != nil {
		// Non-fatal: unit may already exist from a previous interrupted run.
		_ = err
	}

	code := m.Run()

	// Clean up regardless of test outcome.
	_ = exec.Command("systemctl", "--user", "stop", testUnit).Run()

	os.Exit(code)
}

func requireUserSession(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in -short mode")
	}
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("requires systemd --user (DBUS_SESSION_BUS_ADDRESS unset)")
	}
}

func TestWatcherUnits(t *testing.T) {
	requireUserSession(t)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	w, err := systemd.NewUserWatcher(ctx)
	if err != nil {
		t.Fatalf("NewUserWatcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	units, err := w.Units(ctx, model.ScopeUser)
	if err != nil {
		t.Fatalf("Units: %v", err)
	}

	found := false
	for _, u := range units {
		if u.Name == testUnit {
			found = true
			t.Logf("found %s: ActiveState=%s SubState=%s", u.Name, u.ActiveState, u.SubState)
			break
		}
	}
	if !found {
		t.Errorf("test unit %s not found in unit list (got %d units)", testUnit, len(units))
	}
}

func TestWatcherSubscribe(t *testing.T) {
	requireUserSession(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	w, err := systemd.NewUserWatcher(ctx)
	if err != nil {
		t.Fatalf("NewUserWatcher: %v", err)
	}
	defer func() { _ = w.Close() }()

	ch, err := w.Subscribe(ctx)
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}

	// Stop the test unit externally; expect an update on the channel.
	if err := exec.Command("systemctl", "--user", "stop", testUnit).Run(); err != nil {
		t.Fatalf("systemctl stop: %v", err)
	}

	deadline := time.After(5 * time.Second)
	for {
		select {
		case update, ok := <-ch:
			if !ok {
				t.Fatal("update channel closed unexpectedly")
			}
			if update.Name == testUnit {
				t.Logf("received update for %s: ActiveState=%s Removed=%v",
					update.Name, update.ActiveState, update.Removed)
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for unit state update")
		}
	}
}

func TestControllerRoundTrip(t *testing.T) {
	requireUserSession(t)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ctrl, err := systemd.NewUserController(ctx)
	if err != nil {
		t.Fatalf("NewUserController: %v", err)
	}
	defer func() { _ = ctrl.Close() }()

	// Ensure the unit is stopped first.
	_ = exec.Command("systemctl", "--user", "stop", testUnit).Run()

	if err := ctrl.StartUnit(ctx, testUnit, model.ScopeUser); err != nil {
		t.Fatalf("StartUnit: %v", err)
	}
	t.Log("StartUnit: done")

	if err := ctrl.StopUnit(ctx, testUnit, model.ScopeUser); err != nil {
		t.Fatalf("StopUnit: %v", err)
	}
	t.Log("StopUnit: done")
}
