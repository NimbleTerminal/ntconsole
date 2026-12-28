// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"io"
	"strings"
	"time"

	"nimbleterminal.dev/ntconsole/internal/cells"
)

// listRows is the most rows the completion list shows.
const listRows = 6

// defaultPageSize is the pager step until the host sets Model.PageSize.
const defaultPageSize = 10

// Options configures [New].
type Options struct {
	// Prompt is drawn before the input, such as "> ".
	Prompt string
	// Slash makes commands slash commands: a line starting with "/" is
	// dispatched (without the slash) and any other line goes to OnText.
	// With Slash off every line is dispatched.
	Slash bool
	// HistoryMax caps the history entries; zero or less means no cap.
	HistoryMax int
	// LogMax caps the scrollback entries; zero or less means 1000.
	LogMax int
	// Store persists history. Nil means an in-memory store.
	Store Store
	// Reserved are the host's own shortcuts. [Model.Update] reports them
	// unhandled, even when disabled, so they never reach the prompt.
	Reserved Actions
	// Host is passed to commands as Ctx.Host.
	Host any
	// RemoteMark starts the echo of every line [Model.Run] runs, and every
	// row it wraps onto; empty means "⇢ ". A typed line's echo never shows
	// it: in the echo (not in the line run) its occurrences become "?".
	RemoteMark string
	// Now is the clock for questions (see [Model.Ask]); nil means time.Now. It
	// is there so that a program can test what it asks without waiting.
	Now func() time.Time
}

// defaultRemoteMark is Options.RemoteMark's default.
const defaultRemoteMark = "⇢ "

// Model is the console: an [Editor] over a [History], a [Registry] of
// commands, a scrollback [Log] and a completion [List], wired to keys.
// A host feeds it [Key]s with [Model.Update] and draws [Model.Screen] with a
// renderer. Update, Screen and the exported fields are for one goroutine (the
// UI's); only the [Log] and the writers from [Model.Ctx] are safe from others.
type Model struct {
	Editor   *Editor
	History  *History
	Registry *Registry
	Log      *Log
	List     *List

	// OnText receives lines that are not commands (Slash on, no leading
	// slash). It may be nil.
	OnText func(ctx *Ctx, text string)

	// PageSize is how many entries pgup and pgdown scroll while the Model
	// does not know its size; zero means 10. A host that calls
	// [Model.SetSize] has no use for it.
	PageSize int

	viewW, viewH int // the cells inside the frame, from SetSize; 0 until known

	opts Options
	ctx  *Ctx
	out  *logWriter
	errw *logWriter

	storeErrs map[string]bool // distinct history-store errors already logged

	menu menuState

	listOpen  bool
	listStart int  // byte offset in the line where the completed word begins
	tabArmed  bool // the previous key was a tab that offered nothing more

	recalled string // the line the last up or down put in the editor

	searching   bool
	searchQuery string
	searchIdx   int // history index of the current match
	searchMatch string
	searchFound bool

	sel        selection // the mouse selection over the log
	copyText   string    // text waiting for TakeCopy
	copyWanted bool

	questions []*asked    // the one that shows, then those waiting behind it
	shown     *asked      // the question in the last frame, nil for none
	askWake   *time.Timer // wakes the program when the question's askSettle is over
	heldKey   rune        // the code of the key that ended the last question
	holding   bool        // that key may be held down still
}

