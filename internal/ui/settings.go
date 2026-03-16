// Package ui provides the GTK4 settings window.
package ui

import (
	"context"
	"fmt"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// SettingsWindow manages the GTK4 configuration interface.
// See contracts/internal-packages.md §Package: internal/ui.
type SettingsWindow interface {
	// Show opens (or raises) the settings window. Idempotent.
	Show()

	// Hide closes the settings window without destroying it.
	Hide()
}

// SettingsController is the callback interface used by SettingsWindow to
// communicate changes back to the application core.
type SettingsController interface {
	// AddUnit adds a unit to the monitored set.
	AddUnit(name string, scope model.UnitScope) error

	// RemoveUnit removes a unit from the monitored set.
	RemoveUnit(name string, scope model.UnitScope) error

	// ListAvailable returns all units matching the filter.
	ListAvailable(ctx context.Context, filter model.UnitFilter) ([]model.UnitState, error)

	// NotificationsEnabled returns the current notifications preference.
	NotificationsEnabled() bool

	// SetNotificationsEnabled persists the notifications preference.
	SetNotificationsEnabled(enabled bool) error
}

// settingsWindow is the concrete implementation of SettingsWindow.
type settingsWindow struct {
	win      *gtk.Window
	ctrl     SettingsController
	userList *UnitListWidget
	sysList  *UnitListWidget
}

// NewSettingsWindow constructs the GTK4 settings window.
// version is the build-time version string displayed on the About tab.
// The window is hidden until Show() is called.
func NewSettingsWindow(ctrl SettingsController, version string) SettingsWindow {
	sw := &settingsWindow{ctrl: ctrl}

	sw.win = gtk.NewWindow()
	sw.win.SetTitle("systemd-tray — Settings")
	sw.win.SetDefaultSize(600, 480)
	sw.win.SetResizable(true)

	// Close button hides rather than destroys.
	sw.win.ConnectCloseRequest(func() bool {
		sw.win.SetVisible(false)
		return true // prevent default destroy
	})

	notebook := gtk.NewNotebook()

	// --- User units tab ---
	sw.userList = NewUnitListWidget(model.ScopeUser, ctrl)
	userScroll := gtk.NewScrolledWindow()
	userScroll.SetVExpand(true)
	userScroll.SetChild(sw.userList.Widget())
	userBox := gtk.NewBox(gtk.OrientationVertical, 6)
	userBox.SetMarginTop(8)
	userBox.SetMarginBottom(8)
	userBox.SetMarginStart(8)
	userBox.SetMarginEnd(8)
	userBox.Append(sw.userList.FilterBar())
	userBox.Append(userScroll)
	notebook.AppendPage(userBox, gtk.NewLabel("User units"))

	// --- System units tab ---
	sw.sysList = NewUnitListWidget(model.ScopeSystem, ctrl)
	sysScroll := gtk.NewScrolledWindow()
	sysScroll.SetVExpand(true)
	sysScroll.SetChild(sw.sysList.Widget())
	sysBox := gtk.NewBox(gtk.OrientationVertical, 6)
	sysBox.SetMarginTop(8)
	sysBox.SetMarginBottom(8)
	sysBox.SetMarginStart(8)
	sysBox.SetMarginEnd(8)
	sysBox.Append(sw.sysList.FilterBar())
	placeholder := gtk.NewLabel("Type a unit name to search system units")
	placeholder.SetHExpand(true)
	sysBox.Append(placeholder)
	sysBox.Append(sysScroll)
	// System list only reveals results when search is non-empty.
	sw.sysList.SetSearchGate(sysScroll, placeholder)
	notebook.AppendPage(sysBox, gtk.NewLabel("System units"))

	// --- General / About tab ---
	genBox := gtk.NewBox(gtk.OrientationVertical, 12)
	genBox.SetMarginTop(16)
	genBox.SetMarginBottom(16)
	genBox.SetMarginStart(16)
	genBox.SetMarginEnd(16)

	// Settings section.
	notifRow := gtk.NewBox(gtk.OrientationHorizontal, 12)
	notifLabel := gtk.NewLabel("Desktop notifications")
	notifLabel.SetHExpand(true)
	notifLabel.SetXAlign(0)
	notifSwitch := gtk.NewSwitch()
	notifSwitch.SetActive(ctrl.NotificationsEnabled())
	notifSwitch.SetVAlign(gtk.AlignCenter)
	notifSwitch.ConnectStateSet(func(state bool) bool {
		_ = ctrl.SetNotificationsEnabled(state)
		return false // let GTK update the visual state
	})
	notifRow.Append(notifLabel)
	notifRow.Append(notifSwitch)
	genBox.Append(notifRow)

	genBox.Append(gtk.NewSeparator(gtk.OrientationHorizontal))

	// About section.
	titleLabel := gtk.NewLabel("")
	titleLabel.SetMarkup(`<span size="x-large" weight="bold">systemd-tray</span>`)
	titleLabel.SetHAlign(gtk.AlignStart)

	gtkVersion := fmt.Sprintf(
		"Version: %s · GTK %d.%d.%d",
		version,
		gtk.GetMajorVersion(), gtk.GetMinorVersion(), gtk.GetMicroVersion(),
	)
	versionLabel := gtk.NewLabel(gtkVersion)
	versionLabel.SetHAlign(gtk.AlignStart)

	descLabel := gtk.NewLabel("Monitor and control systemd units from the system tray.\nDots show live unit state: green = active, amber = transitioning, red = failed, grey = inactive.")
	descLabel.SetHAlign(gtk.AlignStart)
	descLabel.SetWrap(true)

	licenseLabel := gtk.NewLabel("License: MIT")
	licenseLabel.SetHAlign(gtk.AlignStart)

	sourceLink := gtk.NewLinkButton("https://codeberg.org/daniel-ciaglia/systemd-tray")
	sourceLink.SetLabel("codeberg.org/daniel-ciaglia/systemd-tray")
	sourceLink.SetHAlign(gtk.AlignStart)

	genBox.Append(titleLabel)
	genBox.Append(versionLabel)
	genBox.Append(descLabel)
	genBox.Append(licenseLabel)
	genBox.Append(sourceLink)

	notebook.AppendPage(genBox, gtk.NewLabel("General"))

	sw.win.SetChild(notebook)
	return sw
}

func (sw *settingsWindow) Show() {
	sw.userList.Reload(context.Background())
	sw.win.Present()
}

func (sw *settingsWindow) Hide() {
	sw.win.SetVisible(false)
}
