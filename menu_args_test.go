// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// argHarness is a harness with two more commands: "go", which has a Usage
// and a Complete, and "tool", which takes anything and has two lines of help.
func argHarness(t *testing.T) *modelHarness {
	t.Helper()
	h := newHarness(t, Options{Slash: true, LogMax: 200})
	run := func(*Ctx, Invocation) error { return nil }
	for _, c := range []Command{
		{
			Name: "go", Usage: "go [fast|slow] [N]", Summary: "move along", Run: run,
			Complete: func(args []string, _ string) []Candidate {
				if len(args) == 0 {
					return []Candidate{{Text: "fast", Note: "quickly"}, {Text: "slow", Display: "slow!", Note: "gently"}}
				}
				return nil
			},
		},
		{Name: "tool", Summary: "do a thing", Help: "Does the thing.\nSecond line.", Run: run},
		{Name: "bare", Run: run},
		{Name: "stop", Usage: "stop", Summary: "halt", Run: run},
		{Name: "size", Usage: "size [N%|N]", Summary: "set the size", Run: run, Complete: func(args []string, _ string) []Candidate {
			return []Candidate{{Text: "40%", Note: "a share", Example: true}, {Text: "10", Note: "rows", Example: true}}
		}},
		{Name: "when", Usage: "when [now|TIME]", Summary: "set the time", Run: run, Complete: func(args []string, _ string) []Candidate {
			return []Candidate{{Text: "now", Note: "the wall clock"}, {Text: "09:30", Note: "a time of day", Example: true}}
		}},
	} {
		if err := h.Registry.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestArgPopupAppears(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load")
	if h.menu.args {
		t.Fatal("argument popup for a lone command word")
	}
	mType(h.Model, " ")
	if !h.Busy() {
		t.Fatal("not busy with the argument popup open")
	}
	s := h.Screen()
	// The harness's load has no Usage: its name stands in, with the slash.
	if got := s.ListTitle.Text(); got != "/load · load a document" || s.ListTitle[0].Role != RoleAccent {
		t.Errorf("title %q role %v", got, s.ListTitle[0].Role)
	}
	rows := menuRowsText(h.Model)
	if len(rows) != 2 || rows[0] != "nightly  fresh" || rows[1] != "standard  regular" || s.List[0][0].Role == RoleSelected || s.List[1][0].Role == RoleSelected {
		t.Errorf("rows %q", rows)
	}
	if n := s.List[0]; n[len(n)-1].Role != RoleMuted {
		t.Errorf("note role %v", n[len(n)-1].Role)
	}

	// An alias counts, case does not, and the command's Usage leads the title.
	h.Editor.Reset()
	mType(h.Model, "/LD ")
	if !h.menu.args || len(h.Screen().List) != 2 {
		t.Errorf("/LD : %q", menuRowsText(h.Model))
	}
	h.Editor.Reset()
	mType(h.Model, "/go ")
	if got := h.Screen().ListTitle.Text(); got != "/go [fast|slow] [N] · move along" {
		t.Errorf("title %q", got)
	}
	// Display is what shows, Text is what is inserted.
	if got := menuRowsText(h.Model); got[1] != "slow!  gently" {
		t.Errorf("rows %q", got)
	}

	// Not for an unknown command, a prompt line or a host without Slash.
	for _, line := range []string{"/zz ", "go ", "a /load "} {
		h.Editor.Reset()
		mType(h.Model, line)
		if h.Busy() || h.Screen().ListTitle != nil {
			t.Errorf("popup open for %q", line)
		}
	}
	off := newHarness(t, Options{})
	mType(off.Model, "load ")
	if off.Busy() {
		t.Error("popup open with Slash off")
	}
}

func TestArgPopupFilters(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load s")
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != "standard  regular" {
		t.Errorf("/load s = %q", got)
	}
	mType(h.Model, "x")
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != argEmpty {
		t.Errorf("/load sx = %q", got)
	}
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	if got := menuRowsText(h.Model); len(got) != 2 {
		t.Errorf("/load = %q", got)
	}
	// With nothing typed for the word nothing is highlighted; a word that
	// matches highlights the first row, and the highlight is hidden again
	// when the word is emptied.
	if r := h.Screen().List; r[0][0].Role == RoleSelected || r[1][0].Role == RoleSelected {
		t.Errorf("highlight on an empty word: %+v", r)
	}
	mType(h.Model, "n")
	if r := h.Screen().List; len(r) != 1 || r[0][0].Role != RoleSelected {
		t.Errorf("highlight on n: %+v", r)
	}
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyDown, 0)
	mType(h.Model, "s")
	mPress(h.Model, KeyBackspace, 0)
	if r := h.Screen().List; r[0][0].Role == RoleSelected || r[1][0].Role == RoleSelected {
		t.Errorf("highlight after edit: %+v", r)
	}
}

func TestArgPopupNavigateAndInsert(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load ")
	mPress(h.Model, KeyUp, 0) // brings the highlight in at the last row
	if h.Screen().List[1][0].Role != RoleSelected {
		t.Fatalf("up did not start at the end: %+v", h.Screen().List)
	}
	mPress(h.Model, KeyDown, 0) // wraps to the first
	if h.Screen().List[0][0].Role != RoleSelected {
		t.Fatalf("down did not wrap: %+v", h.Screen().List)
	}
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load standard " {
		t.Fatalf("tab inserted %q", got)
	}
	// The popup refreshed for the next argument: still open, all rows again,
	// nothing highlighted.
	if !h.Busy() || len(h.Screen().List) != 2 || h.Screen().List[0][0].Role == RoleSelected {
		t.Errorf("popup after insert: busy %v rows %q", h.Busy(), menuRowsText(h.Model))
	}
	if len(h.load) != 0 || len(logEntries(h.Model)) != 0 {
		t.Error("insert submitted the line")
	}

	// Enter inserts a partial word's candidate, replacing the word.
	h.Editor.Reset()
	mType(h.Model, "/load st")
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load standard " || len(h.load) != 0 {
		t.Errorf("enter inserted %q (ran %d)", got, len(h.load))
	}
	// An empty word takes the candidate the arrows moved onto.
	h.Editor.Reset()
	mType(h.Model, "/go ")
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/go fast " {
		t.Errorf("enter inserted %q", got)
	}
	// Having no candidates for the next word, the popup shows the help row.
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != argEmpty {
		t.Errorf("after the last argument: %q", got)
	}
}