// New returns a Model. The returned error is only a history load error: the
// Model is still usable, and the error is also in the log as a KindError
// line.
func New(opts Options) (*Model, error) {
	store := opts.Store
	if store == nil {
		store = NewMemoryStore()
	}
	m := &Model{
		Editor:    NewEditor(),
		Registry:  NewRegistry(),
		Log:       NewLog(opts.LogMax),
		List:      &List{Height: listRows},
		opts:      opts,
		storeErrs: map[string]bool{},
	}
	m.Editor.Prompt = opts.Prompt
	m.Registry.OnClear = func() {
		m.Log.Clear()
		m.ClearSelection()
	}
	m.out = m.Log.Writer(KindOutput).(*logWriter)
	m.errw = m.Log.Writer(KindError).(*logWriter)
	m.ctx = &Ctx{Out: m.out, Err: m.errw, Host: opts.Host, copyFn: m.requestCopy, askFn: m.Ask}
	m.ctx.goFn = func(fn func(io.Writer)) {
		w := m.Log.Writer(KindOutput).(*logWriter)
		go func() {
			defer w.flush()
			fn(w)
		}()
	}
	var err error
	m.History, err = NewHistory(opts.HistoryMax, store)
	if err != nil {
		m.Log.Add(KindError, "history: "+err.Error())
	}
	return m, err
}

// Slash reports whether the console is in slash mode (Options.Slash).
func (m *Model) Slash() bool { return m.opts.Slash }

// Ctx returns the context commands run with: Out and Err write to the log
// (as output and as errors), Host is Options.Host, and Go runs its function
// on a goroutine with its own log writer. Every call returns the same value.
func (m *Model) Ctx() *Ctx { return m.ctx }

// Busy reports whether a question shows, the completion list or the slash menu
// (or its argument popup) is open, a reverse search is active, or text is
// selected. A host can use it to let esc finish those before its own use of esc.
func (m *Model) Busy() bool {
	return m.asking() != nil || m.listOpen || m.menu.open || m.searching || m.HasSelection()
}

func (m *Model) pageSize() int {
	if m.PageSize > 0 {
		return m.PageSize
	}
	return defaultPageSize
}

// Update applies one key and reports whether the console used it. A false
// result means the host should handle the key: a reserved shortcut, an
// unbound key, or ctrl+c on an empty line with no text selected. While a
// question shows (see [Model.Ask]) only a reserved shortcut is returned. The key
// that ended it does nothing more, and is not returned, until it is pressed
// anew: see Repeat in [Key].
func (m *Model) Update(k Key) (handled bool) {
	held := m.stillHeld(k)
	if _, ok := m.opts.Reserved.Match(k); ok {
		return false
	}
	if held {
		m.questionKey(k) // it still starts the wait of a question that shows now
		return true
	}
	if !k.Paste && k.Mod == 0 && k.Code == KeyEsc && m.HasSelection() {
		m.ClearSelection() // esc drops a selection before anything else
		return true
	}
	if !k.Paste && k.Mod == ModCtrl && k.Code == 'c' && m.HasSelection() {
		// Copy, as the key does elsewhere: left to the host it would quit.
		if text, ok := m.Selection(); ok {
			m.requestCopy(text)
		}
		m.ClearSelection()
		return true
	}
	if m.questionKey(k) {
		return true
	}
	isTab := k.Mod == 0 && k.Code == KeyTab && !k.Paste
	if !isTab {
		m.tabArmed = false
	}
	if m.searching && m.searchKey(k) {
		return true
	}
	if m.menu.open && m.menuKey(k) {
		return true
	}
	if m.listOpen && m.listKey(k) {
		return true
	}
	if m.scrollKeys(k) {
		return true
	}
	if !k.Paste && k.Mod == 0 {
		switch k.Code {
		case KeyUp, KeyDown:
			m.recall(k.Code == KeyUp)
			return true
		case KeyTab:
			m.complete()
			return true
		}
	}
	if !k.Paste && k.Mod == ModCtrl && k.Code == 'r' {
		m.searching, m.searchQuery = true, ""
		m.searchFound, m.searchMatch, m.searchIdx = false, "", len(m.History.Entries())
		m.syncMenu(false)
		return true
	}
	ev := m.Editor.Update(k)
	if ev.Kind != EventSubmit {
		m.syncMenu(true)
	}
	switch ev.Kind {
	case EventDeclined:
		return false
	case EventSubmit:
		m.submit(ev.Text)
	}
	return true
}

