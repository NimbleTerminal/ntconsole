// Copyright (c) 2026 Neomantra Corp.

// Package blocks is a console whose output is made of blocks: each has a
// title, a state and some text, and opens and closes with a click or a key.
//
// A [Console] is used as an [ntconsole.Model] is. What commands print shows as
// plain text, and a program adds a block to [Console.Feed] for anything that
// deserves a title:
//
//	b := con.Feed.Add(blocks.Info{Title: "compile maps", State: blocks.Running})
//	fmt.Fprintln(b, "hall-3.txt: ok")
//	b.Update(func(i *blocks.Info) { i.State, i.Note = blocks.Done, "2.1 s" })
package blocks

import (
	"unicode"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/internal/cells"
)

// KeyMap is the keys that can be changed. New fills it in.
type KeyMap struct {
	// Browse starts browsing the blocks: "alt+up", and "ctrl+o" for terminals
	// that do not send alt.
	Browse ntconsole.Binding
	// Detail goes to the next level of detail: "ctrl+t".
	Detail ntconsole.Binding
}

// Console is an [ntconsole.Model] that shows blocks in place of its log. It has
// the Model's methods, and those it has of its own mean the same. Like a Model
// it is for one goroutine; its Feed, its Log and the writers from its Ctx are
// safe from others.
type Console struct {
	*ntconsole.Model
	Feed *Feed
	Keys KeyMap

	// CopyOnRelease makes the end of a drag copy the selection, as the plain
	// console does. New sets it. Without it, ctrl+c copies.
	CopyOnRelease bool

	reserved ntconsole.Actions
	detail   Detail
	w, h     int // the cells inside the frame, from SetSize; 0 until known
	cache    rowCache
	pos      position // where the view is scrolled to
	sel      selection
	mark     mark

	frames [4]*drawn // the last Screens returned, the newest at frame
	frame  int

	passing bool // the Model has a key, and may run a command
	asked   bool // a question showed as it was given it
	entered bool // it runs a line, or a question's Done
	echoes  int  // Feed.echoes when the Model was given the key

	// The code of the key that ended the last question, and whether it may be
	// held down still. The Model knows it too, but gets only some of the keys.
	heldKey rune
	holding bool
}

// drawn is a Screen that was returned: rows[i] is what s.Log[i] shows.
type drawn struct {
	s    ntconsole.Screen
	rows []row
}

// New is [ntconsole.New]: the error is only that of loading the history, and
// the Console works all the same. Options.LogMax also caps the lines the Feed
// holds (see [Feed]), where zero or less means 10,000.
//
// A Console shows only its prompt until it is told its size with
// [Console.SetSize], because blocks cannot be wrapped before the width is
// known.
func New(opts ntconsole.Options) (*Console, error) {
	m, err := ntconsole.New(opts)
	if m == nil {
		return nil, err
	}
	c := &Console{
		Model:         m,
		Feed:          newFeed(opts.LogMax, m.Log.Wake),
		Keys:          KeyMap{Browse: ntconsole.Binding{"alt+up", "ctrl+o"}, Detail: ntconsole.Binding{"ctrl+t"}},
		CopyOnRelease: true,
		reserved:      opts.Reserved,
	}
	for _, e := range m.Log.Entries() { // an error from loading the history
		c.Feed.logged(e)
	}
	m.Log.Observe(c.Feed.logged)
	m.Registry.OnClear = c.Clear
	return c, err
}

// SetSize tells the Console the size it is drawn at: the cells and the frame
// (nil for none) that are passed to the renderer. It is required, before the
// first frame and whenever they change. A frame drawn at another width than
// the last one given has uneven rows, but none too wide. As with
// [ntconsole.Model.SetSize], call it with a zero size when the console is hidden,
// so that a question has to show anew before a key can answer it.
func (c *Console) SetSize(w, h int, f *ntconsole.Frame) {
	c.Model.SetSize(w, h, f) // it has to know what fits of a question
	w, h = f.Inner(w, h)
	c.w, c.h = max(0, w), max(0, h)
}

func (c *Console) sized() bool { return c.w > 0 && c.h > 0 }

// Clear drops the blocks and the log's lines, as the command clear does.
// Log.Clear clears only the log. A line that another goroutine logs meanwhile
// shows, but the log may be without it.
func (c *Console) Clear() {
	c.Feed.clear() // first, or a line logged in between would not show
	c.Log.Clear()
	c.pos = position{}
	c.mark = mark{}
	c.ClearSelection()
}

// Detail returns the level of detail, for a program that saves it.
func (c *Console) Detail() Detail { return c.detail }

