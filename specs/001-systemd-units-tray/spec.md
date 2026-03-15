# Feature Specification: systemd Units Tray

**Feature Branch**: `001-systemd-units-tray`
**Created**: 2026-03-15
**Status**: Draft
**Input**: User description: "Develop a Linux system tray application, that shows the
status of user systemd units. the idea is to start/stop user units from the tray instead
of the command line. The application should also have a configuration interface to
include/exclude certain units, allows for filtering of unit types. We could extend this
to system wide units as well, but those must be explicitly included for the shear number.
The interface should be similar to the one tailscale is using (a black square with
coloured dots in a matrix; the matrix size should adjust to the number of
monitored/shown units)."

---

## User Scenarios & Testing *(mandatory)*

### User Story 1 — At-a-Glance Unit Status (Priority: P1)

A user opens their desktop session and the application appears in the system tray.
The tray icon shows a dark square containing a matrix of colored dots — one dot per
monitored user-level systemd unit. The dot color reflects each unit's current state
(active, inactive, failed, activating). The matrix resizes automatically as units are
added or removed from the monitored set. The user can read the health of all their
services without opening a terminal.

**Why this priority**: This is the core value proposition — the icon itself is the
primary interface. Everything else builds on having a correct, live status view.

**Independent Test**: Launch the application with two user units in different states
(one active, one failed). Confirm the tray icon shows exactly two dots with the correct
colors for those states, and that the icon updates within 2 seconds when a unit changes
state from outside the application.

**Acceptance Scenarios**:

1. **Given** the application is running and user unit `foo.service` is active,
   **When** the user glances at the tray icon,
   **Then** a green dot is visible in the icon matrix representing `foo.service`.

2. **Given** user unit `bar.service` transitions from active to failed,
   **When** the transition completes,
   **Then** the corresponding dot changes to red within 2 seconds, without restarting
   the application.

3. **Given** the user has 9 monitored units,
   **When** the tray icon renders,
   **Then** the matrix is 3×3 (or the smallest square that fits all dots), and every
   dot is visible at a reasonable size.

---

### User Story 2 — Start / Stop Units from the Tray (Priority: P2)

A user right-clicks the tray icon to open a context menu. The menu lists all monitored
units by name with their current state. The user can click a unit entry to start it
(if inactive/failed) or stop it (if active). A brief status indicator confirms the
action result. The user never needs to open a terminal for routine unit management.

**Why this priority**: This is the primary interaction beyond passive monitoring. The
tray icon is actionable, not merely informational.

**Independent Test**: With `foo.service` in a stopped state, right-click the icon,
select `foo.service`, choose Start, and verify the unit enters active state and the dot
turns green — all without touching the terminal.

**Acceptance Scenarios**:

1. **Given** `foo.service` is inactive,
   **When** the user selects "Start" for `foo.service` from the tray menu,
   **Then** the unit starts, the dot turns green, and the menu entry reflects the new
   state within 2 seconds.

2. **Given** `bar.service` is active,
   **When** the user selects "Stop" for `bar.service` from the tray menu,
   **Then** the unit stops, the dot turns grey, and the menu entry reflects the new
   state within 2 seconds.

3. **Given** a start operation fails (e.g., the unit has a broken configuration),
   **When** the user selects "Start",
   **Then** a desktop notification or visible in-menu indicator informs the user of
   the failure; the dot turns red; the application does not crash.

---

### User Story 3 — Configure Monitored Units (Priority: P3)

A user opens the application's settings window from the tray menu. The settings screen
lets the user browse all available user-level systemd units, filtered by unit type
(service, socket, timer, mount, etc.). The user can check or uncheck individual units
to include or exclude them from the monitoring view. Changes take effect immediately
without restarting the application.

**Why this priority**: Without configuration, either all units flood the icon (unusable)
or none appear (useless). Configuration unlocks the core value for real workloads.

**Independent Test**: Open settings, enable monitoring for `ssh-agent.service`, close
settings, and confirm a new dot appears in the tray icon representing that unit.
Disable it and confirm the dot disappears.

**Acceptance Scenarios**:

1. **Given** the settings window is open,
   **When** the user filters by unit type "timer",
   **Then** only systemd timer units are shown in the unit list.

2. **Given** the user unchecks `foo.service` in settings and confirms,
   **When** the settings window is closed,
   **Then** no dot for `foo.service` is visible in the matrix.

3. **Given** the user adds a new unit to the monitored set,
   **When** the settings window is closed,
   **Then** the tray icon matrix updates immediately to include the new dot without
   requiring an application restart.

---

### User Story 4 — Monitor System-Wide Units (Priority: P4)

A user explicitly adds system-level (non-user) systemd units to their monitored set
via the settings window. System units are hidden by default and must be opted-in one by
one via a dedicated search interface, to avoid flooding the view with hundreds of
entries. Start/stop actions on system units trigger a privilege-elevation prompt so
the user is clearly informed that elevated permissions are required.

**Why this priority**: System unit control is a valuable extension but is explicitly
opt-in to avoid usability degradation from the large number of available system units.

**Independent Test**: Open settings, switch to the "System units" tab, search for
`NetworkManager.service`, add it to the monitored set, confirm a dot appears in the
tray icon, and verify that attempting to stop it triggers an authentication prompt.

**Acceptance Scenarios**:

