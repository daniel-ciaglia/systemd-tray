---

description: "Task list for systemd Units Tray implementation"
---

# Tasks: systemd Units Tray

**Input**: Design documents from `specs/001-systemd-units-tray/`
**Prerequisites**: plan.md ✅, spec.md ✅, data-model.md ✅, contracts/ ✅, research.md ✅

**Key reference files** (read these before implementing):
- `specs/001-systemd-units-tray/data-model.md` — entity fields, JSON schema, color map, state machine
- `specs/001-systemd-units-tray/contracts/internal-packages.md` — exact Go interface signatures for every package
- `specs/001-systemd-units-tray/contracts/systemd-dbus.md` — D-Bus methods, signals, error-handling rules
- `specs/001-systemd-units-tray/research.md` — library decisions, ARGB32 byte order, icon rendering approach

**Tests**: Test tasks are included for unit-testable components (config, model) and
integration test scaffolding. Tests for GTK4 UI are manual only (no headless GTK4
test runner available).

**Organization**: Tasks are grouped by user story. Each story phase is independently
implementable and testable.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: User story label (US1–US4)
- All paths relative to repository root

---

## Phase 1: Setup

**Purpose**: Initialize the Go module, tooling configuration, and directory skeleton.

- [X] T001 Initialize Go module: `go mod init github.com/<owner>/systemd-tray`; add all dependencies with `go get github.com/diamondburned/gotk4/pkg@v0.3.1 github.com/coreos/go-systemd/v22 github.com/godbus/dbus/v5 deedles.dev/tray github.com/fogleman/gg`; then run `go mod tidy` to clean indirect deps and finalize `go.sum`
- [X] T002 [P] Create `Taskfile.yml` with tasks: `default` (task --list), `clean` (rm -rf dist/), `fix` (CGO_ENABLED=1 go fix ./...), `fmt` (gofumpt -w .), `vet` (CGO_ENABLED=1 go vet ./...), `lint` (deps: fmt; CGO_ENABLED=1 golangci-lint run ./...), `test` (CGO_ENABLED=1 go test -race ./tests/unit/...), `build` (deps: lint; CGO_ENABLED=1 GOARCH=amd64 GOOS=linux go build -ldflags "-X main.version={{.VERSION}}" -o dist/systemd-tray ./cmd/systemd-tray), `install` (deps: build; install binary + .desktop + SVG to ~/.local; note: polkit policy requires manual `sudo install` per quickstart.md), `release` (deps: clean,build; tar + sha256)
- [X] T003 [P] Create `.golangci.yml` enabling: errcheck, gosimple, govet, ineffassign, staticcheck, unused, gocritic, misspell, nilerr, errorlint, contextcheck, revive; disabling: exhaustruct; lll limit 140; exclude gosec+errcheck from `_test.go` files
- [X] T004 [P] Create directory skeleton: `cmd/systemd-tray/`, `internal/config/`, `internal/model/`, `internal/systemd/`, `internal/tray/`, `internal/ui/`, `tests/unit/`, `tests/integration/`, `assets/autostart/`, `assets/polkit/`, `.github/workflows/`

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Domain types, config persistence, and GTK4 application init — every user story depends on these.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

**Reference before starting**: `data-model.md` (all entity definitions, JSON schema, color map); `contracts/internal-packages.md` (exact Go interface signatures for config and model packages).

