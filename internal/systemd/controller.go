package systemd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	godbus "github.com/coreos/go-systemd/v22/dbus"
)

// ErrAuthCancelled is returned by systemController when the polkit dialog is
// dismissed by the user (pkexec exit code 126).
var ErrAuthCancelled = errors.New("authentication cancelled")

// Controller sends start/stop commands to systemd.
// See contracts/internal-packages.md §Package: internal/systemd.
type Controller interface {
	// StartUnit starts the named unit.
	StartUnit(ctx context.Context, name string, scope model.UnitScope) error

	// StopUnit stops the named unit.
	StopUnit(ctx context.Context, name string, scope model.UnitScope) error

	// Close releases any held resources.
	Close() error
}

// NewUserController creates a Controller that acts on the systemd --user bus.
func NewUserController(ctx context.Context) (Controller, error) {
	conn, err := godbus.NewUserConnectionContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("user D-Bus connection: %w", err)
	}
	return &userController{conn: conn}, nil
}

type userController struct {
	conn *godbus.Conn
}

// StartUnit starts name on the session bus.
// Returns nil on "done" or "cancelled" (see systemd-dbus.md §Error Handling Contract).
func (c *userController) StartUnit(ctx context.Context, name string, _ model.UnitScope) error {
	return c.runJob(ctx, "start", name, func(ch chan<- string) error {
		_, err := c.conn.StartUnitContext(ctx, name, "replace", ch)
		return err
	})
}

// StopUnit stops name on the session bus.
func (c *userController) StopUnit(ctx context.Context, name string, _ model.UnitScope) error {
	return c.runJob(ctx, "stop", name, func(ch chan<- string) error {
		_, err := c.conn.StopUnitContext(ctx, name, "replace", ch)
		return err
	})
}

func (c *userController) Close() error {
	c.conn.Close()
	return nil
}

// runJob dispatches a start/stop job, waits for its completion signal, and
// maps the result string to the error semantics defined in the D-Bus contract.
func (c *userController) runJob(ctx context.Context, verb, name string, dispatch func(chan<- string) error) error {
	ch := make(chan string, 1)
	if err := dispatch(ch); err != nil {
		return fmt.Errorf("%s %s: %w", verb, name, err)
	}
	select {
	case result := <-ch:
		switch result {
		case "done":
			return nil
		case "cancelled":
			return nil // user-visible cancel — not a failure
		default:
			return fmt.Errorf("%s %s: job result %q", verb, name, result)
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}

// NewSystemController creates a Controller that manages system units via pkexec.
// No D-Bus connection is held; each action forks pkexec.
func NewSystemController() Controller {
	return &systemController{}
}

type systemController struct{}

// StartUnit starts a system unit via pkexec (polkit prompt).
// Returns ErrAuthCancelled if the user dismisses the dialog (exit code 126).
func (c *systemController) StartUnit(ctx context.Context, name string, _ model.UnitScope) error {
	return c.runPkexec(ctx, "start", name)
}

// StopUnit stops a system unit via pkexec.
func (c *systemController) StopUnit(ctx context.Context, name string, _ model.UnitScope) error {
	return c.runPkexec(ctx, "stop", name)
}

func (c *systemController) Close() error { return nil }

func (c *systemController) runPkexec(ctx context.Context, verb, name string) error {
	cmd := exec.CommandContext(ctx, "pkexec", "systemctl", "--system", verb, name)
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 126 {
			return ErrAuthCancelled
		}
		return fmt.Errorf("pkexec systemctl %s %s: %w", verb, name, err)
	}
	return nil
}