func TestArgPopupInsertKeepsTail(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load st more")
	for i := 0; i < len(" more"); i++ {
		mPress(h.Model, KeyLeft, 0)
	}
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != "standard  regular" {
		t.Fatalf("rows with the cursor mid-line: %q", got)
	}
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load standard more" {
		t.Errorf("tab mid-line = %q", got)
	}
}

func TestArgPopupExactWordSubmits(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load nightly")
	mPress(h.Model, KeyEnter, 0)
	if len(h.load) != 1 || h.load[0].Arg(0) != "nightly" || len(h.load[0].Args) != 1 {
		t.Fatalf("load = %+v", h.load)
	}
	if h.Editor.Value() != "" || h.Busy() {
		t.Errorf("after submit: %q busy %v", h.Editor.Value(), h.Busy())
	}
	if got := h.History.Entries(); len(got) != 1 || got[0] != "/load nightly" {
		t.Errorf("history %q", got)
	}
	// Tab on the exact word still inserts (with its space).
	mType(h.Model, "/load nightly")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load nightly " {
		t.Errorf("tab on the exact word = %q", got)
	}
	// Only the whole word counts: a different case is a partial word.
	h.Editor.Reset()
	mType(h.Model, "/load NIGHTLY")
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load nightly " || len(h.load) != 1 {
		t.Errorf("enter on NIGHTLY = %q", got)
	}
}