// recall handles up and down: it walks the history. A line cleared or edited
// since the last step has left the walk, and is a new draft.
func (m *Model) recall(older bool) {
	if m.Editor.Value() != m.recalled {
		m.History.ResetNav()
	}
	if older {
		s, _ := m.History.Prev(m.Editor.Value())
		m.Editor.SetValue(s)
	} else if s, ok := m.History.Next(); ok {
		m.Editor.SetValue(s)
	}
	m.recalled = m.Editor.Value()
	m.syncMenu(false)
}

// submit runs one entered line and clears the prompt for the next. A view
// scrolled back returns to the newest entries, where the output goes.
func (m *Model) submit(text string) {
	m.Log.follow()
	echo := text
	if mark := strings.TrimSpace(m.remoteMark()); mark != "" {
		echo = strings.ReplaceAll(echo, mark, "?")
	}
	m.Log.Add(KindEcho, "> "+echo)
	if err := m.History.Add(text); err != nil {
		if msg := "history: " + err.Error(); !m.storeErrs[msg] {
			m.storeErrs[msg] = true
			m.Log.Add(KindError, msg)
		}
	}
	m.run(text)
	m.Editor.Reset()
	m.listOpen, m.tabArmed = false, false
	m.syncMenu(false)
}

// Run runs text, a line that came from elsewhere (a script, a remote
// control), as an entered line is run: dispatched as a command or given to
// OnText, its output flushed to the log. Its echo is a KindRemote line that
// starts, as does every row it wraps onto, with Options.RemoteMark, and it
// is not added to the history. It leaves the line being edited, and any
// list or menu open over it, as they are. Run belongs to the UI goroutine,
// as Update does. While the line runs, [Ctx.Remote] is true.
//
// While a question shows, Run still runs lines. One can ask a question too, but
// none can answer one. A program that would refuse them checks [Model.Asking]
// first.
func (m *Model) Run(text string) {
	m.Log.AddMarked(KindRemote, m.remoteMark(), text)
	// Put back what was there: a typed command may run a remote line.
	defer func(was bool) { m.ctx.remote = was }(m.ctx.remote)
	m.ctx.remote = true
	m.run(text)
}

func (m *Model) remoteMark() string {
	if m.opts.RemoteMark != "" {
		return m.opts.RemoteMark
	}
	return defaultRemoteMark
}

// run runs one line.
func (m *Model) run(text string) {
	var err error
	switch {
	case m.opts.Slash && !strings.HasPrefix(text, "/"):
		if m.OnText != nil && strings.TrimSpace(text) != "" {
			m.OnText(m.ctx, text)
		}
	default:
		line := text
		if m.opts.Slash {
			line = text[1:]
		}
		err = m.Registry.Dispatch(m.ctx, line)
	}
	m.finish(err)
}

// finish logs the error of the program's code that has run, if any, and the
// output that it did not end with a newline.
func (m *Model) finish(err error) {
	if err != nil {
		m.Log.Add(KindError, m.errorText(err))
	}
	m.out.flush()
	m.errw.flush()
}

// errorText is how a dispatch error is logged: as is, except that in slash
// mode an unknown command's hint is "try /help".
func (m *Model) errorText(err error) string {
	if u, ok := err.(*unknownCommandError); ok && m.opts.Slash {
		return u.hint("/")
	}
	return err.Error()
}

// textCursor returns the cursor's byte offset in the editor's text.
func (m *Model) textCursor() int {
	_, cb := m.Editor.Line()
	return cb - len(m.Editor.Prompt)
}

// replaceWord replaces the editor's text from byte offset start to the
// cursor with text, followed by a space when space is set, and puts the
// cursor after it. Text after the cursor is kept.
func (m *Model) replaceWord(start int, text string, space bool) {
	v := m.Editor.Value()
	cur := min(max(m.textCursor(), start), len(v))
	tail := v[cur:]
	if space {
		text += " "
		tail = strings.TrimPrefix(tail, " ")
	}
	head := v[:start] + text
	m.Editor.SetValue(head + tail)
	m.Editor.SetCursor(len(splitGraphemes(head)))
}

