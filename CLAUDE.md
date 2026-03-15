# systemd-tray Development Guidelines

Auto-generated from all feature plans. Last updated: 2026-03-15

## Active Technologies

- Go 1.26 (`CGO_ENABLED=1`, `GOARCH=amd64`, `GOOS=linux`) (001-systemd-units-tray)
- JSON config file at `$XDG_CONFIG_HOME/systemd-tray/config.json` (001-systemd-units-tray)

## Project Structure

```text
cmd/systemd-tray/main.go     # entry point — wires packages together
internal/
  config/                    # AppConfiguration JSON persistence
  model/                     # MonitoredUnit, UnitState, UnitScope, UnitFilter
  systemd/                   # go-systemd D-Bus watcher + controller
  tray/                      # SNI tray icon (deedles.dev/tray) + icon renderer
  ui/                        # GTK4 settings window (gotk4)
tests/
  integration/               # real D-Bus tests (require live systemd --user)
  unit/                      # config/model unit tests
assets/
  systemd-tray.svg           # static app icon
  systemd-tray.desktop       # XDG launcher
  autostart/                 # XDG autostart entry
  polkit/                    # polkit .policy file
```

## Key Dependencies

- `github.com/diamondburned/gotk4/pkg/v0.3.1` — GTK4 bindings (settings window only)
- `github.com/coreos/go-systemd/v22` — systemd D-Bus API
- `github.com/godbus/dbus/v5` — underlying D-Bus transport
- `deedles.dev/tray v0.1.10` — StatusNotifierItem tray icon (pure Go)

## Commands

```bash
task build          # dev build → dist/systemd-tray
task build:release  # release build (amd64, stripped, version ldflag)
task test           # go test -race ./tests/unit/...
task lint           # golangci-lint run ./...
task lint:fix       # golangci-lint run --fix ./...
task fmt            # gofumpt -w .
task fmt:check      # check formatting without modifying (CI)
task vet            # go vet ./...
task fix            # go fix ./...
task tidy           # go mod tidy + go mod verify
task deadcode       # deadcode -test ./...
task check          # full pre-commit gate (fmt:check → fix → vet → lint → deadcode → test)
task install        # build:release + install to ~/.local
task uninstall      # remove from ~/.local
task clean          # remove dist/ and build cache
```

`CGO_ENABLED=1 CC=clang` are set via the Taskfile top-level `env:` block and apply to all tasks.

## Code Style

- Standard Go formatting enforced by `gofumpt` (stricter than `gofmt`)
- Linters: golangci-lint with `gocritic`, `misspell`, `nilerr`, `errorlint`,
  `contextcheck`, `revive` enabled; `exhaustruct` and `lll` disabled
- Package coupling: `internal/*` packages communicate only through interfaces
  injected by `main`; no direct cross-package imports
- Error handling: all D-Bus and GTK4 errors MUST be handled or propagated;
  no `_` discards on error returns
- Context propagation: all D-Bus calls MUST accept `context.Context`

## Architecture Notes

- GTK4 (`gotk4`) is used **only** for the settings window. It is NOT used for the
  tray icon. GTK4 removed `GtkStatusIcon`; tray is handled via SNI + D-Bus.
- Tray icon is programmatically rendered: `image.RGBA` (Go stdlib) → ARGB32 bytes
  for the SNI wire format.
- User units use the session bus (`NewUserConnectionContext`) — no privileges needed.
- System units use the system bus — start/stop goes via `pkexec systemctl`.
- Config is persisted atomically (write-to-temp → rename) to prevent corruption.

## CI/CD

- Release workflow: `.github/workflows/release.yml`
- Trigger: `git push origin vX.Y.Z` tag
- Runner: `ubuntu-24.04` (pinned), amd64 only
- Artifacts: `dist/systemd-tray-<version>-linux-amd64.tar.gz` + `.sha256`
- Unit tests run on every push/PR; integration tests require manual run

## Recent Changes

- 001-systemd-units-tray: Added amd64-only target, GitHub Actions release workflow,
  user documentation (quickstart)

<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