func TestArgPopupNoCandidates(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/tool ")
	s := h.Screen()
	if got := s.ListTitle.Text(); got != "/tool · do a thing" {
		t.Errorf("title %q", got)
	}
	if len(s.List) != 1 || s.List[0].Text() != "Does the thing." || s.List[0][0].Role != RoleMuted {
		t.Errorf("rows %+v", s.List)
	}
	// Tab does nothing; the popup stays.
	mPress(h.Model, KeyTab, 0)
	if h.Editor.Value() != "/tool " || !h.Busy() {
		t.Errorf("tab: %q busy %v", h.Editor.Value(), h.Busy())
	}
	// With nothing to move over, up and down walk the history.
	if err := h.History.Add("/tool earlier"); err != nil {
		t.Fatal(err)
	}
	mPress(h.Model, KeyUp, 0)
	if h.Editor.Value() != "/tool earlier" {
		t.Errorf("up: %q", h.Editor.Value())
	}
	mPress(h.Model, KeyDown, 0)
	if h.Editor.Value() != "/tool " {
		t.Errorf("down: %q", h.Editor.Value())
	}
	mPress(h.Model, KeyEnd, 0)
	if !h.Busy() {
		t.Error("popup closed by the history walk")
	}
	// Enter submits.
	mType(h.Model, "x")
	mPress(h.Model, KeyEnter, 0)
	if got := h.History.Entries(); len(got) != 2 || got[1] != "/tool x" || h.Editor.Value() != "" || h.Busy() {
		t.Errorf("enter: history %q value %q busy %v", got, h.Editor.Value(), h.Busy())
	}

	// No help text: a placeholder row; the title is the bare name.
	mType(h.Model, "/bare ")
	s = h.Screen()
	if s.ListTitle.Text() != "/bare" || len(s.List) != 1 || s.List[0].Text() != argEmpty {
		t.Errorf("bare: title %q rows %q", s.ListTitle.Text(), menuRowsText(h.Model))
	}
	mPress(h.Model, KeyEnter, 0)
	if got := h.History.Entries(); got[len(got)-1] != "/bare" || h.Busy() {
		t.Errorf("enter on /bare: history %q", got)
	}
}

func TestArgPopupDismiss(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load ")
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() || h.Screen().List != nil || h.Screen().ListTitle != nil {
		t.Fatal("esc did not close the popup")
	}
	if h.Editor.Value() != "/load " {
		t.Errorf("esc changed the line: %q", h.Editor.Value())
	}
	// Stays closed while the arguments are edited.
	mType(h.Model, "st")
	mPress(h.Model, KeyBackspace, 0)
	mType(h.Model, " x")
	if h.Busy() {
		t.Error("popup reopened while editing the arguments")
	}
	// Changing the command word reopens it for the new command.
	h.Editor.SetValue("/go ")
	mType(h.Model, "f")
	if !h.Busy() {
		t.Error("popup still dismissed for a different command")
	}
	mPress(h.Model, KeyEsc, 0)
	// Clearing the line reopens too.
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	mPress(h.Model, KeyBackspace, 0)
	if h.Editor.Value() != "" {
		t.Fatalf("value %q", h.Editor.Value())
	}
	mType(h.Model, "/go ")
	if !h.Busy() {
		t.Error("popup still dismissed after the line was cleared")
	}
	// A second esc, with nothing open, is the host's.
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() {
		t.Fatal("esc did not close the popup")
	}
}

func TestArgPopupCursorInCommandWord(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load ")
	mPress(h.Model, KeyLeft, 0) // before the space: still the command word's end
	mPress(h.Model, KeyLeft, 0)
	if h.Busy() {
		t.Error("popup open with the cursor in the command word")
	}
	mPress(h.Model, KeyEnd, 0)
	if !h.Busy() || !h.menu.args {
		t.Error("popup did not reopen with the cursor back in the arguments")
	}
	// A dismissal survives a visit to the command word.
	mPress(h.Model, KeyEsc, 0)
	mPress(h.Model, KeyHome, 0)
	mPress(h.Model, KeyEnd, 0)
	if h.Busy() {
		t.Error("dismissed popup reopened after moving the cursor")
	}
}