- [X] T005 Create `internal/model/unit.go` defining all domain types — see `data-model.md §Entities` for full field lists and constraints: `UnitScope` (int enum: ScopeUser=0, ScopeSystem=1), `ActiveState` string constants (active/inactive/failed/activating/deactivating/maintenance/unknown), `MonitoredUnit` struct (Name string, Scope UnitScope, Enabled bool) with invariant that (Name, Scope) is unique, `UnitState` struct (Name/ActiveState/SubState/LoadState/Description string, Path string — use string not dbus.ObjectPath to avoid importing godbus from model), `UnitDisplayState` struct (Name, ActiveState string); add `DotColor() string` method returning hex color per the color map in `data-model.md §ActiveState enum values` (active→#23c45e, failed→#e5534b, activating/deactivating/maintenance→#f0a030, inactive/unknown→#6b7280); also define `UnitUpdate` struct (Name string, Scope UnitScope, ActiveState string, Removed bool) — this type is used by both the systemd and tray packages
- [X] T006 [P] Create `internal/model/filter.go` defining: `UnitType` string constants (service/socket/timer/path/mount/target/scope per `data-model.md §UnitFilter`), `UnitFilter` struct (Types []UnitType, NamePattern string, Scope UnitScope), `(f UnitFilter) Apply(units []UnitState) []UnitState` applying AND-filter: type suffix match then case-insensitive name substring; enforce `data-model.md §System-unit filter constraint`: if Scope==ScopeSystem and NamePattern is empty, return nil slice (never return the full system unit list)
- [X] T007 [P] Create `internal/config/config.go` — implement exactly the `Store` interface and `Config` struct defined in `contracts/internal-packages.md §Package: internal/config`; `Config` fields MUST have `json:""` struct tags matching the snake_case keys in `data-model.md §Configuration File Schema`: `Version int \`json:"version"\``, `MonitoredUnits []model.MonitoredUnit \`json:"monitored_units"\``, `NotificationsEnabled bool \`json:"notifications_enabled"\``, `IconMaxUnits int \`json:"icon_max_units"\`` (default 100); `MonitoredUnit` json tags: `Name \`json:"name"\``, `Scope as string "user"/"system" \`json:"scope"\``, `Enabled \`json:"enabled"\``; note Scope must marshal/unmarshal as the string "user"/"system" (implement `MarshalJSON`/`UnmarshalJSON` or a custom type alias); `DefaultConfig()` returns Version=1, empty MonitoredUnits, NotificationsEnabled=true, IconMaxUnits=100
- [X] T008 Create `internal/config/store.go` implementing `Store`: `NewStore(path string) Store`; resolve path from `os.Getenv("XDG_CONFIG_HOME")` falling back to `~/.config`; `Load()` returns `DefaultConfig()` if file absent, logs warning via `log.Printf` and returns defaults if JSON decode fails (MUST NOT crash — see `data-model.md §AppConfiguration Persistence rules`); `Save(cfg)` writes atomically: encode to temp file in same directory, then `os.Rename` — temp file MUST be on same filesystem as final path to guarantee rename atomicity; apply schema version migration if `cfg.Version < 1` per `data-model.md §Migration policy`
- [X] T009 [P] Write `tests/unit/config_test.go`: test Load with missing file (returns DefaultConfig), Load with valid JSON (all fields correct including snake_case key unmarshaling), Load with corrupt JSON (returns DefaultConfig, no panic), Save+Load round-trip with all fields (100% fidelity, Scope marshals as "user"/"system" string), Save atomicity (file valid JSON on disk immediately after Save returns)
- [X] T010 [P] Write `tests/unit/model_test.go`: test UnitFilter.Apply with type filter only, name pattern only, combined, empty filter (pass-through all); test system-scope gate (empty NamePattern with ScopeSystem returns nil, non-empty NamePattern with ScopeSystem returns filtered results); test DotColor() for every ActiveState constant value; verify unknown/empty state returns grey #6b7280
- [X] T011 [P] Create stub `cmd/systemd-tray/main.go` with `func main() {}` and GTK4 application skeleton: import `github.com/diamondburned/gotk4/pkg/gtk/v4` and `github.com/diamondburned/gotk4/pkg/glib/v2`; create `gtk.NewApplication("com.example.systemd-tray", gio.ApplicationFlagsNone)`; connect the `activate` signal where all initialization will live (T016 will fill this in); call `app.Run(os.Args)` — this must be the last call in main; see `research.md §1` for gotk4 initialization pattern; the GTK GLib event loop MUST run on the main OS thread, so all goroutine-to-UI communication must use `glib.IdleAdd()`

**Checkpoint**: `task test` passes. GTK4 application skeleton compiles (`task build`). Foundation ready.

---

## Phase 3: User Story 1 — At-a-Glance Unit Status (Priority: P1) 🎯 MVP

**Goal**: Application starts, registers SNI tray icon, connects to systemd user bus,
and displays a live dot-matrix icon reflecting the state of all monitored user units.
Icon updates within 2 seconds of any external state change.

**Reference before starting**: `contracts/internal-packages.md §Package: internal/systemd` (Watcher interface); `contracts/systemd-dbus.md §Signals Contract` and `§Error Handling Contract`; `data-model.md §Application startup state machine`; `research.md §3` (SNI ARGB32 wire format); `plan.md §Icon Design Specification`.

**Independent Test**: Set two user units to different states (e.g., one active, one
failed). Run `dist/systemd-tray`. Confirm tray icon shows two dots with correct colors.
Change one unit's state from the terminal. Confirm dot color updates within 2 seconds.

### Implementation for User Story 1

- [X] T012 [US1] Implement `internal/systemd/watcher.go`: define the `Watcher` interface exactly as in `contracts/internal-packages.md §Package: internal/systemd` (Units/Subscribe/Close); note `internal/systemd` imports `internal/model` for `model.UnitScope`, `model.UnitState`, `model.UnitUpdate`; implement `userWatcher` using `go-systemd/v22/dbus.NewUserConnectionContext` (see `contracts/systemd-dbus.md §Connection Contract`); `Units(ctx, scope)` calls `conn.ListUnitsContext(ctx)` and maps `dbus.UnitStatus` → `model.UnitState`; `Subscribe(ctx)` calls `conn.Subscribe()` (REQUIRED before signals arrive — see `contracts/systemd-dbus.md §Signals Contract`) then `conn.SubscribeUnitsContext(ctx, time.Second)`; fan results into `chan model.UnitUpdate`; map `nil` value in go-systemd's update map to `UnitUpdate{Removed: true}`; Close() calls `conn.Unsubscribe()` then `conn.Close()`
- [X] T013 [P] [US1] Implement `internal/tray/icon_draw.go`: `func DrawMatrix(states []model.UnitDisplayState, sizePx int) []byte` — fill `image.RGBA` with background `#1b2031`; compute grid size N = ceil(sqrt(max(1, len(states)))) (handle 0-unit case with placeholder dot); place one filled circle per state using `state.DotColor()` (colors from `data-model.md §ActiveState enum values`); convert `image.RGBA` to ARGB32 byte slice by reordering each pixel from Go's RGBA layout to ARGB per pixel (byte 0=A, 1=R, 2=G, 3=B) — see `research.md §3 Custom icon rendering recommendation`; export `func MultiSizePixmaps(states []model.UnitDisplayState) [][][]byte` producing raw ARGB32 data for sizes [16, 22, 32] for the SNI pixmap array; also enforce `config.IconMaxUnits`: the caller in main passes `states[:min(len(states), config.IconMaxUnits)]` before calling DrawMatrix
- [X] T014 [US1] Implement `internal/tray/icon.go` — implement the `Icon` interface exactly as defined in `contracts/internal-packages.md §Package: internal/tray` (Update/SetMenu/Close); wrap `deedles.dev/tray` item; `NewIcon(ctx) (*Icon, error)` registers SNI on session bus using the functional-options API of `deedles.dev/tray` — see `research.md §3` for the registration pattern; initial pixmap is the zero-unit placeholder from `icon_draw.go`; `Update(units)` calls `MultiSizePixmaps` and pushes new pixmaps to SNI; `SetMenu(items []MenuItem)` maps `[]MenuItem` (internal type from `contracts/internal-packages.md §Package: internal/tray`) to the deedles.dev/tray menu API — the mapping happens here, not at call sites; `Close()` unregisters the SNI item
- [X] T015 [US1] Fill in `cmd/systemd-tray/main.go` activate handler (extends T011 stub): load config via `config.NewStore(xdgConfigPath)`; create `systemd.NewUserWatcher(ctx)` — if this fails enter ERROR_STATE (show placeholder icon with single red dot) and schedule a retry with exponential back-off using `glib.TimeoutAdd` (see `data-model.md §Application startup state machine`); on successful watcher creation call `watcher.Subscribe(ctx)` and start a goroutine reading from the update channel; on each `model.UnitUpdate` call `glib.IdleAdd()` to marshal back to the GTK main thread, then rebuild the `[]model.UnitDisplayState` from `config.MonitoredUnits` + latest states map, clamp to `config.IconMaxUnits`, call `icon.Update()`; implement RECONNECTING: when the update channel closes without context cancellation, retry `NewUserWatcher` with back-off (1s, 2s, 4s, max 30s), show grey icon during reconnect; handle SIGTERM/SIGINT via `signal.NotifyContext` for clean shutdown calling `watcher.Close()` and `icon.Close()`
- [X] T016 [US1] Handle unit removal in `cmd/systemd-tray/main.go` (extends T015): when `UnitUpdate.Removed==true` and the unit is in `config.MonitoredUnits`, remove it from the slice, call `config.Store.Save()`, and trigger icon + menu rebuild via `glib.IdleAdd()`

**Checkpoint**: User Story 1 fully functional. `task build && dist/systemd-tray` shows live tray icon that updates on unit state changes.

---

## Phase 4: User Story 2 — Start / Stop Units from the Tray (Priority: P2)

**Goal**: Right-click tray menu lists all monitored units with state labels. Clicking
a unit's Start/Stop action executes the command and the dot updates within 2 seconds.
Failed actions produce a desktop notification.

**Reference before starting**: `contracts/internal-packages.md §Package: internal/systemd` (Controller interface) and `§Package: internal/tray` (MenuItem struct, Icon.SetMenu); `contracts/systemd-dbus.md §Error Handling Contract` (how to handle "cancelled" vs "failed" results).

**Independent Test**: With a stopped user unit monitored, right-click tray → Start.
Confirm unit starts and dot turns green. Right-click → Stop. Confirm dot turns grey.
Stop a unit with a broken ExecStart and confirm a notification appears.

### Implementation for User Story 2

- [X] T017 [US2] Implement `internal/systemd/controller.go` — define the `Controller` interface exactly as in `contracts/internal-packages.md §Package: internal/systemd` (StartUnit/StopUnit); implement `userController` using `go-systemd/v22/dbus.NewUserConnectionContext`; `StartUnit(ctx, name, scope)` calls `conn.StartUnitContext(ctx, name, "replace", ch)` and reads from ch; return nil if result=="done"; return a descriptive error if result=="failed" or "timeout"; return nil silently (not an error) if result=="cancelled" per `contracts/systemd-dbus.md §Error Handling Contract`; `StopUnit` same pattern; `Close()` calls `conn.Close()`
- [X] T018 [US2] Implement `internal/tray/menu.go`: `func BuildMenuItems(units []model.UnitState, onStart, onStop func(name string, scope model.UnitScope)) []MenuItem` — returns `[]MenuItem` (NOT `[]tray.Item` — see `contracts/internal-packages.md §Package: internal/tray` for the MenuItem struct definition); one entry per unit showing Name as Label, ActiveState as State; set OnStart=callback if ActiveState is inactive/failed, OnStop=callback if active, both nil if activating/deactivating (debounce — in-flight state); add IsSep=true separator, then "Settings" entry (OnStart wired by caller), "Quit" entry; debounce: track a `sync.Map` of in-flight unit names — ignore OnStart/OnStop if name is already in-flight; also define `func NotifyError(unitName, verb, detail string, enabled bool)` which sends a freedesktop.org desktop notification via `godbus/dbus/v5` calling `org.freedesktop.Notifications.Notify` on the session bus — only sends if `enabled==true`; the `enabled` bool is passed by the caller (main.go reads it from config, passes it through — `internal/tray` MUST NOT import `internal/config`)
- [X] T019 [US2] Wire controller and menu into `cmd/systemd-tray/main.go` (extends T015): create `systemd.NewUserController(ctx)`; after every icon update call `icon.SetMenu(menu.BuildMenuItems(currentStates, onStart, onStop))`; `onStart` callback runs `controller.StartUnit(ctx, name, scope)` in a goroutine, calls `menu.NotifyError(name, "start", err.Error(), cfg.NotificationsEnabled)` on error; `onStop` same; rebuild menu on callback completion via `glib.IdleAdd()`

**Checkpoint**: User Story 2 fully functional. Start/stop works from tray menu with failure notifications.

---

## Phase 5: User Story 3 — Configure Monitored Units (Priority: P3)

**Goal**: A GTK4 settings window (opened from tray menu) lists all user units, allows
type-based filtering, and lets the user check/uncheck units. Changes apply immediately.

**Reference before starting**: `contracts/internal-packages.md §Package: internal/ui` (SettingsWindow interface and SettingsController interface — both must be declared in `internal/ui/settings.go` before they are implemented in main.go); `data-model.md §UnitFilter` for filter logic; `research.md §1` for gotk4 widget API notes.

**Independent Test**: Open settings, filter by "timer", add a timer unit, close settings.
Confirm new dot in icon. Uncheck the unit, confirm dot disappears.

### Implementation for User Story 3

- [X] T020 [US3] Declare interfaces in `internal/ui/settings.go` first (before any implementation): declare `SettingsWindow` interface and `SettingsController` interface exactly as in `contracts/internal-packages.md §Package: internal/ui`; this file will also contain the concrete `settingsWindow` struct in T021 — declaring the interfaces here first prevents the circular dependency where T021 references types that don't exist until T022
- [X] T021 [US3] Implement `internal/ui/unitlist.go`: GTK4 `UnitListWidget` struct using gotk4; built with `gtk.NewListBox()` populated with one row per unit; each row shows: unit name label, unit type badge (substring after last dot), ActiveState colored label (use `model.UnitDisplayState.DotColor()` hex as CSS color), `gtk.CheckButton` reflecting monitored status; type-filter `gtk.DropDown` at top (options: All + each value from `model.UnitType` constants in `internal/model/filter.go`); name `gtk.SearchEntry`; expose `OnToggle(func(name string, scope model.UnitScope, enabled bool))` callback; expose `Refresh(available []model.UnitState, monitored []model.MonitoredUnit)` to update list contents
- [X] T022 [US3] Implement concrete `settingsWindow` in `internal/ui/settings.go` (extends T020 file): `settingsWindow` struct wrapping `gtk.Window`; constructor `NewSettingsWindow(ctrl SettingsController) SettingsWindow`; two `gtk.Notebook` tabs: "User units" (UnitListWidget connected to user scope) and "System units" (UnitListWidget with search-gate, activated in US4); `Show()` calls `gtk.Window.Present()`; `Hide()` calls `gtk.Window.Hide()`; on `UnitListWidget.OnToggle` call `ctrl.AddUnit` or `ctrl.RemoveUnit`
- [X] T023 [US3] Implement `SettingsController` in `cmd/systemd-tray/main.go` (extends T015/T019): create an `appController` struct implementing `SettingsController`; `ListAvailable(ctx, filter)` calls `watcher.Units(ctx, filter.Scope)` then `filter.Apply()`; `AddUnit(name, scope)` appends to `cfg.MonitoredUnits` (if not already present — check (Name, Scope) uniqueness per `data-model.md §MonitoredUnit invariants`), calls `store.Save(cfg)`, triggers icon + menu rebuild; `RemoveUnit(name, scope)` removes by (Name, Scope) key, saves, rebuilds; instantiate `settingsWindow = ui.NewSettingsWindow(appController{...})`; wire "Settings" menu item to call `glib.IdleAdd(settingsWindow.Show)` (must be called on GTK main thread); after each controller mutation call `glib.IdleAdd` to refresh the UnitListWidget with current state

**Checkpoint**: User Story 3 fully functional. Settings window works; monitored set persists across restarts.

---

## Phase 6: User Story 4 — Monitor System-Wide Units (Priority: P4)

**Goal**: Settings window "System units" tab lets users search and add system units.
Start/stop actions on system units require polkit authentication.

**Reference before starting**: `contracts/systemd-dbus.md §System Unit Privilege Contract`; `research.md §5 Polkit Integration` (pkexec approach, exit code 126 = user cancelled); `data-model.md §UnitFilter §System-unit filter constraint`.

**Independent Test**: In settings → System units, search "NetworkManager", add it,
confirm dot appears. Attempt Stop — polkit dialog must appear. Cancel it — unit unchanged.

### Implementation for User Story 4

- [X] T024 [US4] Add system-bus watcher to `internal/systemd/watcher.go`: `NewSystemWatcher(ctx context.Context) (Watcher, error)` using `dbus.NewSystemConnectionContext`; same Watcher interface implementation as userWatcher; system watcher is created lazily — instantiate only when the first ScopeSystem unit is added (check in appController.AddUnit); all `model.UnitUpdate` events from systemWatcher feed into the same icon update loop in main.go via the same channel pattern
- [X] T025 [US4] Add system controller to `internal/systemd/controller.go`: define package-level `var ErrAuthCancelled = errors.New("authentication cancelled")` sentinel; implement `systemController` struct; `NewSystemController() Controller`; `StartUnit(ctx, name, ScopeSystem)` runs `exec.CommandContext(ctx, "pkexec", "systemctl", "--system", "start", name).Run()`; if exit code == 126 return `ErrAuthCancelled`; other non-zero exit codes return `fmt.Errorf("pkexec systemctl start %s: %w", name, err)`; `StopUnit` same with "stop"; per `contracts/systemd-dbus.md §System Unit Privilege Contract` NEVER call the system D-Bus StartUnit method directly
- [X] T026 [US4] Activate System units tab in `internal/ui/settings.go`: enable the System tab's `UnitListWidget` only when the search entry is non-empty; when empty show a `gtk.Label` placeholder "Type a unit name to search system units"; on search entry change call `ctrl.ListAvailable(ctx, UnitFilter{Scope: ScopeSystem, NamePattern: searchText})` — the system scope gate in `model.UnitFilter.Apply` enforces non-empty NamePattern; wire `OnToggle` to `ctrl.AddUnit`/`ctrl.RemoveUnit` with `ScopeSystem`
- [X] T027 [US4] Wire system controller and watcher in `cmd/systemd-tray/main.go`: instantiate `systemdController = systemd.NewSystemController()`; in `appController.AddUnit` when scope==ScopeSystem, lazily create systemWatcher if not yet created; for tray menu items from system-scope MonitoredUnits, use `systemController.StartUnit`/`StopUnit`; in the onStart/onStop callbacks check `errors.Is(err, systemd.ErrAuthCancelled)` and silently ignore; other errors call `menu.NotifyError(..., cfg.NotificationsEnabled)`

**Checkpoint**: All four user stories functional.

---

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: Assets, CI/CD, documentation, and final validation.

- [X] T028 [P] Create `assets/systemd-tray.svg`: 48×48 px SVG with `#1b2031` background (`<rect>` with rx=4), 3×3 grid of `<circle>` elements — top row green `#23c45e`, middle row amber `#f0a030`, bottom-left red `#e5534b`, remaining grey `#6b7280`; circles radius=5 with 4 px padding per cell; this is the static launcher icon, NOT the runtime SNI icon
- [X] T029 [P] Create `assets/systemd-tray.desktop`: Type=Application, Name=systemd Tray, Comment=Manage systemd user services from the system tray, Exec=systemd-tray, Icon=systemd-tray, Categories=System;Monitor;, Keywords=systemd;services;tray;, StartupNotify=false (see `quickstart.md §Install from release` for the exact format and install paths)
- [X] T030 [P] Create `assets/autostart/systemd-tray.desktop` with identical content to T029; installed by user to `~/.config/autostart/` for session autostart
- [X] T031 [P] Create `assets/polkit/com.example.systemd-tray.policy`: XML polkit action `com.example.systemd-tray.manage-system-unit`; allow_active=auth_admin_keep, allow_inactive=auth_admin, allow_any=auth_admin; description "Manage a system service"; message "Authentication is required to manage system services."; see `research.md §5` for the exact XML format
- [X] T032 [P] Create `.github/workflows/release.yml` exactly per `contracts/github-actions.md`: trigger `on: push: tags: ['v*.*.*']`; `permissions: contents: write`; job `release` on `ubuntu-24.04`; env CGO_ENABLED=1, GOARCH=amd64, GOOS=linux; steps: `actions/checkout@v4` (fetch-depth: 0 — required for `git describe --tags`), `apt-get install -y libgtk-4-dev gobject-introspection pkg-config`, `actions/setup-go@v6` (go-version: '1.26'), install Task (`go install github.com/go-task/task/v3/cmd/task@latest`), install golangci-lint (official install script pinned to version), install gofumpt, `task release`, upload with `softprops/action-gh-release@v2` (files: `dist/*.tar.gz\ndist/*.sha256`)
- [X] T033 [P] Create `.github/workflows/ci.yml`: trigger on push and pull_request; job `test` on `ubuntu-24.04`; same apt + Go setup as release workflow; run `CGO_ENABLED=1 go vet ./...` and `CGO_ENABLED=1 go test -race ./tests/unit/...`; no integration tests in CI (require live D-Bus)
- [X] T034 Write `README.md`: one-paragraph description; "Install" section copied from `quickstart.md §Install from release` (download, verify sha256, install commands, polkit note); "Usage" section (icon colors = `data-model.md §ActiveState enum values`, right-click menu, settings); "Build from source" section from `quickstart.md §Developer Guide §Build`; "License" line
- [X] T035 Write `tests/integration/systemd_test.go`: `TestMain` creates a transient user service with `systemd-run --user --unit=systemd-tray-test.service sleep 3600`; `TestWatcherUnits` calls `watcher.Units(ctx, ScopeUser)` and verifies the test service appears; `TestWatcherSubscribe` calls `watcher.Subscribe(ctx)`, stops the service externally, verifies an update arrives within 3 seconds; `TestControllerRoundTrip` calls `controller.StartUnit`/`StopUnit` and verifies results; `TestMain` defers `systemctl --user stop systemd-tray-test.service`; all tests call `t.Skip("requires systemd --user")` if `$DBUS_SESSION_BUS_ADDRESS` is unset; guard with `testing.Short()` skip
- [X] T036 Run `task test` and fix any failures; run `task lint` and resolve all lint errors; run `task vet`; ensure `task build` produces a binary that starts without errors
- [X] T037 Run `task release` and verify: `dist/systemd-tray-<version>-linux-amd64.tar.gz` exists, sha256 file matches, tarball contains binary + .desktop + SVG + polkit policy + README + LICENSE; run extracted binary and confirm tray icon registers

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — T002/T003/T004 parallel with T001; T001 must complete before any `go build`
- **Foundational (Phase 2)**: Requires Phase 1; T006/T007 parallel after T005; T008 after T007; T009 after T007; T010 after T005+T006; T011 after T004 (needs cmd/ dir) — parallel with T005–T010
- **US1 (Phase 3)**: Requires Phase 2; T012+T013 parallel (different files); T014 after T012+T013; T015 after T014; T016 after T015
- **US2 (Phase 4)**: Requires US1; T017+T018 parallel after T012; T019 after T017+T018
- **US3 (Phase 5)**: Requires US1; T020 first (interface declarations); T021 after T020; T022 after T020; T023 after T021+T022
- **US4 (Phase 6)**: Requires US2+US3; T024+T025 parallel; T026 after T024+T020; T027 after T025+T026
- **Polish (Phase 7)**: T028–T033 parallel after US4 complete; T034 after T028; T035 after Phase 2; T036 after T033+T035; T037 after T036

### Type Ownership (resolved inconsistencies from original design)

- `model.UnitScope`, `model.UnitState`, `model.UnitUpdate`, `model.UnitDisplayState` — all in `internal/model`
- `internal/systemd` imports `internal/model` (not the other way around)
- `internal/tray` imports `internal/model` for `model.UnitDisplayState` and `model.UnitScope`
- `internal/ui` imports `internal/model` for `model.UnitState`, `model.MonitoredUnit`, `model.UnitFilter`, `model.UnitScope`
- `internal/config` imports `internal/model` for `model.MonitoredUnit`
- `internal/tray` does NOT import `internal/config` — `NotificationsEnabled` is passed as a `bool` parameter
- `cmd/systemd-tray` imports all four internal packages; dependency injection via interfaces

### User Story Dependencies

- **US1 (P1)**: Starts after Foundational — no dependency on other stories
- **US2 (P2)**: Starts after US1 (needs icon + watcher)
- **US3 (P3)**: Starts after US1 (needs watcher); can run in parallel with US2
- **US4 (P4)**: Starts after US2+US3 complete (extends both)

### Within Each User Story

- Interface declarations before implementations
- Model types before service code that uses them
- Wiring in main.go after both sides of the interface are implemented
- `glib.IdleAdd()` required for any goroutine-to-GTK-main-thread communication

---

## Parallel Opportunities

### Phase 2 Parallel Batch
```
T005 first (all others depend on model types)
Then simultaneously:
  T006 (filter.go)
  T007 (config.go)
  T011 (GTK4 app stub in main.go)
Then:
  T008 (store.go, after T007)
  T009 (config_test.go, after T007)
  T010 (model_test.go, after T005+T006)
```

### US1 Parallel Batch
```
After Phase 2:
  T012 (watcher.go)
  T013 (icon_draw.go)
Then: T014 → T015 → T016
```

### US2+US3 Parallel Start (after US1)
```
After T016:
  T017 (controller.go)        — US2
  T018 (menu.go)              — US2
  T020 (interface decls)      — US3 (start immediately, blocks T021)
  T021 (unitlist.go)          — US3 (after T020)
  T022 (settingsWindow impl)  — US3 (after T020)
```

### Phase 7 Parallel Batch
```
After US4:
  T028 (SVG icon)
  T029 (launcher .desktop)
  T030 (autostart .desktop)
  T031 (polkit policy)
  T032 (release workflow)
  T033 (CI workflow)
  T035 (integration tests — can start after Phase 2)
```

---

## Implementation Strategy

### MVP First (User Stories 1 + 2 only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: US1 (live tray icon)
4. Complete Phase 4: US2 (start/stop from menu)
5. **STOP and VALIDATE**: Tray icon shows dots, start/stop works; add units to config.json manually to test
6. Ship as `v0.1.0`

### Incremental Delivery

- `v0.1.0`: US1 + US2 — monitoring and control (config file edited manually)
- `v0.2.0`: US3 — settings window (monitored set configurable via GUI)
- `v1.0.0`: US4 — system unit support + full Polish phase

### Notes

- `[P]` tasks = different files, no shared state, safe to parallelize
- `[US?]` label maps every task to its user story for traceability
- All goroutine→GTK communication MUST use `glib.IdleAdd()` — never call GTK methods from non-main goroutines
- `internal/tray` must never import `internal/config`; pass booleans/values explicitly through function parameters
- Integration tests require a live `systemd --user` session; skip in CI with `t.Skip` guard
- Run `task test` + `task lint` after completing each phase before moving to the next
