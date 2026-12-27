// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// mType types s one rune at a time.
func mType(m *Model, s string) {
	for _, r := range s {
		m.Update(Key{Code: r, Text: string(r)})
	}
}

func mPress(m *Model, code rune, mod Mod) bool { return m.Update(Key{Code: code, Mod: mod}) }

func mCtrl(m *Model, r rune) bool { return mPress(m, r, ModCtrl) }

// mSubmit types s and presses enter.
func mSubmit(m *Model, s string) {
	mType(m, s)
	mPress(m, KeyEnter, 0)
}

type modelHarness struct {
	*Model
	load  []Invocation
	texts []string
}

// newHarness returns a Model with a "load" command that completes to
// nightly and standard, and an OnText that records its input.
func newHarness(t *testing.T, opts Options) *modelHarness {
	t.Helper()
	if opts.Prompt == "" {
		opts.Prompt = "> "
	}
	m, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	h := &modelHarness{Model: m}
	err = m.Registry.Register(Command{
		Name: "load", Aliases: []string{"ld"}, Summary: "load a document",
		Complete: func(args []string, partial string) []Candidate {
			return []Candidate{{Text: "nightly", Note: "fresh"}, {Text: "standard", Note: "regular"}}
		},
		Run: func(ctx *Ctx, inv Invocation) error {
			h.load = append(h.load, inv)
			fmt.Fprintln(ctx.Out, "loading")
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	m.OnText = func(ctx *Ctx, text string) { h.texts = append(h.texts, text) }
	return h
}

// logEntries returns the log as "role:text" strings.
func logEntries(m *Model) []string {
	lines, _ := m.Log.Lines()
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = fmt.Sprintf("%d:%s", l[0].Role, l.Text())
	}
	return out
}

func hasEntry(m *Model, role Role, sub string) bool {
	lines, _ := m.Log.Lines()
	for _, l := range lines {
		if len(l) > 0 && l[0].Role == role && strings.Contains(l.Text(), sub) {
			return true
		}
	}
	return false
}

func TestModelSlashDispatch(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mSubmit(h.Model, "/load x")
	if len(h.load) != 1 || h.load[0].Name != "load" || h.load[0].Arg(0) != "x" {
		t.Fatalf("load = %+v", h.load)
	}
	if !hasEntry(h.Model, RoleEcho, "> /load x") {
		t.Errorf("no echo: %q", logEntries(h.Model))
	}
	if !hasEntry(h.Model, RoleNormal, "loading") {
		t.Errorf("no command output: %q", logEntries(h.Model))
	}
	if got := h.History.Entries(); len(got) != 1 || got[0] != "/load x" {
		t.Errorf("history = %q", got)
	}
	if h.Editor.Value() != "" {
		t.Errorf("editor not reset: %q", h.Editor.Value())
	}

	mSubmit(h.Model, "hi")
	if len(h.texts) != 1 || h.texts[0] != "hi" || len(h.load) != 1 {
		t.Errorf("texts = %q, load = %d", h.texts, len(h.load))
	}

	mSubmit(h.Model, "/zz")
	if !hasEntry(h.Model, RoleError, `unknown command "zz" — try /help`) {
		t.Errorf("no slash-aware error entry: %q", logEntries(h.Model))
	}
	mSubmit(h.Model, "/help qq")
	if !hasEntry(h.Model, RoleError, `unknown command "qq" — try /help`) {
		t.Errorf("help NAME: no slash-aware error entry: %q", logEntries(h.Model))
	}
	if len(h.texts) != 1 {
		t.Errorf("slash line reached OnText: %q", h.texts)
	}
	// A blank line neither dispatches nor reaches OnText.
	mSubmit(h.Model, "  ")
	if len(h.texts) != 1 {
		t.Errorf("blank reached OnText: %q", h.texts)
	}
}

func TestModelNoSlash(t *testing.T) {
	h := newHarness(t, Options{})
	mSubmit(h.Model, "load x")
	if len(h.load) != 1 || h.load[0].Arg(0) != "x" {
		t.Fatalf("load = %+v", h.load)
	}
	mSubmit(h.Model, "zz")
	if !hasEntry(h.Model, RoleError, `unknown command "zz" — try help`) || hasEntry(h.Model, RoleError, "/help") {
		t.Errorf("no prefix-free error entry: %q", logEntries(h.Model))
	}
	if len(h.texts) != 0 {
		t.Errorf("OnText called with Slash off: %q", h.texts)
	}
}

func TestModelHistoryKeys(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mSubmit(h.Model, "/load x")
	mSubmit(h.Model, "/time")
	mSubmit(h.Model, "hello")
	// An empty line walks every entry.
	mPress(h.Model, KeyUp, 0)
	if got := h.Editor.Value(); got != "hello" {
		t.Fatalf("up = %q", got)
	}
	mPress(h.Model, KeyUp, 0)
	if got := h.Editor.Value(); got != "/time" {
		t.Fatalf("up up = %q", got)
	}
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyDown, 0)
	if got := h.Editor.Value(); got != "" {
		t.Fatalf("down down restores the empty line: %q", got)
	}
	// Typed text walks only the entries that start with it. The slash menu
	// would take up and down for "/lo", so dismiss it first.
	mType(h.Model, "/lo")
	mPress(h.Model, KeyEsc, 0)
	mPress(h.Model, KeyUp, 0)
	if got := h.Editor.Value(); got != "/load x" {
		t.Fatalf("up on /lo = %q", got)
	}
	mPress(h.Model, KeyUp, 0)
	if got := h.Editor.Value(); got != "/load x" {
		t.Fatalf("up at the oldest match = %q", got)
	}
	mPress(h.Model, KeyDown, 0)
	if got := h.Editor.Value(); got != "/lo" {
		t.Fatalf("down restores the draft: %q", got)
	}
	// Nothing starts with "dra": up leaves it.
	h.Editor.Reset()
	mType(h.Model, "dra")
	mPress(h.Model, KeyUp, 0)
	if got := h.Editor.Value(); got != "dra" {
		t.Fatalf("up with no match = %q", got)
	}
	// Down while not navigating leaves the line alone.
	mPress(h.Model, KeyDown, 0)
	if got := h.Editor.Value(); got != "dra" {
		t.Fatalf("idle down = %q", got)
	}
	h.Editor.Reset()

	// Reverse search.
	mCtrl(h.Model, 'r')
	mType(h.Model, "loa")
	s := h.Screen()
	if got := s.Prompt.Text(); got != "(search) loa: /load x" {
		t.Fatalf("search prompt = %q", got)
	}
	if s.Cursor != len("(search) loa") {
		t.Errorf("search cursor = %d", s.Cursor)
	}
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load x" {
		t.Fatalf("accepted = %q", got)
	}
	if len(h.load) != 1 {
		t.Errorf("enter in search submitted the line")
	}
	if got := h.Screen().Prompt.Text(); got != "> /load x" {
		t.Errorf("prompt after search = %q", got)
	}

	// ctrl+r again finds the next older match; esc cancels.
	h.Editor.Reset()
	mSubmit(h.Model, "/load y")
	h.Editor.Reset()
	mCtrl(h.Model, 'r')
	mType(h.Model, "load")
	if got := h.Screen().Prompt.Text(); got != "(search) load: /load y" {
		t.Fatalf("first match = %q", got)
	}
	mCtrl(h.Model, 'r')
	if got := h.Screen().Prompt.Text(); got != "(search) load: /load x" {
		t.Fatalf("next match = %q", got)
	}
	mCtrl(h.Model, 'r') // no older match: stays
	if got := h.Screen().Prompt.Text(); got != "(search) load: /load x" {
		t.Fatalf("no older match = %q", got)
	}
	mPress(h.Model, KeyBackspace, 0)
	if got := h.Screen().Prompt.Text(); got != "(search) loa: /load y" {
		t.Fatalf("backspace = %q", got)
	}
	mPress(h.Model, KeyEsc, 0)
	if got := h.Editor.Value(); got != "" {
		t.Errorf("esc changed the editor: %q", got)
	}
	if got := h.Screen().Prompt.Text(); got != "> " {
		t.Errorf("prompt after esc = %q", got)
	}
	// A failed search shows no match.
	mCtrl(h.Model, 'r')
	mType(h.Model, "zzz")
	if got := h.Screen().Prompt.Text(); got != "(search) zzz: " {
		t.Errorf("failed search = %q", got)
	}
}

