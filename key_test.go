// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import "testing"

func TestKeyString(t *testing.T) {
	tests := []struct {
		key  Key
		want string
	}{
		{Key{Code: 'a', Mod: ModCtrl}, "ctrl+a"},
		{Key{Code: 'f', Mod: ModAlt}, "alt+f"},
		{Key{Code: KeyUp, Mod: ModShift}, "shift+up"},
		{Key{Code: 'a', Mod: ModCtrl | ModAlt | ModShift}, "ctrl+alt+shift+a"},
		{Key{Code: '~', Text: "~"}, "~"},
		{Key{Code: 'a', Text: "a"}, "a"},
		{Key{Code: KeyEnter}, "enter"},
		{Key{Code: KeyTab}, "tab"},
		{Key{Code: KeyBackspace}, "backspace"},
		{Key{Code: KeyDelete}, "delete"},
		{Key{Code: KeyEsc}, "esc"},
		{Key{Code: KeyDown}, "down"},
		{Key{Code: KeyLeft}, "left"},
		{Key{Code: KeyRight}, "right"},
		{Key{Code: KeyHome}, "home"},
		{Key{Code: KeyEnd}, "end"},
		{Key{Code: KeyPgUp}, "pgup"},
		{Key{Code: KeyPgDown}, "pgdown"},
		{Key{Code: ' ', Text: " "}, "space"},
		{Key{Text: "hello", Paste: true}, "paste"},
		{Key{Text: "é"}, "é"},
	}
	for _, tt := range tests {
		if got := tt.key.String(); got != tt.want {
			t.Errorf("Key%+v.String() = %q, want %q", tt.key, got, tt.want)
		}
	}
}

func TestSpecialCodesAreNegativeAndDistinct(t *testing.T) {
	codes := []rune{KeyEnter, KeyTab, KeyBackspace, KeyDelete, KeyEsc, KeyUp, KeyDown,
		KeyLeft, KeyRight, KeyHome, KeyEnd, KeyPgUp, KeyPgDown}
	seen := map[rune]bool{}
	for _, c := range codes {
		if c >= 0 {
			t.Errorf("special code %d is not negative", c)
		}
		if seen[c] {
			t.Errorf("duplicate special code %d", c)
		}
		seen[c] = true
	}
}
