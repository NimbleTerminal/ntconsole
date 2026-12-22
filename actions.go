// Copyright (c) 2026 Neomantra Corp.

package ntconsole

// Action describes a shortcut in the host's current state. ID is the command
// the host dispatches; Keys lists the binding names ([Key].String form, such
// as "ctrl+o") including aliases. A non-empty Disabled holds the reason the
// action is unavailable right now. Disabled actions are still matched, so an
// unavailable shortcut never leaks into the prompt editor.
type Action struct {
	ID       string
	Keys     []string
	Label    string
	Group    string
	Disabled string
}

// Actions is an ordered set of host shortcuts.
type Actions []Action

// Match returns the first action bound to k, disabled or not.
func (a Actions) Match(k Key) (Action, bool) {
	name := k.String()
	for _, action := range a {
		for _, key := range action.Keys {
			if key == name {
				return action, true
			}
		}
	}
	return Action{}, false
}