func TestModelTabCompletion(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/lo")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load " {
		t.Fatalf("/lo tab = %q", got)
	}
	// In slash mode the argument popup is open now; once dismissed, tab-tab
	// opens the classic completion list.
	if !h.menu.open || !h.menu.args {
		t.Fatal("argument popup not open after completing the command word")
	}
	mPress(h.Model, KeyEsc, 0)
	mPress(h.Model, KeyTab, 0)
	mPress(h.Model, KeyTab, 0)
	if got := h.Screen().List; len(got) != 2 || h.Screen().ListTitle != nil {
		t.Fatalf("list after tab tab = %v", got)
	}
	if h.Editor.Value() != "/load " {
		t.Errorf("tab changed the line: %q", h.Editor.Value())
	}
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load standard" {
		t.Fatalf("accepted = %q", got)
	}
	if h.Screen().List != nil {
		t.Error("list still open")
	}
	if len(h.load) != 0 {
		t.Error("enter in the list submitted the line")
	}

	// Esc closes the list without changing the line; other keys close it and
	// are processed.
	h.Editor.SetValue("/load ")
	mPress(h.Model, KeyTab, 0)
	mPress(h.Model, KeyTab, 0)
	if h.Screen().List == nil {
		t.Fatal("list not open")
	}
	mPress(h.Model, KeyEsc, 0)
	if h.Screen().List != nil || h.Editor.Value() != "/load " {
		t.Errorf("esc: list=%v value=%q", h.Screen().List, h.Editor.Value())
	}
	mPress(h.Model, KeyTab, 0)
	mPress(h.Model, KeyTab, 0)
	mType(h.Model, "n")
	if h.Screen().List != nil || h.Editor.Value() != "/load n" {
		t.Errorf("typing: list=%v value=%q", h.Screen().List, h.Editor.Value())
	}
	// A tab in the middle of a typed word completes it.
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load nightly " {
		t.Errorf("complete n = %q", got)
	}

	// Without a leading slash the line is prompt text: nothing to complete.
	h.Editor.SetValue("lo")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "lo" {
		t.Errorf("tab on prompt text = %q", got)
	}
}