// SetDetail chooses how much shows. Going to another level forgets which
// blocks were opened or closed by hand. A level that does not exist, as one
// from a damaged file may be, is Normal.
func (c *Console) SetDetail(d Detail) {
	if d >= numDetails {
		d = Normal
	}
	if d == c.detail {
		return
	}
	v := c.begin()
	for _, b := range v.feed.blocks {
		b.hand = 0
		if b.run != nil {
			b.run.open = false
		}
	}
	c.detail = d
	c.Feed.mu.Unlock()
	c.Log.Wake()
}

// nextDetail is the level the key goes to: Normal, Verbose, Summary, Normal.
func (d Detail) nextDetail() Detail { return (d + numDetails - 1) % numDetails }

// IsOpen reports whether b's text shows. It is false for a block that has left
// the feed.
func (c *Console) IsOpen(b *Block) bool {
	if b == nil || b.feed != c.Feed {
		return false
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	return !b.gone && v.open(b) && !v.hidden(b)
}

// begin locks the feed for one operation on what is shown. The caller unlocks
// it, and until then must not use the log, whose lock comes first.
func (c *Console) begin() view {
	c.Feed.expect()
	pending := c.Log.Pending()
	c.Feed.mu.Lock()
	c.notice()
	anchors := []*anchor{&c.pos.at, &c.pos.top}
	if h := c.mark.home; h != nil {
		anchors = append(anchors, &h.at, &h.top)
	}
	v := c.view(c.Feed.sees(pending, anchors...))
	c.hold(v)
	return v
}

// notice looks for a line entered, or a question answered, while the Model has a
// key: whoever calls may be its command, or its Done. From here on the view
// follows, unless that scrolls it. The caller holds Feed.mu.
func (c *Console) notice() {
	if c.passing && !c.entered && c.Feed.echoes != c.echoes {
		c.entered = true
		c.pos = position{}
	}
}

// view is what is shown. The caller holds Feed.mu.
func (c *Console) view(pending []ntconsole.Entry) view {
	return view{feed: c.Feed, detail: c.detail, w: c.w, pending: pending, cache: &c.cache}
}

// Update applies one key and reports whether the Console used it, as
// [ntconsole.Model.Update] does. While a question shows it has all of the keys
// but Keys.Detail, those for a selection and, if it fits, those for scrolling.
func (c *Console) Update(k ntconsole.Key) (handled bool) {
	held := c.stillHeld(k)
	if _, ok := c.reserved.Match(k); ok {
		return false
	}
	if held {
		return c.pass(k) // which drops it
	}
	if isKey(k, 0, ntconsole.KeyEsc) && c.HasSelection() {
		c.ClearSelection() // before anything else that esc ends
		c.showMark(false)
		return true
	}
	if isKey(k, ntconsole.ModCtrl, 'c') && c.HasSelection() {
		// Copy, as the key does elsewhere: left to the program it would quit.
		if text, ok := c.Selection(); ok {
			c.copyText(text)
		}
		c.stopBrowsing(false)
		return true
	}
	if c.Keys.Detail.Matches(k) {
		c.SetDetail(c.detail.nextDetail())
		return true
	}
	if _, asking := c.Asking(); asking {
		if c.browsing() {
			c.stopBrowsing(true)
		}
		if _, scrolls := c.Popup(); scrolls {
			return c.pass(k)
		}
		return c.scrollKeys(k) || c.pass(k)
	}
	if c.browsing() {
		if c.browseKeys(k) || c.scrollKeys(k) { // both have shift+up
			return true
		}
		c.stopBrowsing(true) // the prompt gets the key
		c.endSearch()
	}
	if c.Keys.Browse.Matches(k) {
		c.Browse()
		return true
	}
	if isKey(k, 0, ntconsole.KeyEsc) && !c.Model.Busy() && c.hasMark() {
		c.mark = mark{}
		return true
	}
	return c.scrollKeys(k) || c.pass(k)
}

// endSearch ends a search that browsing has hidden, so that what is typed next
// goes to the line. The Model is busy with one when nothing is open over the
// prompt. In a console one row high nothing ever is, and a menu ends too. No
// question may show: the esc would be an answer that nobody gave.
func (c *Console) endSearch() {
	// Twice at most: after a question that has gone since the frame, the Model
	// takes the first key for it.
	for range 2 {
		if rows, _ := c.Popup(); rows == 0 && c.Model.Busy() {
			c.pass(ntconsole.Key{Code: ntconsole.KeyEsc})
		}
	}
}

// stillHeld reports whether k is a repeat of the key that ended a question, as in
// the Model.
func (c *Console) stillHeld(k ntconsole.Key) bool {
	if k == (ntconsole.Key{Repeat: k.Repeat}) { // without a name, as shift by itself
		return false
	}
	c.holding = c.holding && k.Repeat && unicode.ToLower(k.Code) == unicode.ToLower(c.heldKey)
	return c.holding
}

func isKey(k ntconsole.Key, mod ntconsole.Mod, code rune) bool {
	return !k.Paste && k.Mod == mod && k.Code == code
}

// Busy reports whether the Model is busy (see [ntconsole.Model.Busy]), text is
// selected, the blocks are being browsed, or one is marked. A program can use
// it to let esc finish those before its own use of esc.
func (c *Console) Busy() bool { return c.Model.Busy() || c.HasSelection() || c.hasMark() }

// pass gives k to the Model.
func (c *Console) pass(k ntconsole.Key) (handled bool) {
	text, asking := c.Asking()
	c.Feed.mu.Lock()
	c.echoes = c.Feed.echoes
	if asking {
		c.Feed.answerPrefix = text + " "
	}
	c.Feed.mu.Unlock()
	c.passing, c.asked = true, asking
	handled = c.Model.Update(k)
	c.begin()
	c.Feed.answerPrefix = ""
	c.Feed.mu.Unlock()
	switch {
	case c.entered && c.asked:
		c.heldKey, c.holding = k.Code, true
	case c.entered:
		c.mark.kept = false // that was the line it was kept for
	}
	c.passing, c.asked, c.entered = false, false, false
	return handled
}

// Screen returns what a renderer draws, as [ntconsole.Model.Screen] does. Its
// Log is the rows of blocks in view, already wrapped to the width given to
// SetSize. Before SetSize it has only the prompt. A question that shows ends
// browsing.
func (c *Console) Screen() ntconsole.Screen {
	s := c.PromptScreen() // may call the program's completions, so not with the feed locked
	if !c.sized() {
		return s
	}
	if s.Question != nil && c.browsing() {
		c.stopBrowsing(true) // or the hint would take the place of the answers
	}
	v := c.begin()
	defer c.Feed.mu.Unlock()
	if c.findMark(v) && c.mark.on {
		s = ntconsole.Screen{Following: true, Prompt: v.hint(c.mark.at)}
		s.Cursor = len(s.Prompt.Text())
	}
	room := c.room(s)
	c.fit(v, room)
	c.holdMark(v, room)
	top, bottom, _, ok := c.window(v, room)
	if c.pos.back {
		s.Following = false
		room-- // the marker
	} else {
		c.pos = position{top: v.anchor(top), w: v.w, room: room, detail: v.detail, opens: v.feed.opens}
	}
	var rows []row
	if ok {
		rows = v.above(bottom.p, bottom.i, room)
	}
	if start, end, ok := c.selected(v); ok {
		markSelected(rows, start, end)
	} else {
		c.drawMark(v, rows)
	}
	s.Log = make([]ntconsole.Line, len(rows))
	for i, r := range rows {
		s.Log[i] = r.line()
	}
	c.cache.sweep()
	c.frame = (c.frame + 1) % len(c.frames)
	c.frames[c.frame] = &drawn{s, rows}
	return s
}

// line is the row as a renderer takes it.
func (r row) line() ntconsole.Line {
	l := make(ntconsole.Line, 0, 4)
	for cs := r.cells; len(cs) > 0; {
		var text string
		var role uint8
		if text, role, cs = cells.Run(cs); text != "" {
			l = append(l, ntconsole.Span{Text: text, Role: ntconsole.Role(role)})
		}
	}
	return l
}

// room is how many rows are left for blocks when s is drawn at the Console's
// size.
func (c *Console) room(s ntconsole.Screen) int { return roomIn(s, c.w, c.h) }

// roomIn is how many rows a layout of s in w×h cells has above the prompt and
// a list, menu or question. What those take is the layout's business, so with
// one open it is asked, by drawing a full log of a line that can be told from
// theirs.
func roomIn(s ntconsole.Screen, w, h int) int {
	if len(s.List) == 0 && s.Question == nil || w <= 0 {
		return max(0, h-1)
	}
	log := make([]ntconsole.Line, max(0, h))
	for i := range log {
		log[i] = roomMark
	}
	s.Log, s.Following, s.Prompt, s.Cursor = log, true, nil, 0 // the rest of s has the question's rows, wrapped
	n := 0
	for _, l := range ntconsole.Layout(s, w, h) {
		if len(l) != 1 || l[0].Role != roomMark[0].Role {
			break
		}
		n++
	}
	return n
}

var roomMark = ntconsole.Line{{Text: "x", Role: ntconsole.RoleSelection}}
