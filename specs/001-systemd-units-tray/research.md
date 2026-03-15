# Research: systemd Units Tray

**Date**: 2026-03-15
**Branch**: `001-systemd-units-tray`

---

## 1. Go GTK4 Bindings

**Decision**: `github.com/diamondburned/gotk4` (module path `github.com/diamondburned/gotk4/pkg`)

**Current version**: `pkg/v0.3.1` (August 2024, tracks GTK 4.14)

**Rationale**: The only actively maintained, comprehensive Go binding for GTK4.
Auto-generated from GObject introspection data — full GTK4 widget coverage.
`gotk3` covers GTK3 only and is considered legacy. Fyne and gioui have no
native SNI tray support and bring large dependencies.

**Build requirements**: `CGO_ENABLED=1`, `libgtk-4-dev`, `gcc`, `pkg-config`.

**Critical finding — tray icon support**: GTK4 removed `GtkStatusIcon` that existed
in GTK3. GTK4 has **no built-in system tray API**. The SNI protocol must be
implemented separately, decoupled from the GTK4 widget toolkit. GTK4 is only
needed for the settings configuration window.

**Alternatives considered**:
- `gotk3`: GTK3 only, last release 2022.
- `fyne.io/fyne/v2`: Cross-platform but renders custom widgets (not native GTK),
  and its Linux SNI implementation is poorly documented.
- `gioui.org`: Immediate-mode, no tray support.

---

## 2. D-Bus and systemd Integration

### 2a. Low-level D-Bus transport

**Decision**: `github.com/godbus/dbus/v5` (v5.2.2, December 2025)

**Rationale**: The canonical pure-Go D-Bus library. Imported by 1,800+ packages.
No CGO. Powers the entire Go D-Bus ecosystem.

### 2b. systemd high-level wrapper

**Decision**: `github.com/coreos/go-systemd/v22/dbus` (v22.7.0, January 2026)

**Rationale**: Type-safe, context-aware API wrapping godbus. Provides
`ListUnitsContext`, `StartUnitContext`, `StopUnitContext`, `SubscribeUnitsContext`
with proper `UnitStatus` structs. Eliminates hand-coded D-Bus method calls.
Requires Go 1.24+.

**Connection types**:

| Function | Bus | Scope |
|---|---|---|
| `dbus.NewUserConnectionContext(ctx)` | Session bus | `systemd --user` (no privileges needed) |
| `dbus.NewSystemConnectionContext(ctx)` | System bus | System units (polkit required for start/stop) |

**D-Bus bus addresses**:
- Session bus: `$DBUS_SESSION_BUS_ADDRESS` / `$XDG_RUNTIME_DIR/bus`
- System bus: `/run/dbus/system_bus_socket`
- Both use destination `org.freedesktop.systemd1`, object `/org/freedesktop/systemd1`

**Key systemd D-Bus signals (after calling `Subscribe()`)**:
- `UnitNew(name, path)` — unit loaded
- `UnitRemoved(name, path)` — unit unloaded
- `JobRemoved(id, job, unit, result)` — job finished (start/stop completed)
- `PropertiesChanged` on a unit object — state change event

**UnitStatus.ActiveState values**: `active`, `inactive`, `failed`, `activating`,
`deactivating`, `maintenance`, `reloading`.

**Alternatives considered**:
- Raw `godbus/dbus/v5` only: More boilerplate, no type safety; justified only for
  operations not covered by go-systemd (none identified for this feature).

---

## 3. System Tray (StatusNotifierItem)

**Decision**: `deedles.dev/tray` (v0.1.10, November 2025)

**Rationale**: Pure Go, no CGO. Built on godbus/dbus/v5 (already a dependency).
Clean functional-options API. Supports icon pixmaps (required for dynamic icons)
and dbusmenu context menus. Actively maintained (11 releases, latest Nov 2025).

**How SNI registration works**:
1. App connects to the session bus.
2. Exports a D-Bus object implementing `org.kde.StatusNotifierItem`.
3. Requests well-known bus name `org.kde.StatusNotifierItem-<pid>-<seq>`.
4. Calls `RegisterStatusNotifierItem` on the SNI Watcher.
5. The desktop panel (GNOME, KDE, etc.) renders the icon.

