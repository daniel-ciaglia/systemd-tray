// Package tray manages the StatusNotifierItem tray icon and context menu.
package tray

import (
	"context"
	"fmt"
	"image"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	dtray "deedles.dev/tray"
)

// MenuItem represents one entry in the tray context menu.
type MenuItem struct {
	Label   string
	State   string // displayed alongside the label (e.g. "active")
	OnStart func() // nil if starting is not applicable
	OnStop  func() // nil if stopping is not applicable
	IsSep   bool   // true for visual separator rows
}

// Icon manages the system tray icon lifecycle.
// Implemented by *icon; registered via deedles.dev/tray (SNI protocol).
type Icon interface {
	// Update replaces the dot-matrix pixmap with states derived from units.
	Update(units []model.UnitDisplayState) error

	// SetMenu rebuilds the context menu from the given items.
	// The entire menu is replaced on every call.
	SetMenu(items []MenuItem) error

	// Close unregisters the SNI item from the session bus.
	Close() error
}

// icon is the concrete Icon implementation.
type icon struct {
	item      *dtray.Item
	menuItems []*dtray.MenuItem // all items added, in insertion order
}

// NewIcon registers an SNI tray icon on the session D-Bus and
// returns it showing a zero-unit placeholder pixmap.
// The ctx parameter is accepted for interface symmetry but the
// deedles.dev/tray library manages its own D-Bus connection.
func NewIcon(_ context.Context) (Icon, error) {
	imgs := statePixmaps(nil)

	item, err := dtray.New(
		dtray.ItemID("com.example.systemd-tray"),
		dtray.ItemTitle("systemd-tray"),
		dtray.ItemIconPixmap(imgs...),
		dtray.ItemIsMenu(true),
	)
	if err != nil {
		return nil, fmt.Errorf("register SNI tray icon: %w", err)
	}

	return &icon{item: item}, nil
}

// Update replaces the tray icon pixmap to reflect current unit states.
func (ic *icon) Update(units []model.UnitDisplayState) error {
	imgs := statePixmaps(units)
	return ic.item.SetProps(dtray.ItemIconPixmap(imgs...))
}

// SetMenu replaces the entire context menu with the provided items.
// Separator entries (IsSep==true) become dbusmenu separators.
// Unit entries with both OnStart and OnStop get a submenu;
// entries with only one action become directly clickable items.
func (ic *icon) SetMenu(items []MenuItem) error {
	// Remove existing items in reverse insertion order so children are
	// removed before their parents.
	for i := len(ic.menuItems) - 1; i >= 0; i-- {
		_ = ic.menuItems[i].Remove() // best-effort; ignore stale-item errors
	}
	ic.menuItems = ic.menuItems[:0]

	menu := ic.item.Menu()
	for _, entry := range items {
		if entry.IsSep {
			mi, err := menu.AddChild(dtray.MenuItemType(dtray.Separator))
			if err != nil {
				return fmt.Errorf("add separator: %w", err)
			}
			ic.menuItems = append(ic.menuItems, mi)
			continue
		}

		label := entry.Label
		if entry.State != "" {
			label = entry.Label + " (" + entry.State + ")"
		}

		onStart := entry.OnStart
		onStop := entry.OnStop
		hasStart := onStart != nil
		hasStop := onStop != nil

		switch {
		case hasStart && !hasStop:
			// Unit is stopped: single item that starts it on click.
			mi, err := menu.AddChild(
				dtray.MenuItemLabel(label),
				dtray.MenuItemHandler(dtray.ClickedHandler(func(_ any, _ uint32) error {
					onStart()
					return nil
				})),
			)
			if err != nil {
				return fmt.Errorf("add start item %q: %w", entry.Label, err)
			}
			ic.menuItems = append(ic.menuItems, mi)

		case !hasStart && hasStop:
			// Unit is running: single item that stops it on click.
			mi, err := menu.AddChild(
				dtray.MenuItemLabel(label),
				dtray.MenuItemHandler(dtray.ClickedHandler(func(_ any, _ uint32) error {
					onStop()
					return nil
				})),
			)
			if err != nil {
				return fmt.Errorf("add stop item %q: %w", entry.Label, err)
			}
			ic.menuItems = append(ic.menuItems, mi)

		default:
			// Both actions available (or neither): show as a submenu.
			parent, err := menu.AddChild(
				dtray.MenuItemLabel(label),
				dtray.MenuItemEnabled(hasStart || hasStop),
			)
			if err != nil {
				return fmt.Errorf("add unit item %q: %w", entry.Label, err)
			}
			ic.menuItems = append(ic.menuItems, parent)

			if hasStart {
				startFn := onStart
				child, err := parent.AddChild(
					dtray.MenuItemLabel("Start"),
					dtray.MenuItemHandler(dtray.ClickedHandler(func(_ any, _ uint32) error {
						startFn()
						return nil
					})),
				)
				if err != nil {
					return fmt.Errorf("add start child for %q: %w", entry.Label, err)
				}
				ic.menuItems = append(ic.menuItems, child)
			}

			if hasStop {
				stopFn := onStop
				child, err := parent.AddChild(
					dtray.MenuItemLabel("Stop"),
					dtray.MenuItemHandler(dtray.ClickedHandler(func(_ any, _ uint32) error {
						stopFn()
						return nil
					})),
				)
				if err != nil {
					return fmt.Errorf("add stop child for %q: %w", entry.Label, err)
				}
				ic.menuItems = append(ic.menuItems, child)
			}
		}
	}

	return nil
}

// Close unregisters the SNI item from the session bus.
func (ic *icon) Close() error {
	return ic.item.Close()
}

// statePixmaps converts UnitDisplayStates into image.Image values
// (as tray.Pixmap) suitable for passing to dtray.ItemIconPixmap.
func statePixmaps(units []model.UnitDisplayState) []image.Image {
	pixmaps := MultiSizePixmaps(units)
	imgs := make([]image.Image, len(pixmaps))
	for i, p := range pixmaps {
		imgs[i] = dtray.Pixmap{Width: p.Width, Height: p.Height, Data: p.Data}
	}
	return imgs
}