func TestModelTabCommonPrefix(t *testing.T) {
	m, _ := New(Options{Slash: false})
	for _, name := range []string{"Alpha", "alpine", "stat", "status"} {
		run := func(*Ctx, Invocation) error { return nil }
		if err := m.Registry.Register(Command{Name: name, Run: run}); err != nil {
			t.Fatal(err)
		}
	}
	// Case-insensitive matches share no case-exact prefix: the typed text is
	// never shortened.
	mType(m, "alp")
	mPress(m, KeyTab, 0)
	if got := m.Editor.Value(); got != "alp" {
		t.Fatalf("alp tab = %q", got)
	}
	// The common prefix is inserted when it extends the word.
	m.Editor.SetValue("sta")
	mPress(m, KeyTab, 0)
	if got := m.Editor.Value(); got != "stat" {
		t.Fatalf("sta tab = %q", got)
	}
	mPress(m, KeyTab, 0)
	if m.Screen().List == nil {
		t.Error("second tab did not open the list")
	}
	// Cursor mid-line: text after the cursor is kept.
	mPress(m, KeyEsc, 0)
	m.Editor.SetValue("st tail")
	m.Editor.SetCursor(2)
	mPress(m, KeyTab, 0)
	if got := m.Editor.Value(); got != "stat tail" {
		t.Errorf("mid-line = %q", got)
	}
}

func TestModelReservedAndDeclined(t *testing.T) {
	h := newHarness(t, Options{
		Slash:    true,
		Reserved: Actions{{ID: "toggle", Keys: []string{"~"}, Disabled: "off"}},
	})
	if h.Update(Key{Code: '~', Text: "~"}) {
		t.Error("reserved key handled")
	}
	if h.Editor.Value() != "" {
		t.Errorf("reserved key reached the editor: %q", h.Editor.Value())
	}
	if mCtrl(h.Model, 'c') {
		t.Error("ctrl+c on an empty line handled")
	}
	mType(h.Model, "abc")
	if !mCtrl(h.Model, 'c') {
		t.Error("ctrl+c on text not handled")
	}
	if h.Editor.Value() != "" {
		t.Errorf("not cleared: %q", h.Editor.Value())
	}
	if h.Update(Key{Code: 0}) {
		t.Error("unbound key handled")
	}
	if !h.Update(Key{Code: 'a', Text: "a"}) {
		t.Error("typed key not handled")
	}
}

func TestModelPager(t *testing.T) {
	h := newHarness(t, Options{LogMax: 100})
	for i := 0; i < 30; i++ {
		h.Log.Add(KindOutput, fmt.Sprint("line ", i))
	}
	h.PageSize = 5
	if !mPress(h.Model, KeyPgUp, 0) {
		t.Fatal("pgup not handled")
	}
	s := h.Screen()
	if s.Following || len(s.Log) != 25 {
		t.Errorf("following=%v len=%d", s.Following, len(s.Log))
	}
	mPress(h.Model, KeyEnd, ModCtrl)
	if !h.Screen().Following {
		t.Error("ctrl+end did not follow")
	}
}

type modelFailStore struct {
	loadErr   error
	appendErr error
}

func (f modelFailStore) Load() ([]string, error) { return nil, f.loadErr }
func (f modelFailStore) Append(string) error     { return f.appendErr }

