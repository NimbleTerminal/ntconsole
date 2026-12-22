// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import "testing"

func TestActionsMatch(t *testing.T) {
	acts := Actions{
		{ID: "save", Keys: []string{"ctrl+s", "f2"}, Label: "save"},
		{ID: "open", Keys: []string{"ctrl+o"}, Label: "open", Disabled: "nothing to open"},
	}
	if a, ok := acts.Match(Key{Code: 's', Mod: ModCtrl}); !ok || a.ID != "save" {
		t.Errorf("ctrl+s = %v, %v", a, ok)
	}
	// A disabled action still matches so its key never reaches the editor.
	a, ok := acts.Match(Key{Code: 'o', Mod: ModCtrl})
	if !ok || a.ID != "open" || a.Disabled == "" {
		t.Errorf("ctrl+o = %v, %v", a, ok)
	}
	if _, ok := acts.Match(Key{Code: 'x', Text: "x"}); ok {
		t.Error("x should not match")
	}
	if _, ok := (Actions)(nil).Match(Key{Code: 'a'}); ok {
		t.Error("nil Actions matched")
	}
}
