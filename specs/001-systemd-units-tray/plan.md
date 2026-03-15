# Implementation Plan: systemd Units Tray

**Branch**: `001-systemd-units-tray` | **Date**: 2026-03-15 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `specs/001-systemd-units-tray/spec.md`

---

## Summary

A Linux desktop system-tray application written in Go 1.26 with GTK4 that displays
the live status of user-selected systemd units as a matrix of colored dots on a dark
icon (Tailscale-style). Users start/stop units via a tray context menu. A GTK4
settings window allows include/exclude of units with type-based filtering. System-wide
units are opt-in and require polkit privilege elevation for control actions.

Target: Linux amd64 only. Released as a static tarball via GitHub Actions on tag push.

---

## Technical Context

**Language/Version**: Go 1.26 (`CGO_ENABLED=1`, `GOARCH=amd64`, `GOOS=linux`)
**Primary Dependencies**:
- `github.com/diamondburned/gotk4/pkg/v0.3.1` — GTK4 Go bindings (settings window)
- `github.com/coreos/go-systemd/v22` — systemd D-Bus high-level API
- `github.com/godbus/dbus/v5` — underlying D-Bus transport
- `deedles.dev/tray v0.1.10` — StatusNotifierItem (SNI) tray icon, pure Go
- `github.com/fogleman/gg` — optional 2D graphics for anti-aliased dot rendering

**Storage**: JSON config file at `$XDG_CONFIG_HOME/systemd-tray/config.json`
**Testing**: `go test` (unit + integration); integration tests require a live
`systemd --user` session; integration tests do not run in CI (no D-Bus on hosted runners)
**Target Platform**: Linux amd64 desktop with SNI-compatible system tray and systemd
user session; Wayland and X11 both supported
**Project Type**: Desktop application (background tray daemon + optional settings window)
**Performance Goals**: Tray icon visible within 500 ms of session start; state updates
within 2 seconds; idle CPU < 0.5% single core; idle memory < 50 MB RSS
**Constraints**: amd64 only; no cross-compilation; polkit for system unit control
**Scale/Scope**: Single-user desktop application; 0–100 monitored units; single binary
**CI/CD**: GitHub Actions; release on `v*.*.*` tag push; `ubuntu-24.04` runner

---

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

### Pre-Phase 0 Check

| Principle | Status | Notes |
|---|---|---|
| I. Code Quality | ✅ PASS | Single binary; no speculative abstractions; interface injection for testability |
| II. Testing Standards | ✅ PASS | Integration tests use real systemd session bus (no mocks); unit tests for config/model; CI runs unit tests |
| III. UX Consistency | ✅ PASS | Color scheme and dot matrix spec defined; error states visible; user docs in quickstart |
| IV. Performance | ✅ PASS | Event-driven (SNI signals + systemd Subscribe); no polling; performance budgets in spec |
| V. Documentation Sync | ✅ PASS | User docs in quickstart.md; README updated on release; Taskfile `install` updates desktop DB |

**Pre-Phase 0 verdict**: All gates pass. Research may proceed.

### Post-Phase 1 Re-check

| Principle | Status | Notes |
|---|---|---|
| I. Code Quality | ✅ PASS | Clean package boundaries per contracts; dependency graph is acyclic |
| II. Testing Standards | ✅ PASS | Unit tests run in CI; integration tests documented in quickstart with manual prerequisite |
| III. UX Consistency | ✅ PASS | Color map in data-model; all error states have defined visual states; user docs complete |
| IV. Performance | ✅ PASS | `SubscribeUnitsContext` is event-driven; no polling loop in design |
| V. Documentation Sync | ✅ PASS | Quickstart validated; README update is a release-phase task; GitHub Actions workflow documented |

**Post-Phase 1 verdict**: All gates pass. Implementation may proceed.

---

## Project Structure

### Documentation (this feature)

```text
specs/001-systemd-units-tray/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output (user documentation)
├── contracts/
│   ├── systemd-dbus.md          # systemd D-Bus method/signal contracts
│   ├── internal-packages.md     # Go interface contracts between packages
│   └── github-actions.md        # CI/CD workflow design contract
└── tasks.md             # Phase 2 output (/speckit.tasks — not yet created)
```

### Source Code (repository root)

```text
cmd/
└── systemd-tray/
    └── main.go              # Entry point — wires packages together

internal/
├── config/
│   ├── config.go            # AppConfiguration struct + Store interface
│   └── store.go             # JSON file persistence (atomic write-rename)
├── model/
│   ├── unit.go              # MonitoredUnit, UnitState, UnitScope enums
│   └── filter.go            # UnitFilter logic
├── systemd/
│   ├── watcher.go           # Watcher interface impl (go-systemd subscribe)
│   └── controller.go        # Controller interface impl (start/stop)
├── tray/
│   ├── icon.go              # SNI icon lifecycle (deedles.dev/tray)
│   ├── icon_draw.go         # Programmatic dot-matrix ARGB32 rendering
│   └── menu.go              # Context menu items and callbacks
└── ui/
    ├── settings.go          # GTK4 settings window (gotk4)
    └── unitlist.go          # Unit list widget with type filter

tests/
├── integration/
│   └── systemd_test.go      # Real D-Bus integration tests (not run in CI)
└── unit/
    ├── config_test.go
    └── model_test.go

assets/
├── systemd-tray.svg             # Scalable app icon
├── systemd-tray.desktop         # XDG launcher entry
├── autostart/
│   └── systemd-tray.desktop     # XDG autostart entry
└── polkit/
    └── com.example.systemd-tray.policy

.github/
└── workflows/
    └── release.yml              # GitHub Actions release workflow

Taskfile.yml                 # Build automation
.golangci.yml                # Linter configuration
go.mod
go.sum
README.md
LICENSE
```