func TestModelStoreErrors(t *testing.T) {
	// A nil store means memory.
	m, err := New(Options{})
	if err != nil || m.History == nil {
		t.Fatalf("nil store: %v", err)
	}

	// A load error is returned and logged; the model works.
	m, err = New(Options{Store: modelFailStore{loadErr: errors.New("disk gone")}})
	if err == nil || m == nil {
		t.Fatalf("New = %v, %v", m, err)
	}
	if !hasEntry(m, RoleError, "disk gone") {
		t.Errorf("load error not logged: %q", logEntries(m))
	}

	// Append errors are logged once per distinct text.
	m, err = New(Options{Store: modelFailStore{appendErr: errors.New("read-only")}})
	if err != nil {
		t.Fatal(err)
	}
	mSubmit(m, "one")
	mSubmit(m, "two")
	n := 0
	for _, e := range logEntries(m) {
		if strings.HasPrefix(e, fmt.Sprintf("%d:", RoleError)) && strings.Contains(e, "read-only") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("store error lines = %d, want 1: %q", n, logEntries(m))
	}
	if got := m.History.Entries(); len(got) != 2 {
		t.Errorf("history = %q", got)
	}
}

func TestModelCtx(t *testing.T) {
	host := &struct{ n int }{7}
	h := newHarness(t, Options{Host: host})
	ctx := h.Ctx()
	if ctx.Host != any(host) {
		t.Error("Host not passed")
	}
	fmt.Fprint(ctx.Out, "out\n")
	fmt.Fprint(ctx.Err, "err\n")
	if !hasEntry(h.Model, RoleNormal, "out") || !hasEntry(h.Model, RoleError, "err") {
		t.Errorf("log = %q", logEntries(h.Model))
	}

	// A command's unterminated output is flushed when it returns.
	h.Registry.Register(Command{Name: "raw", Run: func(c *Ctx, _ Invocation) error {
		io.WriteString(c.Out, "no newline")
		return nil
	}})
	mSubmit(h.Model, "raw")
	if !hasEntry(h.Model, RoleNormal, "no newline") {
		t.Errorf("unterminated output lost: %q", logEntries(h.Model))
	}

	// Go runs in the background and writes to the log, partial line included.
	ctx.Go(func(out io.Writer) { fmt.Fprint(out, "from goroutine") })
	deadline := time.After(2 * time.Second)
	for !hasEntry(h.Model, RoleNormal, "from goroutine") {
		select {
		case <-h.Log.Changed():
		case <-deadline:
			t.Fatalf("goroutine output never arrived: %q", logEntries(h.Model))
		}
	}
}

func TestModelClearCommand(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mSubmit(h.Model, "/load x")
	mSubmit(h.Model, "/clear ") // the space ends the command word; enter would complete it
	if lines, _ := h.Log.Lines(); len(lines) != 0 {
		t.Errorf("log after /clear: %q", logEntries(h.Model))
	}
}

func TestModelPasteAndPlaceholder(t *testing.T) {
	h := newHarness(t, Options{})
	h.Update(Key{Paste: true, Text: "load\nx"})
	if got := h.Editor.Value(); got != "load x" {
		t.Errorf("paste = %q", got)
	}
	mCtrl(h.Model, 'r')
	h.Update(Key{Paste: true, Text: "lo"})
	if got := h.Screen().Prompt.Text(); !strings.HasPrefix(got, "(search) lo:") {
		t.Errorf("paste in search = %q", got)
	}
}

func TestModelBusy(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	if h.Busy() {
		t.Fatal("busy when idle")
	}
	// The completion list.
	h.Editor.SetValue("/load ")
	mPress(h.Model, KeyTab, 0)
	mPress(h.Model, KeyTab, 0)
	if !h.Busy() {
		t.Fatal("not busy with the list open")
	}
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() {
		t.Error("busy after esc closed the list")
	}
	// Reverse search.
	mCtrl(h.Model, 'r')
	if !h.Busy() {
		t.Fatal("not busy while searching")
	}
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() {
		t.Error("busy after esc ended the search")
	}
}

// menuRowsText returns the slash menu's rows as plain text.
func menuRowsText(m *Model) []string {
	var out []string
	for _, l := range m.Screen().List {
		out = append(out, l.Text())
	}
	return out
}

