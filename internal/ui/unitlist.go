package ui

import (
	"cmp"
	"context"
	"log"
	"slices"
	"strings"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
	"github.com/diamondburned/gotk4/pkg/gtk/v4"
)

// UnitListWidget is a GTK4 widget showing a filtered, toggleable list of
// systemd units. It is embedded in each tab of the settings notebook.
type UnitListWidget struct {
	scope model.UnitScope
	ctrl  SettingsController

	listBox     *gtk.ListBox
	searchEntry *gtk.SearchEntry
	typeFilter  *gtk.DropDown
	filterBar   *gtk.Box

	// searchGate: when scope==ScopeSystem, the results widget is hidden
	// while the search entry is empty. Wired via SetSearchGate.
	gatedWidget     *gtk.ScrolledWindow
	gatePlaceholder *gtk.Label
}

var unitTypeLabels = []string{
	"All",
	string(model.UnitTypeService),
	string(model.UnitTypeSocket),
	string(model.UnitTypeTimer),
	string(model.UnitTypePath),
	string(model.UnitTypeMount),
	string(model.UnitTypeTarget),
	string(model.UnitTypeScope),
}

// NewUnitListWidget constructs the widget for the given scope.
func NewUnitListWidget(scope model.UnitScope, ctrl SettingsController) *UnitListWidget {
	w := &UnitListWidget{scope: scope, ctrl: ctrl}

	// Type filter drop-down.
	strList := gtk.NewStringList(unitTypeLabels)
	w.typeFilter = gtk.NewDropDown(strList, nil)
	w.typeFilter.SetSelected(0)

	// Name search entry.
	w.searchEntry = gtk.NewSearchEntry()
	w.searchEntry.SetPlaceholderText("Filter by name…")
	w.searchEntry.SetHExpand(true)

	// Trigger reload on search text change.
	w.searchEntry.ConnectSearchChanged(func() {
		w.updateGate()
		w.Reload(context.Background())
	})
	w.typeFilter.NotifyProperty("selected", func() {
		w.Reload(context.Background())
	})

	// Filter bar layout.
	w.filterBar = gtk.NewBox(gtk.OrientationHorizontal, 6)
	w.filterBar.Append(w.typeFilter)
	w.filterBar.Append(w.searchEntry)

	// List box.
	w.listBox = gtk.NewListBox()
	w.listBox.SetSelectionMode(gtk.SelectionNone)
	w.listBox.SetVExpand(true)

	return w
}

// Widget returns the list box as a gtk.Widgetter for embedding.
func (w *UnitListWidget) Widget() gtk.Widgetter {
	return w.listBox
}

// FilterBar returns the search/filter control bar for embedding above the list.
func (w *UnitListWidget) FilterBar() gtk.Widgetter {
	return w.filterBar
}

// SetSearchGate hides results and shows placeholder when scope==ScopeSystem
// and the search entry is empty.
func (w *UnitListWidget) SetSearchGate(results *gtk.ScrolledWindow, placeholder *gtk.Label) {
	w.gatedWidget = results
	w.gatePlaceholder = placeholder
	w.updateGate()
}

func (w *UnitListWidget) updateGate() {
	if w.gatedWidget == nil || w.gatePlaceholder == nil {
		return
	}
	hasText := strings.TrimSpace(w.searchEntry.Text()) != ""
	w.gatedWidget.SetVisible(hasText)
	w.gatePlaceholder.SetVisible(!hasText)
}

// Reload queries available units from the controller and refreshes the list.
func (w *UnitListWidget) Reload(ctx context.Context) {
	pattern := strings.TrimSpace(w.searchEntry.Text())

	// For ScopeSystem, enforce non-empty pattern (mirrors model filter gate).
	if w.scope == model.ScopeSystem && pattern == "" {
		w.clearList()
		return
	}

	var types []model.UnitType
	sel := int(w.typeFilter.Selected())
	if sel > 0 && sel < len(unitTypeLabels) {
		types = []model.UnitType{model.UnitType(unitTypeLabels[sel])}
	}

	filter := model.UnitFilter{
		Scope:       w.scope,
		NamePattern: pattern,
		Types:       types,
	}

	units, err := w.ctrl.ListAvailable(ctx, filter)
	if err != nil {
		log.Printf("ui: list available units: %v", err)
		return
	}

	w.populateList(units)
}

func (w *UnitListWidget) clearList() {
	for child := w.listBox.FirstChild(); child != nil; child = w.listBox.FirstChild() {
		w.listBox.Remove(child)
	}
}

func (w *UnitListWidget) populateList(units []model.UnitState) {
	w.clearList()

	// Monitored units first, then alphabetically within each group.
	slices.SortFunc(units, func(a, b model.UnitState) int {
		if a.Monitored != b.Monitored {
			if a.Monitored {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Name, b.Name)
	})

	for _, u := range units {
		row := w.buildRow(u)
		w.listBox.Append(row)
	}
}

func (w *UnitListWidget) buildRow(u model.UnitState) *gtk.ListBoxRow {
	row := gtk.NewListBoxRow()

	box := gtk.NewBox(gtk.OrientationHorizontal, 8)
	box.SetMarginTop(4)
	box.SetMarginBottom(4)
	box.SetMarginStart(8)
	box.SetMarginEnd(8)

	// Unit name.
	nameLabel := gtk.NewLabel(u.Name)
	nameLabel.SetHExpand(true)
	nameLabel.SetXAlign(0)

	// Type badge (suffix after last dot).
	typeBadge := gtk.NewLabel(unitType(u.Name))
	typeBadge.SetOpacity(0.6)

	// State label with color.
	ds := model.UnitDisplayState{Name: u.Name, ActiveState: u.ActiveState}
	stateLabel := gtk.NewLabel(u.ActiveState)
	stateLabel.SetMarkup(`<span foreground="` + ds.DotColor() + `">` + u.ActiveState + `</span>`)

	// Monitored toggle — set initial state before connecting the signal so
	// that SetActive does not fire AddUnit/RemoveUnit spuriously.
	check := gtk.NewCheckButton()
	check.SetActive(u.Monitored)
	check.ConnectToggled(func() {
		if check.Active() {
			if err := w.ctrl.AddUnit(u.Name, w.scope); err != nil {
				log.Printf("ui: add unit %s: %v", u.Name, err)
				check.SetActive(false)
			}
		} else {
			if err := w.ctrl.RemoveUnit(u.Name, w.scope); err != nil {
				log.Printf("ui: remove unit %s: %v", u.Name, err)
				check.SetActive(true)
			}
		}
	})

	box.Append(check)
	box.Append(nameLabel)
	box.Append(typeBadge)
	box.Append(stateLabel)
	row.SetChild(box)
	return row
}

// unitType extracts the suffix after the last dot (e.g. "service" from "foo.service").
func unitType(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return ""
}
