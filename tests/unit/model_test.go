package unit_test

import (
	"testing"

	"codeberg.org/daniel-ciaglia/systemd-tray/internal/model"
)

// --- UnitFilter tests ---

func makeStates(names ...string) []model.UnitState {
	out := make([]model.UnitState, len(names))
	for i, n := range names {
		out[i] = model.UnitState{Name: n, ActiveState: model.ActiveStateActive}
	}
	return out
}

func TestFilter_TypeOnly(t *testing.T) {
	units := makeStates("a.service", "b.timer", "c.socket", "d.service")
	f := model.UnitFilter{Types: []model.UnitType{model.UnitTypeService}}
	got := f.Apply(units)
	if len(got) != 2 {
		t.Errorf("expected 2 service units, got %d", len(got))
	}
}

func TestFilter_NamePatternOnly(t *testing.T) {
	units := makeStates("foo.service", "bar.service", "foobar.timer")
	f := model.UnitFilter{NamePattern: "foo"}
	got := f.Apply(units)
	if len(got) != 2 {
		t.Errorf("expected 2 matching units, got %d", len(got))
	}
}

func TestFilter_CaseInsensitive(t *testing.T) {
	units := makeStates("NetworkManager.service", "ssh.service")
	f := model.UnitFilter{NamePattern: "networkmanager"}
	got := f.Apply(units)
	if len(got) != 1 || got[0].Name != "NetworkManager.service" {
		t.Errorf("case-insensitive match failed: %v", got)
	}
}

func TestFilter_Combined_TypeAndName(t *testing.T) {
	units := makeStates("foo.service", "foo.timer", "bar.service")
	f := model.UnitFilter{Types: []model.UnitType{model.UnitTypeService}, NamePattern: "foo"}
	got := f.Apply(units)
	if len(got) != 1 || got[0].Name != "foo.service" {
		t.Errorf("combined filter failed: %v", got)
	}
}

func TestFilter_Empty_PassThrough(t *testing.T) {
	units := makeStates("a.service", "b.timer")
	f := model.UnitFilter{Scope: model.ScopeUser}
	got := f.Apply(units)
	if len(got) != 2 {
		t.Errorf("empty filter should pass all through, got %d", len(got))
	}
}

func TestFilter_SystemScope_EmptyPattern_ReturnsNil(t *testing.T) {
	units := makeStates("NetworkManager.service", "sshd.service")
	f := model.UnitFilter{Scope: model.ScopeSystem, NamePattern: ""}
	got := f.Apply(units)
	if got != nil {
		t.Errorf("system scope with empty pattern must return nil, got %v", got)
	}
}

func TestFilter_SystemScope_NonEmptyPattern_ReturnsFiltered(t *testing.T) {
	units := makeStates("NetworkManager.service", "sshd.service")
	f := model.UnitFilter{Scope: model.ScopeSystem, NamePattern: "network"}
	got := f.Apply(units)
	if len(got) != 1 || got[0].Name != "NetworkManager.service" {
		t.Errorf("expected 1 result, got %v", got)
	}
}

// --- DotColor tests ---

func TestDotColor_Active(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateActive}
	if c := u.DotColor(); c != "#23c45e" {
		t.Errorf("active color = %q; want #23c45e", c)
	}
}

func TestDotColor_Failed(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateFailed}
	if c := u.DotColor(); c != "#e5534b" {
		t.Errorf("failed color = %q; want #e5534b", c)
	}
}

func TestDotColor_Activating(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateActivating}
	if c := u.DotColor(); c != "#f0a030" {
		t.Errorf("activating color = %q; want #f0a030", c)
	}
}

func TestDotColor_Deactivating(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateDeactivating}
	if c := u.DotColor(); c != "#f0a030" {
		t.Errorf("deactivating color = %q; want #f0a030", c)
	}
}

func TestDotColor_Maintenance(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateMaintenance}
	if c := u.DotColor(); c != "#f0a030" {
		t.Errorf("maintenance color = %q; want #f0a030", c)
	}
}

func TestDotColor_Inactive(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateInactive}
	if c := u.DotColor(); c != "#6b7280" {
		t.Errorf("inactive color = %q; want #6b7280", c)
	}
}

func TestDotColor_Unknown(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: model.ActiveStateUnknown}
	if c := u.DotColor(); c != "#6b7280" {
		t.Errorf("unknown color = %q; want #6b7280", c)
	}
}

func TestDotColor_EmptyState_ReturnsGrey(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: ""}
	if c := u.DotColor(); c != "#6b7280" {
		t.Errorf("empty state color = %q; want grey #6b7280", c)
	}
}

func TestDotColor_UnrecognisedState_ReturnsGrey(t *testing.T) {
	u := model.UnitDisplayState{ActiveState: "reloading"}
	if c := u.DotColor(); c != "#6b7280" {
		t.Errorf("unrecognised state color = %q; want grey #6b7280", c)
	}
}