func TestSlashMenuOpensAndFilters(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	if s := h.Screen(); s.List != nil || s.ListTitle != nil {
		t.Fatalf("menu with an empty line: %+v", s)
	}
	mType(h.Model, "/")
	if !h.Busy() {
		t.Error("not busy with the menu open")
	}
	s := h.Screen()
	if len(s.List) != 3 || s.ListTitle.Text() != menuTitle || s.ListTitle[0].Role != RoleAccent {
		t.Fatalf("title %q rows %q", s.ListTitle.Text(), menuRowsText(h.Model))
	}
	// Sorted by name, "/name" then the summary as the note.
	if got := s.List[2]; got[0].Text != "/load" || got[len(got)-1].Text != "load a document" || s.List[0][0].Role != RoleSelected {
		t.Errorf("last row = %+v", got)
	}
	if got := s.List[0].Text(); !strings.HasPrefix(got, "/clear") {
		t.Errorf("first row = %q", got)
	}

	mType(h.Model, "Lo")
	if got := menuRowsText(h.Model); len(got) != 1 || !strings.HasPrefix(got[0], "/load") {
		t.Errorf("/Lo = %q", got)
	}
	// An alias matches and lists its command once.
	h.Editor.Reset()
	mType(h.Model, "/ld")
	if got := menuRowsText(h.Model); len(got) != 1 || !strings.HasPrefix(got[0], "/load") {
		t.Errorf("/ld = %q", got)
	}
	// No match: one muted row.
	h.Editor.Reset()
	mType(h.Model, "/zz")
	s = h.Screen()
	if len(s.List) != 1 || s.List[0].Text() != menuEmpty || s.List[0][0].Role != RoleMuted || s.ListTitle == nil {
		t.Errorf("no match: %+v", s)
	}

	// Slash off: never.
	off := newHarness(t, Options{})
	mType(off.Model, "/")
	if off.Busy() || off.Screen().List != nil {
		t.Error("menu open with Slash off")
	}
	// Not at the start of the line.
	h.Editor.Reset()
	mType(h.Model, "a/")
	if h.Busy() {
		t.Error("menu open for a/")
	}
}

func TestSlashMenuNavigateAndComplete(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/")
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyDown, 0) // wraps to the first
	mPress(h.Model, KeyUp, 0)   // wraps to the last
	if got := h.Screen().List[2][0].Role; got != RoleSelected {
		t.Fatalf("highlight not on the last row after wrapping: %+v", h.Screen().List)
	}
	mPress(h.Model, KeyUp, 0)
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load " {
		t.Fatalf("enter completed %q", got)
	}
	// The command word is complete, so the argument popup takes over.
	if !h.Busy() || !h.menu.args || len(h.load) != 0 || len(logEntries(h.Model)) != 0 {
		t.Errorf("enter submitted or the argument popup is not open: busy %v log %q", h.Busy(), logEntries(h.Model))
	}
	// The cursor is after the space: typing continues the arguments.
	mType(h.Model, "x")
	if got := h.Editor.Value(); got != "/load x" {
		t.Errorf("typed after completion: %q", got)
	}
	if rows := h.Screen().List; len(rows) != 1 || rows[0].Text() != argEmpty || rows[0][0].Role != RoleMuted {
		t.Errorf("rows after x: %q", menuRowsText(h.Model))
	}

	// Tab completes too, and filtering picks the first match.
	h.Editor.Reset()
	mType(h.Model, "/h")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/help " || !h.menu.args {
		t.Errorf("tab completed %q, args popup %v", got, h.menu.args)
	}
	// A word that already names a command runs it on enter; tab completes.
	h.Editor.Reset()
	mType(h.Model, "/clear")
	mPress(h.Model, KeyEnter, 0)
	if h.Editor.Value() != "" || h.Busy() {
		t.Errorf("enter on /clear: value %q busy %v", h.Editor.Value(), h.Busy())
	}
	mType(h.Model, "/ld")
	mPress(h.Model, KeyEnter, 0) // an alias too
	if h.Editor.Value() != "" || len(h.load) != 1 {
		t.Errorf("enter on /ld: value %q, load %d", h.Editor.Value(), len(h.load))
	}
	mType(h.Model, "/Load")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load " {
		t.Errorf("tab on /Load = %q", got)
	}
}

func TestSlashMenuNoMatch(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/zz")
	mPress(h.Model, KeyTab, 0)
	if h.Busy() || h.Editor.Value() != "/zz" || len(h.History.Entries()) != 0 {
		t.Errorf("tab with no match: busy %v value %q", h.Busy(), h.Editor.Value())
	}
	// Enter with no match submits the raw line.
	h.Editor.Reset()
	mType(h.Model, "/qq")
	mPress(h.Model, KeyEnter, 0)
	if !hasEntry(h.Model, RoleError, `unknown command "qq" — try /help`) {
		t.Errorf("no unknown-command error: %q", logEntries(h.Model))
	}
	if h.Busy() || h.Editor.Value() != "" {
		t.Errorf("after submit: busy %v value %q", h.Busy(), h.Editor.Value())
	}
}