// complete handles tab: one candidate is inserted with a space, several
// extend the word to their common prefix when that adds text, and a second
// tab that has nothing to add opens the list.
func (m *Model) complete() {
	v := m.Editor.Value()
	cur := m.textCursor()
	off := 0
	if m.opts.Slash {
		if !strings.HasPrefix(v, "/") || cur < 1 {
			return
		}
		off = 1
	}
	start, cands := m.Registry.Complete(v[off:], cur-off)
	start += off
	switch len(cands) {
	case 0:
	case 1:
		m.replaceWord(start, cands[0].Text, true)
	default:
		// The common prefix is case-sensitive while matching is not, so it
		// can be shorter than the typed word. Only ever add text.
		if cp := CommonPrefix(cands); len(cp) > cur-start {
			m.replaceWord(start, cp, false)
			m.tabArmed = true
		} else if m.tabArmed {
			*m.List = List{Items: cands, Height: listRows}
			m.listOpen, m.listStart, m.tabArmed = true, start, false
		} else {
			m.tabArmed = true
		}
	}
}

// listKey handles a key while the list is open and reports whether it was
// used. Other keys close the list and are processed as usual.
func (m *Model) listKey(k Key) bool {
	if !k.Paste && k.Mod == 0 {
		switch k.Code {
		case KeyUp:
			m.List.Move(-1)
			return true
		case KeyDown:
			m.List.Move(1)
			return true
		case KeyTab, KeyEnter:
			if c, ok := m.List.Current(); ok {
				m.replaceWord(m.listStart, c.Text, false)
			}
			m.listOpen = false
			return true
		case KeyEsc:
			m.listOpen = false
			return true
		}
	}
	m.listOpen = false
	return false
}

// searchKey handles a key in reverse-search mode and reports whether it was
// used. A key that is not part of the search accepts the match and then
// goes on to be processed normally.
func (m *Model) searchKey(k Key) bool {
	switch {
	case k.Paste:
		m.searchQuery += cells.OneLine(k.Text)
		m.searchFrom(len(m.History.Entries()))
		return true
	case k.Mod == ModCtrl && k.Code == 'r':
		m.searchFrom(m.searchIdx)
		return true
	case k.Mod == 0 && k.Code == KeyEsc, k.Mod == ModCtrl && (k.Code == 'c' || k.Code == 'g'):
		m.searching = false
		return true
	case k.Mod == 0 && k.Code == KeyEnter:
		m.acceptSearch()
		return true
	case k.Mod == 0 && k.Code == KeyBackspace:
		if gs := splitGraphemes(m.searchQuery); len(gs) > 0 {
			m.searchQuery = strings.Join(gs[:len(gs)-1], "")
		}
		m.searchFrom(len(m.History.Entries()))
		return true
	}
	if s := printable(k); s != "" {
		m.searchQuery += cells.OneLine(s)
		m.searchFrom(len(m.History.Entries()))
		return true
	}
	m.acceptSearch()
	return false
}

// searchFrom looks for the newest match older than history index from. When
// there is none the current match stays, unless the query itself changed
// and matches nothing.
func (m *Model) searchFrom(from int) {
	entry, idx, ok := m.History.Search(m.searchQuery, from)
	if ok {
		m.searchMatch, m.searchIdx, m.searchFound = entry, idx, true
		return
	}
	if from >= len(m.History.Entries()) {
		m.searchMatch, m.searchIdx, m.searchFound = "", len(m.History.Entries()), false
	}
}

// acceptSearch ends the search, putting the match in the editor.
func (m *Model) acceptSearch() {
	if m.searchFound {
		m.Editor.SetValue(m.searchMatch)
	}
	m.searching = false
	m.syncMenu(false)
}