func TestArgPopupLeavesHistoryAlone(t *testing.T) {
	h := argHarness(t)
	mSubmit(h.Model, "/load nightly")
	mPress(h.Model, KeyUp, 0)
	if h.Editor.Value() != "/load nightly" || h.Busy() {
		t.Errorf("recalled %q, busy %v", h.Editor.Value(), h.Busy())
	}
	// Editing the recalled line opens it.
	mPress(h.Model, KeyBackspace, 0)
	if !h.Busy() || !h.menu.args {
		t.Error("popup did not open on an edit of a recalled line")
	}
}

func TestArgPopupReverseSearch(t *testing.T) {
	h := argHarness(t)
	if err := h.History.Add("/load nightly"); err != nil {
		t.Fatal(err)
	}
	mType(h.Model, "/load ")
	mCtrl(h.Model, 'r')
	if s := h.Screen(); s.ListTitle != nil || s.List != nil || !h.Busy() {
		t.Errorf("popup drawn during a search: %+v", s)
	}
	mPress(h.Model, KeyEsc, 0)
	if h.Busy() {
		t.Error("busy after the search ended")
	}
}

func TestArgPopupSubmitClosesIt(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load ")
	mType(h.Model, "n")
	mPress(h.Model, KeyEnter, 0) // inserts "nightly "
	if got := h.Editor.Value(); got != "/load nightly " {
		t.Fatalf("value %q", got)
	}
	mPress(h.Model, KeyEnter, 0) // an empty word: runs the line
	if h.Busy() || h.menu.open || h.Editor.Value() != "" || len(h.load) != 1 {
		t.Errorf("after the line was submitted: busy %v value %q ran %d", h.Busy(), h.Editor.Value(), len(h.load))
	}
}

// argPopupLayoutHarness has the argument popup open over a log.
func argPopupLayoutHarness(t *testing.T, line string) *modelHarness {
	t.Helper()
	h := argHarness(t)
	for i := 0; i < 30; i++ {
		h.Log.Add(KindOutput, "log "+strings.Repeat("x", i%7))
	}
	mType(h.Model, line)
	if h.Screen().ListTitle == nil {
		t.Fatalf("popup not open for %q", line)
	}
	return h
}

func TestArgPopupLayout(t *testing.T) {
	h := argPopupLayoutHarness(t, "/load ")
	got := Layout(h.Screen(), 60, 10)
	if got[9].Text() != "> /load  " && !strings.HasPrefix(got[9].Text(), "> /load ") {
		t.Fatalf("prompt row %q", got[9].Text())
	}
	if !strings.HasPrefix(got[8].Text(), "standard") || !strings.HasPrefix(got[7].Text(), "nightly") {
		t.Errorf("rows %q", got)
	}
	title := got[6]
	if strings.TrimRight(title.Text(), " ") != "/load · load a document" || ansi.StringWidth(title.Text()) != 60 || title[0].Role != RoleAccent {
		t.Errorf("title row %q role %v", title.Text(), title[0].Role)
	}
	if got[5].Text() != strings.TrimRight(got[5].Text(), " ") || !strings.HasPrefix(got[5].Text(), "log") {
		t.Errorf("log above the popup: %q", got[5].Text())
	}

	// The no-candidates popup is a title and a muted row.
	h = argPopupLayoutHarness(t, "/tool ")
	got = Layout(h.Screen(), 60, 10)
	if !strings.HasPrefix(got[8].Text(), "Does the thing.") || got[8][0].Role != RoleMuted || !strings.HasPrefix(got[7].Text(), "/tool") {
		t.Errorf("rows %q", got)
	}
}