1. **Given** the system units section of settings is open,
   **When** the user has not entered a search term,
   **Then** no units are listed (the user must search before browsing).

2. **Given** a system unit is in the monitored set,
   **When** the user selects "Stop" from the tray menu,
   **Then** a privilege-elevation prompt appears before any action is executed.

3. **Given** the user cancels the privilege prompt,
   **When** the prompt is dismissed,
   **Then** the unit state is unchanged and no error is reported to the user.

---

### Edge Cases

- What happens when a monitored unit is uninstalled or removed from the system?
  The dot disappears and the unit is automatically removed from the monitored list;
  an optional notification informs the user.
- How does the application handle a unit stuck in "activating" or "deactivating"
  state for an extended period? The dot continuously reflects the transitional state
  without freezing or timing out the UI.
- What if the D-Bus user session bus is unavailable at startup? The application
  displays a distinct error state in the icon and retries silently on reconnect.
- What if zero units are being monitored? The tray icon shows an empty or placeholder
  state rather than crashing or disappearing.
- What if the user monitors more than 100 units? The matrix scales gracefully; dots
  may become smaller but the icon remains legible.
- What happens when a start/stop action is already in progress for a unit? Repeated
  actions on the same unit are queued or debounced to prevent conflicting commands.

---

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The application MUST display a system tray icon consisting of a dark
  background with a matrix of colored dots, one per monitored unit.
- **FR-002**: The icon matrix MUST resize automatically to accommodate the current
  number of monitored units, using the smallest square layout that fits all dots.
- **FR-003**: Each dot MUST reflect the current unit state using a consistent color
  scheme: green = active, red = failed, yellow = activating/deactivating,
  grey = inactive/disabled.
- **FR-004**: The icon MUST update within 2 seconds of a unit state change, using
  event-driven notifications rather than periodic polling.
- **FR-005**: The tray context menu MUST list all monitored units with their current
  state label and provide start/stop actions per unit.
- **FR-006**: The application MUST allow users to start and stop user-level units
  without requiring elevated privileges.
- **FR-007**: The application MUST provide a settings/configuration window accessible
  from the tray menu.
- **FR-008**: The settings window MUST display all available user-level units and
  allow the user to include or exclude individual units from monitoring.
- **FR-009**: The settings window MUST support filtering the unit list by unit type
  (at minimum: service, socket, timer, path, mount, target).
- **FR-010**: Configuration changes MUST take effect immediately without restarting
  the application.
- **FR-011**: System-level units MUST be hidden by default and MUST only appear in
  the monitored set when explicitly added by the user via the settings window.
- **FR-012**: The settings window's system unit browser MUST require a search term
  before displaying any system units, preventing unfiltered display of all system
  units.
- **FR-013**: Start/stop actions on system-level units MUST trigger a
  privilege-elevation prompt before executing; silent elevation is not permitted.
- **FR-014**: The monitored unit list and all user preferences MUST persist across
  application restarts.
- **FR-015**: When a start/stop action fails, the application MUST surface the failure
  visibly (desktop notification or in-menu indicator) without crashing.

### Key Entities

- **MonitoredUnit**: A user-selected unit to watch; identified by unit name and scope
  (user vs. system); carries enabled/disabled state in the monitored set.
- **UnitState**: The live runtime state of a unit (active, inactive, activating,
  deactivating, failed, unknown); refreshed via event notifications from systemd.
- **UnitFilter**: User-defined criteria for narrowing the settings unit browser;
  includes unit type selection and optional name search pattern.
- **AppConfiguration**: Persisted settings document; contains the list of
  MonitoredUnits and global preferences (e.g., notification preferences).

---

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The tray icon reflects the correct state of all monitored units within
  2 seconds of any state change, measurable by an automated test harness that changes
  unit states externally and observes the icon.
- **SC-002**: A user unfamiliar with systemd can start or stop a monitored user unit
  in under 10 seconds using only the tray interface, as timed in a task-completion
  test.
- **SC-003**: The application idles below 50 MB of memory and below 0.5% of a single
  CPU core when no state changes are in flight.
- **SC-004**: The configuration settings window opens and displays the user unit list
  within 1 second of the menu action.
- **SC-005**: All monitored-unit preferences survive an application restart with 100%
  fidelity — no units are lost or duplicated after restart.
- **SC-006**: The tray icon remains visible and responsive for any number of monitored
  units from 0 to at least 100.
- **SC-007**: A privilege-elevation prompt is shown 100% of the time before any
  action is executed on a system-level unit; no silent privilege escalation occurs.

---

## Assumptions

- The application runs on a Linux desktop environment with a system tray supporting
  the StatusNotifierItem (SNI) or XEmbed protocol.
- User-level systemd sessions (`systemd --user`) are available and the D-Bus user
  session bus is accessible at application startup.
- Privilege elevation for system unit control uses the platform-standard mechanism
  (polkit); no custom authentication dialog is built.
- The default monitored set on first launch is empty — the user must explicitly add
  units via settings (no auto-inclusion of all user units, to avoid noise).
- Desktop notifications use the freedesktop.org notification protocol available on
  all major Linux desktops.
- Unit types surfaced in the type filter are limited to the commonly used set:
  service, socket, timer, path, mount, target, scope. Additional types can be added
  in a future iteration.
