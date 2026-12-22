// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"sort"
	"strconv"
	"strings"
)

// menuItems is the most commands the slash menu lists at once; with its
// title line the popup is menuRows rows at most.
const (
	menuItems = 11
	menuRows  = menuItems + 1
)

// menuTitle is the popup's title line.
const menuTitle = " / commands · ↑/↓ move · tab completes · enter runs or completes · esc closes"

// menuEmpty is the one row shown when no command matches the typed word.
const menuEmpty = "(no matching commands)"

// argEmpty is the one row shown in the argument popup when the command offers
// no candidates and has no help text.
const argEmpty = "(type a value)"

// argNone is that row for a command whose usage is just its name.
const argNone = "(no arguments — enter runs it)"

// menuState is the slash popup's state. It is open as the command menu while
// the line is a lone command word ("/" and no space), and as the argument
// popup while the line is a registered command's word, a space and its
// arguments, with the cursor in one of the arguments; either way unless the
// user has dismissed it.
type menuState struct {
	open bool
	args bool // the open popup is the argument popup

	// dismissed is set by esc (or tab with no match in the command menu). A
	// dismissed command menu stays closed until the "/" token is abandoned; a
	// dismissed argument popup until the command word changes or the line is
	// cleared. dismissArg and dismissCmd say which popup, and for which
	// (lowercased) command word.
	dismissed  bool
	dismissArg bool
	dismissCmd string

	cmd  string // the lowercased command word of the argument popup
	word string // what the list was built for: the typed word (menu), or its place and text (arguments)
	list List

	// The argument popup's own state: the byte offset in the line where the
	// word under the cursor begins, that word as typed, the title line and
	// the muted row shown when the command offers no candidates.
	start   int
	partial string
	title   Line
	empty   string
}

// slashWord returns the command word of line (the text after its leading
// "/") and true when line is a lone command word: it starts with "/" and
// has no space in it.
func slashWord(line string) (string, bool) {
	if !strings.HasPrefix(line, "/") || strings.ContainsAny(line, " \t\r\n") {
		return "", false
	}
	return line[1:], true
}

// menuMatches returns the commands whose name or an alias starts with word,
// ignoring case, sorted by name, as candidates "/name" with the summary as
// the note.
func (r *Registry) menuMatches(word string) []Candidate {
	var cmds []*Command
	for _, c := range r.cmds {
		if hasPrefixFold(c.Name, word) {
			cmds = append(cmds, c)
			continue
		}
		for _, a := range c.Aliases {
			if hasPrefixFold(a, word) {
				cmds = append(cmds, c)
				break
			}
		}
	}
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].Name < cmds[j].Name })
	out := make([]Candidate, len(cmds))
	for i, c := range cmds {
		out[i] = Candidate{Text: "/" + c.Name, Note: c.Summary}
	}
	return out
}

// argSite is where the argument popup stands in the line.
type argSite struct {
	cmd     *Command
	word    string      // the command word as typed, lowercased
	start   int         // byte offset in the line where the word under the cursor begins
	partial string      // that word as typed
	cands   []Candidate // the command's candidates for it
}

// argTarget looks at the line for the argument popup. ok is false unless the
// line is "/name " and more with name a registered command or alias, and the
// cursor is past the command word.
func (m *Model) argTarget() (at argSite, ok bool) {
	v := m.Editor.Value()
	cur := m.textCursor()
	if !strings.HasPrefix(v, "/") || cur < 1 || cur > len(v) {
		return argSite{}, false
	}
	end := strings.IndexAny(v, " \t\r\n")
	if end < 0 {
		return argSite{}, false
	}
	c, found := m.Registry.Lookup(v[1:end])
	if !found {
		return argSite{}, false
	}
	start, cands := m.Registry.Complete(v[1:], cur-1)
	start++
	if start <= end {
		return argSite{}, false // the cursor is in the command word
	}
	return argSite{c, strings.ToLower(v[1:end]), start, v[start:cur], cands}, true
}

// argTitle is the argument popup's title: the usage (with its slash) and the
// summary.
func argTitle(c *Command) Line {
	usage := c.Usage
	if usage == "" {
		usage = c.Name
	}
	if !strings.HasPrefix(usage, "/") {
		usage = "/" + usage
	}
	if c.Summary != "" {
		usage += " · " + c.Summary
	}
	return Line{{Text: usage, Role: RoleAccent}}
}

// defaultHighlight is where the argument popup's highlight starts: on the
// candidate that is the word already typed in full, so that enter runs it
// rather than replace it with a longer one; else on the first candidate that
// is not an Example, and nowhere (hidden, with Selected 0) when there is none
// or when nothing is typed for the word yet, so enter runs the line as typed:
// "/volume " must report, not turn the volume off.
func defaultHighlight(cands []Candidate, partial string) (sel int, hidden bool) {
	if partial == "" {
		return 0, len(cands) > 0
	}
	for i, c := range cands {
		if c.Text == partial {
			return i, false
		}
	}
	for i, c := range cands {
		if !c.Example {
			return i, false
		}
	}
	return 0, len(cands) > 0
}

// argEmptyRow is the text of the muted row shown when c offers no
// candidates: that it takes no arguments, when it has no Complete and a Usage
// that names none, else the first line of its help.
func argEmptyRow(c *Command) string {
	if c.Complete == nil && c.Usage != "" && len(strings.Fields(c.Usage)) <= 1 {
		return argNone
	}
	first, _, _ := strings.Cut(strings.TrimSpace(c.Help), "\n")
	if first = strings.TrimSpace(first); first != "" {
		return first
	}
	return argEmpty
}