func TestRenderTermArgPopupHeight(t *testing.T) {
	for _, line := range []string{"/load ", "/load s", "/tool ", "/bare ", "/go "} {
		h := argPopupLayoutHarness(t, line)
		for _, scrolled := range []bool{false, true} {
			if scrolled {
				h.Log.Scroll(Key{Code: KeyPgUp}, 5)
			}
			for height := 1; height <= 16; height++ {
				for _, w := range []int{1, 2, 7, 24, 80} {
					got := rows(RenderTerm(h.Screen(), w, height, DefaultTermTheme()))
					if len(got) != height {
						t.Fatalf("%q h=%d w=%d: %d lines", line, height, w, len(got))
					}
					for i, r := range got {
						if cw := ansi.StringWidth(r); cw > w {
							t.Errorf("%q h=%d w=%d row %d: width %d: %q", line, height, w, i, cw, r)
						}
					}
				}
			}
		}
	}
}

func TestArgPopupManyCandidatesWindow(t *testing.T) {
	h := argHarness(t)
	var cands []Candidate
	for i := 0; i < 20; i++ {
		cands = append(cands, Candidate{Text: "v" + strings.Repeat("a", i), Note: "n"})
	}
	if err := h.Registry.Register(Command{
		Name: "many", Summary: "many values", Run: func(*Ctx, Invocation) error { return nil },
		Complete: func([]string, string) []Candidate { return cands },
	}); err != nil {
		t.Fatal(err)
	}
	mType(h.Model, "/many ")
	if got := len(h.Screen().List); got != menuItems {
		t.Fatalf("rows = %d, want %d", got, menuItems)
	}
	for i := 0; i < 16; i++ { // the first brings the highlight in at row 0
		mPress(h.Model, KeyDown, 0)
	}
	rows := h.Screen().List
	if rows[len(rows)-1][0].Role != RoleSelected || rows[len(rows)-1][0].Text != cands[15].Text {
		t.Errorf("window after 15 downs: %q", menuRowsText(h.Model))
	}
}

// submitted is the history of h's lines.
func submitted(h *modelHarness) []string { return h.History.Entries() }

func TestArgPopupExamplesDoNotHijackEnter(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/size ")
	rows := h.Screen().List
	// Only examples: drawn muted, nothing highlighted.
	if len(rows) != 2 || rows[0][0].Role != RoleMuted || rows[1][0].Role != RoleMuted {
		t.Fatalf("rows %+v", rows)
	}
	// "4" starts the 40% example, but enter runs the line as typed.
	mType(h.Model, "4")
	if rows := h.Screen().List; len(rows) != 1 || rows[0][0].Role != RoleMuted {
		t.Fatalf("rows for 4: %+v", rows)
	}
	mType(h.Model, "0")
	mPress(h.Model, KeyEnter, 0)
	if got := submitted(h); len(got) != 1 || got[0] != "/size 40" || h.Editor.Value() != "" {
		t.Errorf("enter on 40: history %q value %q", got, h.Editor.Value())
	}
	// Enter on an empty word runs the line too.
	mType(h.Model, "/size ")
	mPress(h.Model, KeyEnter, 0)
	if got := submitted(h); got[len(got)-1] != "/size" {
		t.Errorf("enter on an empty word: %q", got)
	}
}

func TestArgPopupExampleReachedByArrows(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/size ")
	mPress(h.Model, KeyDown, 0)
	rows := h.Screen().List
	if rows[0][0].Role != RoleSelected || rows[1][0].Role != RoleMuted {
		t.Fatalf("down: %+v", rows)
	}
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/size 10 " || len(submitted(h)) != 0 {
		t.Errorf("enter on a navigated example = %q", got)
	}
	// Up from nowhere starts at the end.
	h.Editor.Reset()
	mType(h.Model, "/size ")
	mPress(h.Model, KeyUp, 0)
	if h.Screen().List[1][0].Role != RoleSelected {
		t.Errorf("up: %+v", h.Screen().List)
	}
	// Tab inserts the first example when nothing is highlighted.
	h.Editor.Reset()
	mType(h.Model, "/size ")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/size 40% " {
		t.Errorf("tab = %q", got)
	}
}