func TestSlashMenuDismiss(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/lo")
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() || h.Screen().List != nil {
		t.Fatal("esc did not close the menu")
	}
	// Stays closed while the word is edited.
	mType(h.Model, "o")
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	if h.Busy() {
		t.Error("menu reopened while the / token was still there")
	}
	// Clearing the line abandons the token; a fresh "/" reopens.
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	if h.Editor.Value() != "" {
		t.Fatalf("value %q", h.Editor.Value())
	}
	mType(h.Model, "/")
	if !h.Busy() {
		t.Error("menu did not reopen after the token was abandoned")
	}
	// A space after a command word ends the command menu: the argument
	// popup opens, and removing the space brings the menu back.
	mPress(h.Model, KeyEsc, 0)
	mType(h.Model, "load")
	if h.Busy() {
		t.Error("menu open after dismissal")
	}
	mType(h.Model, " ")
	if !h.Busy() || !h.menu.args {
		t.Error("argument popup closed by a dismissed menu")
	}
	mPress(h.Model, KeyBackspace, 0)
	if !h.Busy() || h.menu.args {
		t.Error("dismissal survived a space")
	}
}

func TestSlashMenuSpaceSwitchesToArguments(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/load")
	if !h.Busy() || h.menu.args {
		t.Fatal("command menu not open")
	}
	mType(h.Model, " ")
	if !h.Busy() || !h.menu.args {
		t.Error("space did not switch to the argument popup")
	}
	// An unknown command has no arguments to help with.
	h.Editor.Reset()
	mType(h.Model, "/zz ")
	if h.Busy() || h.Screen().ListTitle != nil {
		t.Error("popup open for an unknown command")
	}
}

func TestSlashMenuEditing(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/")
	mPress(h.Model, KeyDown, 0)
	// Moving the cursor keeps the highlight and the line.
	mPress(h.Model, KeyLeft, 0)
	mPress(h.Model, KeyRight, 0)
	mPress(h.Model, KeyHome, 0)
	mPress(h.Model, KeyEnd, 0)
	if h.Editor.Value() != "/" || h.Screen().List[1][0].Role != RoleSelected {
		t.Errorf("cursor keys: value %q rows %+v", h.Editor.Value(), h.Screen().List)
	}
	// An edit refilters and resets the highlight to the first item.
	mType(h.Model, "l")
	mPress(h.Model, KeyBackspace, 0)
	if rows := h.Screen().List; len(rows) != 3 || rows[0][0].Role != RoleSelected {
		t.Errorf("after edit: %+v", rows)
	}
	// Delete at the cursor edits the word too.
	mType(h.Model, "xx")
	mPress(h.Model, KeyLeft, 0)
	mPress(h.Model, KeyLeft, 0)
	mPress(h.Model, KeyDelete, 0)
	mPress(h.Model, KeyDelete, 0)
	if h.Editor.Value() != "/" || len(h.Screen().List) != 3 {
		t.Errorf("delete: value %q rows %q", h.Editor.Value(), menuRowsText(h.Model))
	}
}

func TestSlashMenuLeavesHistoryAlone(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mSubmit(h.Model, "first")
	mSubmit(h.Model, "/load x")
	mType(h.Model, "/")
	mPress(h.Model, KeyUp, 0)
	mPress(h.Model, KeyDown, 0)
	if h.Editor.Value() != "/" || !h.Busy() {
		t.Errorf("up/down touched the line: %q", h.Editor.Value())
	}
	mPress(h.Model, KeyBackspace, 0)

	// Recalling a command word from history does not open the menu, so the
	// walk goes on.
	if err := h.History.Add("/help"); err != nil {
		t.Fatal(err)
	}
	mPress(h.Model, KeyUp, 0)
	if h.Editor.Value() != "/help" || h.Busy() {
		t.Fatalf("recalled %q, busy %v", h.Editor.Value(), h.Busy())
	}
	mPress(h.Model, KeyUp, 0)
	if h.Editor.Value() != "/load x" {
		t.Errorf("history walk stopped at %q", h.Editor.Value())
	}
	mPress(h.Model, KeyDown, 0)
	if h.Editor.Value() != "/help" {
		t.Errorf("down gave %q", h.Editor.Value())
	}
	// Editing the recalled word opens it.
	mType(h.Model, "x")
	if !h.Busy() {
		t.Error("menu did not open on an edit of a recalled word")
	}
}

func TestSlashMenuReverseSearch(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	if err := h.History.Add("/help"); err != nil {
		t.Fatal(err)
	}
	mType(h.Model, "/")
	mCtrl(h.Model, 'r')
	if s := h.Screen(); s.ListTitle != nil || s.List != nil || !h.Busy() {
		t.Errorf("menu drawn during a search: %+v", s)
	}
	mType(h.Model, "hel")
	mPress(h.Model, KeyEnter, 0) // accepts the match
	if h.Editor.Value() != "/help" || h.Busy() {
		t.Errorf("accepted %q, busy %v", h.Editor.Value(), h.Busy())
	}
}