// syncMenu opens, refilters or closes the slash popup after the line may have
// changed. It opens only when allowOpen is set, which is after an edit:
// recalling history or accepting a search must not pop it open over a
// remembered command. The highlight goes back to the first row when the word
// changes.
func (m *Model) syncMenu(allowOpen bool) {
	mn := &m.menu
	if !m.opts.Slash || m.searching {
		mn.open = false
		return
	}
	word, isMenu := slashWord(m.Editor.Value())
	cmdWord := strings.ToLower(word)
	at, isArgs := argSite{}, false
	if !isMenu {
		if at, isArgs = m.argTarget(); isArgs {
			cmdWord = at.word
		}
	}
	if !isMenu && !isArgs {
		mn.open = false
		// Once the "/" token is abandoned or names no command, a fresh popup
		// may open. With the cursor in the command word the line still names
		// a command, so a dismissal stays.
		if !m.cursorInCommandWord() {
			mn.dismissed = false
		}
		return
	}
	if mn.dismissed && (mn.dismissArg != isArgs || (isArgs && mn.dismissCmd != cmdWord)) {
		mn.dismissed = false
	}
	switch {
	case mn.dismissed:
		mn.open = false
		return
	case !mn.open && !allowOpen:
		return
	}
	if isMenu {
		if !mn.open || mn.args || mn.word != word {
			mn.list = List{Items: m.Registry.menuMatches(word), Height: menuItems}
			mn.word = word
		}
		mn.args, mn.cmd, mn.open = false, "", true
		return
	}
	key := strconv.Itoa(at.start) + " " + cmdWord + " " + at.partial
	if !mn.open || !mn.args || mn.word != key {
		mn.list = List{Items: at.cands, Height: menuItems}
		mn.list.Selected, mn.list.noSel = defaultHighlight(at.cands, at.partial)
		mn.word = key
		mn.title = argTitle(at.cmd)
		mn.empty = argEmptyRow(at.cmd)
	} else {
		mn.list.Items = at.cands
	}
	mn.args, mn.cmd, mn.start, mn.partial, mn.open = true, cmdWord, at.start, at.partial, true
}

// cursorInCommandWord reports whether the line is "/name ..." for a
// registered command with the cursor still inside the command word.
func (m *Model) cursorInCommandWord() bool {
	v := m.Editor.Value()
	end := strings.IndexAny(v, " \t\r\n")
	if !strings.HasPrefix(v, "/") || end < 0 {
		return false
	}
	_, ok := m.Registry.Lookup(v[1:end])
	return ok && m.textCursor() <= end
}

// dismissMenu closes the popup until the line changes enough to want it
// again.
func (m *Model) dismissMenu() {
	mn := &m.menu
	mn.open, mn.dismissed = false, true
	mn.dismissArg, mn.dismissCmd = mn.args, mn.cmd
}

// menuKey handles a key while the slash popup is open and reports whether it
// was used. Keys it does not take go on to the editor, which edits the line
// (and syncMenu then refilters), or to the rest of Update.
func (m *Model) menuKey(k Key) bool {
	if k.Paste || k.Mod != 0 {
		return false
	}
	mn := &m.menu
	n := len(mn.list.Items)
	switch k.Code {
	case KeyUp, KeyDown:
		if n == 0 {
			return false // nothing to move over: the arrows walk the history
		}
		d := 1
		if k.Code == KeyUp {
			d = -1
		}
		if mn.list.noSel {
			// The first arrow brings the highlight in from the end it points at.
			mn.list.noSel = false
			mn.list.Selected = (n - 1) * (1 - d) / 2
		} else {
			mn.list.Selected = ((mn.list.Selected+d)%n + n) % n
		}
		mn.list.Move(0)
		return true
	case KeyTab, KeyEnter:
		if mn.args {
			return m.argMenuAccept(k)
		}
		c, ok := mn.list.Current()
		if ok && k.Code == KeyEnter {
			// A word that already names a command runs it: enter
			// completes only a partial word.
			if _, exact := m.Registry.Lookup(mn.word); exact {
				return false
			}
		}
		if ok {
			m.Editor.SetValue(c.Text + " ")
			m.Editor.SetCursor(len(splitGraphemes(c.Text)) + 1)
			mn.open = false
			// The command word is complete: its arguments are next.
			m.syncMenu(true)
			return true
		}
		m.dismissMenu()
		// No match: enter submits the raw line, which is the unknown
		// command path; tab only closes the menu.
		return k.Code == KeyTab
	case KeyEsc:
		m.dismissMenu()
		return true
	}
	return false
}

// argMenuAccept handles tab and enter in the argument popup. Either inserts
// the highlighted candidate, with a space, in place of the word under the
// cursor. Enter submits the line instead when the candidate is the word
// already typed in full, when only examples are listed and none has been
// moved onto, or when there are no candidates; tab does nothing without
// candidates, and takes the first example when the highlight is hidden.
func (m *Model) argMenuAccept(k Key) bool {
	mn := &m.menu
	c, ok := mn.list.Current()
	if !ok {
		return k.Code == KeyTab
	}
	if k.Code == KeyEnter && (mn.list.noSel || c.Text == mn.partial) {
		return false
	}
	m.replaceWord(mn.start, c.Text, true)
	m.syncMenu(true)
	return true
}

// menuLines returns the popup's title and rows: the visible commands or
// candidates, or the one muted row when there are none.
func (m *Model) menuLines() (Line, []Line) {
	mn := &m.menu
	if mn.args {
		if len(mn.list.Items) == 0 {
			return mn.title, []Line{{{Text: mn.empty, Role: RoleMuted}}}
		}
		return mn.title, mn.list.Lines()
	}
	title := Line{{Text: menuTitle, Role: RoleAccent}}
	if len(mn.list.Items) == 0 {
		return title, []Line{{{Text: menuEmpty, Role: RoleMuted}}}
	}
	return title, mn.list.Lines()
}