**Icon wire format**: ARGB32 byte arrays (`a(iiay)` — array of `(width, height, []byte)`).
Byte order per pixel: Alpha, Red, Green, Blue (not the same as Go's `image.RGBA`).

**Alternative considered**: `github.com/remko/go-sni` — provides `sni.ImagePixmap()`
for easy `image.Image` conversion, but unmaintained since 2022 (zero dependents).
`github.com/getlantern/systray` — requires CGO + `libayatana-appindicator3-dev`,
pulls in GTK3 headers; incompatible with a GTK4-only build.

---

## 4. Tailscale-Style Icon Generation

**Decision**: Programmatic rendering using Go standard library `image/draw` package.
Optionally `github.com/fogleman/gg` for anti-aliased circles (no CGO).

**Design spec (matching Tailscale aesthetic)**:
- Canvas: 22×22 px (standard tray slot) at 1×; also generate 16×16 and 32×32
- Background fill: `#1b2031` (near-black dark navy)
- Dots: filled circles, radius ≈ 2–3 px, spacing calculated from unit count
- Colors:
  - Active: `#23c45e` (green)
  - Failed: `#e5534b` (red)
  - Activating/Deactivating: `#f0a030` (amber)
  - Inactive/Disabled: `#6b7280` (grey)
- Matrix layout: smallest square grid fitting N dots (e.g., 9 units → 3×3)
- Convert `image.RGBA` to ARGB32 for SNI: swap bytes per pixel (RGBA → ARGB)

**Static app icon** (for `.desktop` / launcher): SVG preferred; PNG 48×48 minimum.
The static icon should show a representative 2×2 or 3×3 dot matrix.

---

## 5. Polkit / Privilege Elevation

**Decision**: `exec.Command("pkexec", ...)` with a shipped `.policy` file for
system unit control. No Go polkit binding exists.

**Architecture**:
- User units: No privilege elevation needed. `dbus.NewUserConnectionContext`
  connects to the user session bus; `StartUnitContext`/`StopUnitContext` succeed
  directly.
- System units: Wrap `systemctl` via `pkexec`:
  `exec.Command("pkexec", "systemctl", "start", unitName)`
  This triggers the platform polkit dialog; no custom auth UI is required.

**polkit `.policy` file** at `assets/polkit/com.example.systemd-tray.policy`:
- Action ID: `com.example.systemd-tray.manage-system-unit`
- `allow_active`: `auth_admin_keep` (authenticate once, keep for the session)
- `allow_inactive`: `auth_admin`
- `allow_any`: `auth_admin`

**Simpler alternative**: `pkexec systemctl <verb> <unit>` without a custom policy.
This works but uses a generic policy description rather than an app-specific message.
Shipping a `.policy` file provides a user-friendly authentication prompt.

---

## 6. Configuration Persistence

**Decision**: JSON file at `$XDG_CONFIG_HOME/systemd-tray/config.json`
(falls back to `~/.config/systemd-tray/config.json`).

**Rationale**: Standard XDG user config location. JSON is human-readable,
requires no dependencies, and Go's `encoding/json` handles it natively.

**Alternatives considered**:
- TOML (`github.com/BurntSushi/toml`): More human-friendly but adds a dependency.
- SQLite: Over-engineered for a simple list of unit names.
- GSettings/dconf: Desktop-specific; adds CGO dependency and lock-in.

---

## 7. golangci-lint Configuration

**Default (always-on) linters**: `errcheck`, `gosimple`, `govet`, `ineffassign`,
`staticcheck`, `unused`.

**Additional linters to enable**:
`gocritic`, `misspell`, `nilerr`, `errorlint`, `contextcheck`, `revive`.

**Linters to disable for GTK4/CGO**:
- `exhaustruct`: CGO-generated GObject structs will fail this.
- `lll`: GTK method call chains exceed 100 chars; raise limit to 140 or disable.

---

## 8. Taskfile Tasks

Standard targets required by user:

| Task | Command(s) | Notes |
|---|---|---|
| `clean` | `rm -rf dist/ binary` | Removes build artifacts |
| `fix` | `CGO_ENABLED=1 go fix ./...` | Fixes deprecated API calls |
| `fmt` | `gofumpt -w .` | Formatting |
| `lint` | `CGO_ENABLED=1 golangci-lint run ./...` | Requires CGO for type-check |
| `vet` | `CGO_ENABLED=1 go vet ./...` | Standard go vet |
| `test` | `CGO_ENABLED=1 go test -race ./...` | Full test suite |
| `build` | `CGO_ENABLED=1 go build ...` | Produces binary in `dist/` |
| `install` | `install -Dm755 ...` | User-local install + XDG assets |
| `release` | tarball + sha256 | Binary + desktop + icon + docs |

---

## 9. Desktop Integration Files

**`.desktop` file** (`assets/systemd-tray.desktop`):
```ini
[Desktop Entry]
Type=Application
Name=systemd Tray
Comment=Manage systemd user services from the system tray
Exec=systemd-tray
Icon=systemd-tray
Categories=System;Monitor;
Keywords=systemd;services;tray;
StartupNotify=false
```

**XDG Autostart** (`assets/autostart/systemd-tray.desktop` — same content):
Installed to `~/.config/autostart/` for session autostart.

**Icon install paths**:
- `~/.local/share/icons/hicolor/scalable/apps/systemd-tray.svg`
- `~/.local/share/icons/hicolor/48x48/apps/systemd-tray.png`
- `~/.local/share/icons/hicolor/22x22/apps/systemd-tray.png`

---

---

## 10. GitHub Actions CI/CD

**Decision**: `ubuntu-24.04` runner, `actions/setup-go@v6`, `softprops/action-gh-release@v2`

**Trigger**: `on: push: tags: ['v*.*.*']` — all semver tags.

**Runner**: `ubuntu-24.04` (pinned, not `ubuntu-latest`). GTK4 packages available
in default apt repos on noble — no PPA needed. Packages required:
`libgtk-4-dev gobject-introspection pkg-config`

**Go setup action**: `actions/setup-go@v6` (v6.3.0, February 2026; upgraded to
Node.js 24 runtime). Specify `go-version: '1.26'`.

**Release action**: `softprops/action-gh-release@v2` (v2.5.3, March 2026).
Accepts glob patterns in `files:` input. Creates the GitHub Release entry and
uploads assets in one step. Requires `permissions: contents: write`.

**Version detection**: `git describe --tags --always --dirty` in `task release`.
Requires `fetch-depth: 0` in `actions/checkout@v4` so the full tag history is
present. Alternative: pass `VERSION=${{ github.ref_name }}` to override, avoiding
full-history fetch on large repos. Decision: use `fetch-depth: 0` (project is small;
preserves Taskfile behaviour unchanged).

**Job-level env**:
```
CGO_ENABLED: "1"
GOARCH: "amd64"
GOOS: "linux"
```
Set at job level so all steps inherit; no per-step repetition needed.

**Tests in release job**: No. Unit tests run in a separate `test` job on every push.
Integration tests need a live D-Bus session — cannot run on hosted runners.

**Alternatives considered**:
- `goreleaser`: Powerful but adds complexity and a large config file for a single
  target binary. `task release` is sufficient and keeps build logic in one place.
- `ubuntu-latest`: Rejected — the pointer shifts between LTS versions, risking
  build breakage when GitHub updates it.

---

## 11. Target Platform Scope

**Decision**: Linux amd64 only. No cross-compilation, no arm64 or arm targets.

**Rationale**: CGO (required for gotk4) makes cross-compilation complex — it
requires a cross-compiling C toolchain and cross-GTK4 headers for each target.
amd64 covers the vast majority of Linux desktop users. arm64 support can be added
later when there is demonstrated demand, using either native arm64 CI runners
(available on GitHub) or QEMU emulation.

**Implementation**: `GOARCH=amd64 GOOS=linux` in Taskfile and GitHub Actions env.
Binary name includes `linux-amd64` for clarity.

---

## Resolved NEEDS CLARIFICATION Items

All items were resolved via research; no user clarification required.

| Topic | Resolution |
|---|---|
| GTK4 tray mechanism | SNI via `deedles.dev/tray`, GTK4 only for settings window |
| D-Bus library | `go-systemd/v22` + `godbus/dbus/v5` |
| Polkit mechanism | `pkexec` + `.policy` file; user units need no elevation |
| Config format | JSON at XDG_CONFIG_HOME |
| Icon design | Programmatic RGBA generation; ARGB32 for SNI wire |
| GitHub Actions | `ubuntu-24.04`, `fetch-depth: 0`, `softprops/action-gh-release@v2` |
| Target arch | amd64 only; no cross-compilation |