func TestSlashMenuWindow(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	for i := 0; i < 20; i++ {
		err := h.Registry.Register(Command{
			Name: fmt.Sprintf("cmd%02d", i), Summary: "s",
			Run: func(*Ctx, Invocation) error { return nil },
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	mType(h.Model, "/cmd")
	if got := len(h.Screen().List); got != menuItems {
		t.Fatalf("rows = %d, want %d", got, menuItems)
	}
	// Move down past the window: it scrolls to keep the highlight.
	for i := 0; i < 15; i++ {
		mPress(h.Model, KeyDown, 0)
	}
	rows := h.Screen().List
	if rows[len(rows)-1][0].Role != RoleSelected || rows[len(rows)-1][0].Text != "/cmd15" {
		t.Errorf("window after 15 downs: %q", menuRowsText(h.Model))
	}
	mPress(h.Model, KeyEnter, 0)
	if h.Editor.Value() != "/cmd15 " {
		t.Errorf("completed %q", h.Editor.Value())
	}
}

// Run runs a line from elsewhere as an entered one (dispatch or OnText),
// echoed as a remote line with the mark and kept out of the history, and
// leaves the line being typed, and the menu open over it, as they were. A
// typed line's echo never shows the mark.
func TestModelRun(t *testing.T) {
	h := newHarness(t, Options{Slash: true})
	mType(h.Model, "/lo")
	if !h.menu.open {
		t.Fatal("the menu did not open")
	}
	h.Run("/load standard")
	h.Run("hello")
	if len(h.load) != 1 || h.load[0].Arg(0) != "standard" || len(h.texts) != 1 || h.texts[0] != "hello" {
		t.Fatalf("load %+v, texts %q", h.load, h.texts)
	}
	if !hasEntry(h.Model, RoleMuted, "⇢ /load standard") || !hasEntry(h.Model, RoleNormal, "loading") {
		t.Errorf("log %q", logEntries(h.Model))
	}
	if es := h.Log.Entries(); es[0].Kind != KindRemote || es[0].Text != "⇢ /load standard" {
		t.Errorf("entry %+v", es[0])
	}
	if got := h.History.Entries(); len(got) != 0 {
		t.Errorf("history %q", got)
	}
	if h.Editor.Value() != "/lo" || !h.menu.open {
		t.Errorf("the line being typed is %q (menu open %v), want it kept", h.Editor.Value(), h.menu.open)
	}
	mPress(h.Model, KeyEnter, 0) // the menu completes, enter runs it
	mPress(h.Model, KeyEnter, 0)
	if len(h.load) != 2 {
		t.Errorf("the typed line did not run after: load %+v", h.load)
	}
	mSubmit(h.Model, "⇢ x ⇢")
	if !hasEntry(h.Model, RoleEcho, "> ? x ?") || len(h.texts) != 2 || h.texts[1] != "⇢ x ⇢" {
		t.Errorf("typed echo %q, texts %q", logEntries(h.Model), h.texts)
	}
}

// A marked line draws its mark at the start of every row it wraps onto;
// the selection treats a repeated mark as the row's start and copies the
// text once.
func TestLogMarkWraps(t *testing.T) {
	m, err := New(Options{Slash: true})
	if err != nil {
		t.Fatal(err)
	}
	m.Run("aaaa bbbb cccc dddd")
	rows := Layout(m.Screen(), 8, 6)
	var got []string
	for _, r := range rows[:5] {
		if t := r.Text(); t != "" {
			got = append(got, t)
		}
	}
	if strings.Join(got, "|") != "⇢ aaaa|⇢ bbbb|⇢ cccc|⇢ dddd" {
		t.Fatalf("rows %q", got)
	}
	// Drag from the mark of the second row to the end of the last.
	s := m.Screen()
	first := -1
	for i, r := range Layout(s, 8, 6) {
		if strings.HasPrefix(r.Text(), "⇢ b") {
			first = i
		}
	}
	m.Mouse(Mouse{Action: MousePress, X: 0, Y: first}, s, 8, 6, nil)
	m.Mouse(Mouse{Action: MouseDrag, X: 7, Y: first + 2}, s, 8, 6, nil)
	m.Mouse(Mouse{Action: MouseRelease, X: 7, Y: first + 2}, s, 8, 6, nil)
	if text, ok := m.Selection(); !ok || text != "bbbb cccc dddd" {
		t.Errorf("selection %q %v", text, ok)
	}
}

// Clearing or editing a recalled line leaves the walk: up starts again from
// the newest entry, and the edited line is the draft that down brings back.
func TestModelHistoryAfterClearAndEdit(t *testing.T) {
	start := func() *modelHarness {
		h := newHarness(t, Options{})
		for _, s := range []string{"one", "two", "three", "three more"} {
			_ = h.History.Add(s)
		}
		return h
	}
	want := func(h *modelHarness, what, line string) {
		t.Helper()
		if got := h.Editor.Value(); got != line {
			t.Errorf("%s: %q, want %q", what, got, line)
		}
	}
	h := start()
	mPress(h.Model, KeyUp, 0)
	mPress(h.Model, KeyUp, 0)
	want(h, "up up", "three")
	mCtrl(h.Model, 'c')
	mPress(h.Model, KeyDown, 0)
	want(h, "down after ctrl+c", "")
	mPress(h.Model, KeyUp, 0)
	want(h, "up after ctrl+c", "three more")

	h = start()
	mPress(h.Model, KeyUp, 0)
	mPress(h.Model, KeyUp, 0)
	mPress(h.Model, KeyUp, 0)
	want(h, "up up up", "two")
	mType(h.Model, " EDITED")
	mPress(h.Model, KeyDown, 0)
	want(h, "down after an edit", "two EDITED")
	mPress(h.Model, KeyUp, 0)
	want(h, "up after an edit no entry starts with", "two EDITED")

	h = start()
	for range 3 {
		mPress(h.Model, KeyUp, 0)
	}
	mCtrl(h.Model, 'u')
	mType(h.Model, "thr")
	mPress(h.Model, KeyUp, 0)
	want(h, "up walks by the edited line", "three more")
	mPress(h.Model, KeyDown, 0)
	want(h, "down restores the edited line", "thr")
}

// PromptScreen is Screen but for the log, whatever is open.
func TestPromptScreen(t *testing.T) {
	m, err := New(Options{Prompt: "> ", Slash: true})
	if err != nil {
		t.Fatal(err)
	}
	m.Log.Add(KindOutput, "one\ntwo\nthree")
	m.Log.ScrollBy(-1)
	check := func(when string) {
		t.Helper()
		got, want := m.PromptScreen(), m.Screen()
		if got.Log != nil || !got.Following {
			t.Errorf("%s: a log of %d lines, following %v", when, len(got.Log), got.Following)
		}
		if len(want.Log) == 0 || want.Following {
			t.Fatalf("%s: the Screen to compare with has no scrolled log", when)
		}
		if !reflect.DeepEqual(got.List, want.List) || !reflect.DeepEqual(got.ListTitle, want.ListTitle) {
			t.Errorf("%s: list %v %v, want %v %v", when, got.ListTitle, got.List, want.ListTitle, want.List)
		}
		if !reflect.DeepEqual(got.Prompt, want.Prompt) || got.Cursor != want.Cursor {
			t.Errorf("%s: prompt %v at %d, want %v at %d", when, got.Prompt, got.Cursor, want.Prompt, want.Cursor)
		}
	}
	check("empty")
	m.Update(Key{Code: '/', Text: "/"})
	if len(m.PromptScreen().List) == 0 {
		t.Error("the menu is not in it")
	}
	check("with the menu open")
	m.Update(Key{Code: KeyEsc})
	m.Update(Key{Code: 'r', Mod: ModCtrl})
	check("in a search")
}

func TestCtxRemote(t *testing.T) {
	m, _ := New(Options{Slash: true})
	var got []string
	note := func(ctx *Ctx, what string) { got = append(got, fmt.Sprint(what, " ", ctx.Remote())) }
	m.OnText = func(ctx *Ctx, text string) { note(ctx, text) }
	_ = m.Registry.Register(Command{Name: "who", Run: func(ctx *Ctx, _ Invocation) error { note(ctx, "who"); return nil }})
	_ = m.Registry.Register(Command{Name: "nest", Run: func(ctx *Ctx, _ Invocation) error { m.Run("/who"); note(ctx, "nest"); return nil }})
	mSubmit(m, "/who")
	m.Run("/who")
	mSubmit(m, "hi")
	m.Run("hi")
	mSubmit(m, "/nest") // a typed command that runs a remote line is still a typed one
	mSubmit(m, "/who")
	m.Run("/nest") // and a remote line that runs another is still remote after it
	_ = m.Registry.Register(Command{Name: "boom", Run: func(*Ctx, Invocation) error { panic("boom") }})
	func() {
		defer func() {
			if recover() == nil {
				t.Error("boom did not panic")
			}
		}()
		m.Run("/boom")
	}()
	mSubmit(m, "/who") // a panic in a remote line leaves nothing remote
	want := []string{"who false", "who true", "hi false", "hi true", "who true", "nest false", "who false",
		"who true", "nest true", "who false"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if (&Ctx{}).Remote() || (*Ctx)(nil).Remote() {
		t.Error("remote without a Model")
	}
}
