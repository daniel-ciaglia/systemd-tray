// Package model defines domain types shared across internal packages.
package model

import "slices"

import "strings"

// UnitType is the suffix-based type of a systemd unit.
type UnitType string

// Unit type constants for filtering by unit suffix.
const (
	UnitTypeService UnitType = "service"
	UnitTypeSocket  UnitType = "socket"
	UnitTypeTimer   UnitType = "timer"
	UnitTypePath    UnitType = "path"
	UnitTypeMount   UnitType = "mount"
	UnitTypeTarget  UnitType = "target"
	UnitTypeScope   UnitType = "scope"
)

// UnitFilter holds user-defined criteria for narrowing the unit list shown in
// the settings window. Ephemeral — not persisted.
type UnitFilter struct {
	Types       []UnitType // empty = no type filter (all types pass)
	NamePattern string     // empty = no name filter; required for ScopeSystem
	Scope       UnitScope  // selects which D-Bus connection is queried
}

// Apply returns the subset of units that satisfy all filter conditions.
//
// System-unit constraint (data-model.md §UnitFilter): when Scope == ScopeSystem
// and NamePattern is empty, Apply returns nil to prevent returning the full
// unfiltered list of hundreds of system units.
func (f UnitFilter) Apply(units []UnitState) []UnitState {
	if f.Scope == ScopeSystem && f.NamePattern == "" {
		return nil
	}

	result := make([]UnitState, 0, len(units))
	for _, u := range units {
		if !f.matchesType(u.Name) {
			continue
		}
		if !f.matchesName(u.Name) {
			continue
		}
		result = append(result, u)
	}
	return result
}

func (f UnitFilter) matchesType(name string) bool {
	if len(f.Types) == 0 {
		return true
	}
	dot := strings.LastIndex(name, ".")
	if dot < 0 {
		return false
	}
	suffix := UnitType(name[dot+1:])
	return slices.Contains(f.Types, suffix)
}

func (f UnitFilter) matchesName(name string) bool {
	if f.NamePattern == "" {
		return true
	}
	return strings.Contains(strings.ToLower(name), strings.ToLower(f.NamePattern))
}