**Structure Decision**: Single project layout at repository root. Standard Go
`cmd/` + `internal/` convention. No monorepo or multi-module setup warranted for a
single binary application. `internal/` enforces package boundaries at the Go toolchain
level.

---

## Taskfile Design

```yaml
# Taskfile.yml — representative task list
# Full YAML content produced during T001

tasks:
  default:   # task --list
  clean:     # rm -rf dist/
  fix:       # CGO_ENABLED=1 go fix ./...
  vet:       # CGO_ENABLED=1 go vet ./...
  fmt:       # gofumpt -w .
  lint:      # deps: [fmt] → CGO_ENABLED=1 golangci-lint run ./...
  test:      # CGO_ENABLED=1 go test -race ./...
  build:     # deps: [lint] → CGO_ENABLED=1 GOARCH=amd64 go build -ldflags ... -o dist/systemd-tray
  install:   # deps: [build] → install binary + desktop + icons to ~/.local
  release:   # deps: [clean, build] → tarball + sha256
```

`build` depends on `lint`; `lint` depends on `fmt`. This enforces the
formatting → linting → compilation gate on every build.

---

## GitHub Actions Release Workflow Design

**Trigger**: `on: push: tags: ['v*.*.*']`

**Runner**: `ubuntu-24.04` (pinned — not `ubuntu-latest`, for build reproducibility)

**Permissions**: `contents: write` (required to create releases and upload assets)

**Job sequence**:
1. `actions/checkout@v4` with `fetch-depth: 0` (needed for `git describe --tags`)
2. Install apt dependencies: `libgtk-4-dev gobject-introspection pkg-config`
3. `actions/setup-go@v6` with `go-version: '1.26'`
4. Install Taskfile: `go install github.com/go-task/task/v3/cmd/task@latest`
5. Install golangci-lint: `curl -sSfL ... | sh`
6. Install gofumpt: `go install mvdan.cc/gofumpt@latest`
7. `task release` (runs clean → fmt → lint → build → tarball + sha256)
8. `softprops/action-gh-release@v2` — upload `dist/*.tar.gz` and `dist/*.sha256`

**Environment** (job-level, inherited by all steps):
```
CGO_ENABLED: "1"
GOARCH: "amd64"
GOOS: "linux"
```

**Tests**: Unit tests (`go test ./tests/unit/...`) run as a separate `test` job on
every push/PR. The `release` job does not re-run tests — it depends on the tag commit
already having passed CI.

**Artifact naming**: `systemd-tray-<version>-linux-amd64.tar.gz`

---

## Icon Design Specification

**Static app icon** (`assets/systemd-tray.svg`):
- Dark background: `#1b2031`
- 3×3 dot matrix with mixed green/amber/red dots (illustrative)
- Dots: circles at ≈ 30% of canvas width per cell

**Runtime tray icon** (generated by `internal/tray/icon_draw.go`):
- Canvas: 22×22 px (primary); also 16×16 and 32×32 for SNI pixmap array
- Background: `#1b2031`
- Dot colors: active `#23c45e` / failed `#e5534b` / transitioning `#f0a030` / inactive `#6b7280`
- Matrix: smallest N×N grid where N² ≥ unit count; dots centered with equal padding
- Rendered as `image.RGBA`, converted to ARGB32 per-pixel (swap RGBA→ARGB) for SNI

---

## golangci-lint Configuration

File: `.golangci.yml`

**Enabled**: `errcheck`, `gosimple`, `govet`, `ineffassign`, `staticcheck`, `unused`,
`gocritic`, `misspell`, `nilerr`, `errorlint`, `contextcheck`, `revive`

**Disabled**: `exhaustruct` (CGO/GObject structs), `lll` limit raised to 140

**Exclusions**: `_test.go` files exempt from `gosec` and `errcheck`

---

## Complexity Tracking

> No constitution violations found. Table left empty per governance rules.

---

## Phase 0 Completion

All NEEDS CLARIFICATION items resolved in `research.md`:
- GTK4 tray → SNI via `deedles.dev/tray`; GTK4 only for settings window
- D-Bus → `go-systemd/v22` + `godbus/dbus/v5`
- Polkit → `pkexec` + `.policy` file; user units need no elevation
- Config → JSON at XDG_CONFIG_HOME
- Icon → programmatic RGBA → ARGB32
- GitHub Actions → `ubuntu-24.04`, `fetch-depth: 0`, `softprops/action-gh-release@v2`

## Phase 1 Completion

Artifacts produced:
- `data-model.md` — entities, state transitions, JSON schema
- `contracts/systemd-dbus.md` — D-Bus methods, signals, error-handling contract
- `contracts/internal-packages.md` — Go interface contracts for all four packages
- `contracts/github-actions.md` — CI/CD workflow design contract
- `quickstart.md` — user installation guide + developer setup guide