// Screen is what a renderer draws: semantic lines with no wrapping and no
// styling. Log holds every visible log entry, oldest first, and Following is
// false while the view is scrolled back. List holds the completion rows, nil
// when it is closed. While the slash menu or its argument popup is open List
// holds its rows (one muted row when there is nothing to list) and ListTitle
// its title line; ListTitle is nil otherwise. Question holds the lines of the
// question being asked, unwrapped, nil for none; while it is set they are drawn
// above the prompt, and List and ListTitle are not.
//
// A renderer that draws Question itself must keep a line of it, which the
// program may have taken from anyone, from looking like a question of its own.
// Of all the rows of a question, only the first row of the first line may start at
// the left edge. Layout starts a continued row of the first line with two
// spaces, and every row of the other lines, empty ones too, with "│ " in
// RoleMuted. It wraps each row to the width the mark leaves, and marks none
// where a row has fewer than 8 cells. It also wraps them so that they fit
// whether a terminal counts cells by graphemes or by wcwidth.
//
// Cursor is a byte offset into Prompt.Text().
// The mouse selection's part of the log lines is in RoleSelection.
type Screen struct {
	Log       []Line
	Following bool
	List      []Line
	ListTitle Line
	Question  []Line // the question being asked, drawn above the prompt in place of a list; nil for none
	Prompt    Line
	Cursor    int

	logIDs   []int // the log's id of each line of Log (see Log.textAt), for Model.Mouse
	logMarks []int // the bytes at the start of each line of Log drawn on every wrapped row
	lastRows int   // the rows of Log's last line to draw, for a view scrolled back into it; 0 for all

	questionTop  int      // the rows of the question scrolled off at the top
	questionKept *wrapped // the rows of the question, if the Model has them
}

// logMark is the bytes at the start of s.Log[i] drawn again on each row it
// wraps onto: 0 for none, or for a Screen the Model did not make.
func (s Screen) logMark(i int) int {
	if i < len(s.logMarks) {
		return s.logMarks[i]
	}
	return 0
}

// popup sets what is open above the prompt in s: the question that shows, which
// it returns, or else the rows of the completion list or slash popup. It does
// not count as showing the question.
func (m *Model) popup(s *Screen) *asked {
	if q := m.asking(); q != nil {
		s.Question, s.questionTop = q.screenLines(), q.top
		if m.sized() {
			s.questionKept = m.wrap(q)
		}
		return q
	}
	if m.listOpen {
		s.List = m.List.Lines()
	}
	if m.menu.open && !m.searching {
		s.ListTitle, s.List = m.menuLines()
	}
	return nil
}

// Screen returns the console's current state for a renderer. In reverse
// search the prompt is "(search) query: match". While a question shows it is the
// answers' keys. Returning a question counts as showing it to the player, so do
// not call Screen or PromptScreen while the console is hidden.
func (m *Model) Screen() Screen {
	s := m.PromptScreen()
	m.fitScroll(s)
	v := m.Log.view()
	s.Log, s.Following, s.logIDs, s.logMarks, s.lastRows = v.lines, v.following, v.ids, v.marks, v.lastRows
	m.markSelection(&s)
	return s
}

// PromptScreen is [Model.Screen] without the log: the prompt, and the list,
// menu or question open over it. Its Log is nil and it is Following. It is for
// a host that draws something else in the log's place, by setting Log and
// Following, and it does not go through the log, which Screen does.
func (m *Model) PromptScreen() Screen {
	s := Screen{Following: true}
	if m.shown = m.popup(&s); m.shown != nil {
		s.Prompt = m.questionPrompt(m.shown)
		s.Cursor = len(s.Prompt.Text())
		return s
	}
	if m.searching {
		const label = "(search) "
		s.Prompt = Line{{Text: label, Role: RolePrompt}}
		if m.searchQuery != "" {
			s.Prompt = append(s.Prompt, Span{Text: m.searchQuery, Role: RoleNormal})
		}
		s.Prompt = append(s.Prompt, Span{Text: ": ", Role: RolePrompt})
		if m.searchMatch != "" {
			s.Prompt = append(s.Prompt, Span{Text: m.searchMatch, Role: RoleAccent})
		}
		s.Cursor = len(label) + len(m.searchQuery)
		return s
	}
	s.Prompt, s.Cursor = m.Editor.Line()
	return s
}
