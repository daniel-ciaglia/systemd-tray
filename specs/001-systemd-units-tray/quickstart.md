# systemd Tray — Documentation

**Branch**: `001-systemd-units-tray` | **Date**: 2026-03-15

---

## User Guide

### What it does

systemd Tray sits in your system tray and shows the status of your systemd user
services as colored dots on a dark icon — green for running, grey for stopped, red for
failed. Right-click to start or stop services without opening a terminal.

### Requirements

- Linux with a systemd user session (`systemctl --user status` must work)
- Desktop environment with a StatusNotifierItem tray (GNOME with AppIndicator
  extension, KDE Plasma, XFCE, etc.)

### Install from release

1. Download the latest release archive and its checksum from the Releases page:
   ```
   systemd-tray-<version>-linux-amd64.tar.gz
   systemd-tray-<version>-linux-amd64.tar.gz.sha256
   ```

2. Verify the checksum:
   ```bash
   sha256sum -c systemd-tray-<version>-linux-amd64.tar.gz.sha256
   ```

3. Extract and install to your user directory:
   ```bash
   tar -xzf systemd-tray-<version>-linux-amd64.tar.gz
   cd systemd-tray-<version>
   install -Dm755 systemd-tray            ~/.local/bin/systemd-tray
   install -Dm644 systemd-tray.desktop    ~/.local/share/applications/systemd-tray.desktop
   install -Dm644 systemd-tray.svg        ~/.local/share/icons/hicolor/scalable/apps/systemd-tray.svg
   install -Dm644 com.example.systemd-tray.policy \
       /usr/share/polkit-1/actions/com.example.systemd-tray.policy  # system-wide polkit (needs sudo)
   update-desktop-database ~/.local/share/applications/
   ```
   The polkit policy file is only needed if you want to control **system** services.
   Skip that step if you only manage user services.

4. Start the application:
   ```bash
   systemd-tray &
   ```
   The tray icon appears immediately.

### Start automatically at login

```bash
install -Dm644 systemd-tray.desktop ~/.config/autostart/systemd-tray.desktop
```

To disable autostart:
```bash
echo "Hidden=true" >> ~/.config/autostart/systemd-tray.desktop
```

### Add services to the tray

1. Right-click the tray icon → **Settings**.
2. Select the **User units** tab.
3. Use the **Type** filter to narrow the list (e.g., show only `service` units).
4. Check the box next to any unit you want to monitor.
5. Close the window — the dot appears in the tray icon immediately.

### Start or stop a service

Right-click the tray icon → click the service name → choose **Start** or **Stop**.

A notification appears if the action fails. The dot color updates within 2 seconds.

### Monitor system services (optional)

1. Open **Settings** → **System units** tab.
2. Type a service name in the search box (the full list is intentionally hidden).
3. Check the unit to add it to the tray.
4. Start/stop actions on system services will ask for your password via a system
   dialog (polkit).

### Uninstall

```bash
rm ~/.local/bin/systemd-tray
rm ~/.local/share/applications/systemd-tray.desktop
rm ~/.config/autostart/systemd-tray.desktop  # if autostart was enabled
rm ~/.local/share/icons/hicolor/scalable/apps/systemd-tray.svg
rm -rf ~/.config/systemd-tray/              # configuration and saved unit list
update-desktop-database ~/.local/share/applications/
```

---

## Developer Guide

### Prerequisites

| Tool | Check | Minimum version |
|---|---|---|
| Go | `go version` | 1.26 |
| CGO | `go env CGO_ENABLED` | must be `1` |
| GTK4 headers | `pkg-config --modversion gtk4` | 4.x |
| gcc | `gcc --version` | any |
| Task | `task --version` | v3.x |
| golangci-lint | `golangci-lint version` | v1.64+ |
| gofumpt | `gofumpt --version` | any |

**Install GTK4 headers** (Arch/Manjaro):
```bash
sudo pacman -S gtk4 gobject-introspection base-devel
```

(Ubuntu/Debian: `sudo apt install libgtk-4-dev gobject-introspection pkg-config gcc`)

### Build

```bash
git clone <repo-url> && cd systemd-tray
git checkout 001-systemd-units-tray
CGO_ENABLED=1 go mod download

task build          # fmt → lint → compile → dist/systemd-tray
```

### Common tasks

```bash
task fmt            # format code with gofumpt
task fix            # run go fix (update deprecated API calls)
task vet            # run go vet
task lint           # run golangci-lint
task test           # run unit tests (no D-Bus needed)
task build          # build binary to dist/
task install        # install to ~/.local
task release        # build release tarball + sha256 to dist/
task clean          # remove dist/
```

### Run integration tests (requires live systemd --user session)

```bash
CGO_ENABLED=1 go test -v ./tests/integration/...
```

These tests create and remove a transient `systemd-tray-test.service` unit.
They cannot run in GitHub Actions (no D-Bus on hosted runners).

### Create a release

1. Ensure all commits are on `main` and CI is green.
2. Tag the commit:
   ```bash
   git tag v1.0.0
   git push origin v1.0.0
   ```
3. GitHub Actions triggers `.github/workflows/release.yml` automatically.
4. The workflow builds on `ubuntu-24.04`, runs the full `task release` pipeline,
   and uploads the tarball + SHA-256 to the GitHub Releases page.

No manual build steps are required for a release.

### Project layout

```
cmd/systemd-tray/        entry point (wires packages together)
internal/config/         config persistence (JSON, atomic write)
internal/model/          domain types (MonitoredUnit, UnitState, UnitFilter)
internal/systemd/        D-Bus watcher + controller (go-systemd/v22)
internal/tray/           SNI tray icon + programmatic dot-matrix renderer
internal/ui/             GTK4 settings window (gotk4)
tests/unit/              unit tests (no external dependencies)
tests/integration/       D-Bus integration tests (needs live systemd)
assets/                  .desktop, SVG icon, polkit policy
.github/workflows/       CI and release workflows
```

Packages communicate only through interfaces injected by `main`. No `internal`
package imports another `internal` package directly.