func TestArgPopupRealCandidateBeatsExamples(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/when ")
	rows := h.Screen().List
	if rows[0][0].Role == RoleSelected || rows[1][0].Role != RoleMuted {
		t.Fatalf("rows %+v", rows)
	}
	mType(h.Model, "1")
	mPress(h.Model, KeyEnter, 0) // only the example matches: runs "1"
	if got := submitted(h); len(got) != 1 || got[0] != "/when 1" {
		t.Errorf("history %q", got)
	}
	mType(h.Model, "/when n")
	if h.Screen().List[0][0].Role != RoleSelected {
		t.Errorf("the real word is not highlighted: %+v", h.Screen().List)
	}
	mPress(h.Model, KeyEnter, 0) // the real word is highlighted: inserted
	if got := h.Editor.Value(); got != "/when now " {
		t.Errorf("enter = %q", got)
	}
}

func TestArgPopupNoArguments(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/stop ")
	s := h.Screen()
	if got := s.ListTitle.Text(); got != "/stop · halt" || len(s.List) != 1 || s.List[0].Text() != argNone || s.List[0][0].Role != RoleMuted {
		t.Errorf("title %q rows %q", got, menuRowsText(h.Model))
	}
	mPress(h.Model, KeyEnter, 0)
	if got := submitted(h); len(got) != 1 || got[0] != "/stop" {
		t.Errorf("history %q", got)
	}
	// A command that takes values keeps its help row, and so does one with
	// no usage to judge by.
	mType(h.Model, "/help ")
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != argEmpty {
		t.Errorf("/help rows %q", got)
	}
	h.Editor.Reset()
	mType(h.Model, "/clear ")
	if got := menuRowsText(h.Model); len(got) != 1 || got[0] != argNone {
		t.Errorf("/clear rows %q", got)
	}
}

// TestArgPopupEmptyWordEnterRunsLine: with nothing typed for the argument,
// enter runs the line, so a status query never changes anything by accident;
// tab and the arrows still reach the candidates.
func TestArgPopupEmptyWordEnterRunsLine(t *testing.T) {
	h := argHarness(t)
	mType(h.Model, "/load ")
	if r := h.Screen().List; r[0][0].Role == RoleSelected {
		t.Fatalf("a candidate is highlighted for an empty word: %+v", r)
	}
	mPress(h.Model, KeyEnter, 0)
	if len(h.load) != 1 || len(h.load[0].Args) != 0 || h.Editor.Value() != "" {
		t.Errorf("enter on an empty word: ran %+v, line %q", h.load, h.Editor.Value())
	}
	mType(h.Model, "/load ")
	mPress(h.Model, KeyTab, 0)
	if got := h.Editor.Value(); got != "/load nightly " || len(h.load) != 1 {
		t.Errorf("tab = %q", got)
	}
	h.Editor.Reset()
	mType(h.Model, "/load ")
	mPress(h.Model, KeyDown, 0)
	mPress(h.Model, KeyEnter, 0)
	if got := h.Editor.Value(); got != "/load nightly " || len(h.load) != 1 {
		t.Errorf("down, enter = %q", got)
	}
}

// A word typed in full is taken as typed, whatever is listed before it.
func TestArgPopupExactWordBeatsLongerCandidate(t *testing.T) {
	for _, example := range []bool{false, true} {
		h := newHarness(t, Options{Slash: true})
		var got []string
		_ = h.Registry.Register(Command{
			Name: "net",
			Complete: func([]string, string) []Candidate {
				return []Candidate{{Text: "offline"}, {Text: "off", Example: example}}
			},
			Run: func(_ *Ctx, inv Invocation) error { got = inv.Args; return nil },
		})
		mSubmit(h.Model, "/net off")
		if len(got) != 1 || got[0] != "off" {
			t.Errorf("example=%v: ran with %q, line %q", example, got, h.Editor.Value())
		}
	}
}
