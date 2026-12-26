// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

func logTexts(l *Log) []string {
	lines, _ := l.Lines()
	out := make([]string, len(lines))
	for i, ln := range lines {
		out[i] = ln.Text()
	}
	return out
}

func TestLogFollow(t *testing.T) {
	l := NewLog(100)
	kinds := []Kind{KindEcho, KindOutput, KindError, KindInfo}
	for i := 0; i < 50; i++ {
		l.Add(kinds[i%4], fmt.Sprintf("line %d", i))
	}
	lines, following := l.Lines()
	if !following || len(lines) != 50 {
		t.Fatalf("following=%v len=%d", following, len(lines))
	}
	if got := lines[49].Text(); got != "line 49" {
		t.Errorf("newest = %q", got)
	}
	want := []Role{RoleEcho, RoleNormal, RoleError, RoleMuted}
	for i, ln := range lines {
		if len(ln) != 1 || ln[0].Role != want[i%4] {
			t.Fatalf("line %d: %+v, want role %v", i, ln, want[i%4])
		}
	}
}

func TestLogScroll(t *testing.T) {
	l := NewLog(100)
	for i := 0; i < 50; i++ {
		l.Add(KindOutput, fmt.Sprintf("line %d", i))
	}
	if !l.Scroll(Key{Code: KeyPgUp}, 10) {
		t.Fatal("pgup not used")
	}
	lines, following := l.Lines()
	if following || len(lines) != 40 || lines[39].Text() != "line 39" {
		t.Fatalf("after pgup: following=%v len=%d", following, len(lines))
	}
	// New output does not move a scrolled view.
	l.Add(KindOutput, "late")
	if lines, _ := l.Lines(); len(lines) != 40 {
		t.Errorf("view moved on add: %d", len(lines))
	}
	if !l.Scroll(Key{Code: KeyUp, Mod: ModShift}, 10) {
		t.Fatal("shift+up not used")
	}
	if lines, _ := l.Lines(); len(lines) != 39 {
		t.Errorf("shift+up: %d", len(lines))
	}
	l.Scroll(Key{Code: KeyDown, Mod: ModShift}, 10)
	if lines, _ := l.Lines(); len(lines) != 40 {
		t.Errorf("shift+down: %d", len(lines))
	}
	// Paging down past the tail resumes following.
	l.Scroll(Key{Code: KeyPgDown}, 100)
	if lines, following := l.Lines(); !following || len(lines) != 51 {
		t.Errorf("pgdn: following=%v len=%d", following, len(lines))
	}
	l.Scroll(Key{Code: KeyPgUp}, 10)
	if !l.Scroll(Key{Code: KeyEnd, Mod: ModCtrl}, 10) {
		t.Fatal("ctrl+end not used")
	}
	if _, following := l.Lines(); !following {
		t.Error("ctrl+end did not follow")
	}
	if !l.Scroll(Key{Code: KeyHome, Mod: ModCtrl}, 10) {
		t.Fatal("ctrl+home not used")
	}
	lines, following = l.Lines()
	if following || len(lines) != 1 || lines[0].Text() != "line 0" {
		t.Errorf("ctrl+home: following=%v lines=%v", following, logTexts(l))
	}
	// Scrolling never goes past the oldest entry.
	l.Scroll(Key{Code: KeyPgUp}, 10)
	if lines, _ := l.Lines(); len(lines) != 1 {
		t.Errorf("underflow: %d", len(lines))
	}
	if l.Scroll(Key{Code: 'x', Text: "x"}, 10) {
		t.Error("plain key reported used")
	}
	if l.Scroll(Key{Code: KeyUp}, 10) {
		t.Error("plain up reported used")
	}
}

func TestLogScrollAcrossEviction(t *testing.T) {
	l := NewLog(10)
	for i := 0; i < 10; i++ {
		l.Add(KindOutput, fmt.Sprint(i))
	}
	l.Scroll(Key{Code: KeyPgUp}, 5) // shows 0..4
	// Two evictions: the view must stay on the same entries, so the last
	// visible entry is still "4" (without the anchor decrement it is "6").
	l.Add(KindOutput, "10")
	l.Add(KindOutput, "11")
	lines, following := l.Lines()
	if following {
		t.Fatal("following after Add while scrolled")
	}
	got := logTexts(l)
	if want := []string{"2", "3", "4"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("after 2 evictions: %q, want %q", got, want)
	}
	if len(lines) != 3 {
		t.Fatalf("len = %d", len(lines))
	}
	// Many more evictions pin the anchor at the oldest entry.
	for i := 12; i < 30; i++ {
		l.Add(KindOutput, fmt.Sprint(i))
	}
	got = logTexts(l)
	if len(got) != 1 || got[0] != "20" {
		t.Errorf("after many evictions: %q, want [20]", got)
	}
}

func TestLogWriterSignalsOnEveryWrite(t *testing.T) {
	l := NewLog(10)
	w := l.Writer(KindOutput)
	signalled := func() bool {
		select {
		case <-l.Changed():
			return true
		default:
			return false
		}
	}
	w.Write([]byte("abc"))
	if !signalled() {
		t.Error("not signalled on a partial line")
	}
	w.Write([]byte("def"))
	if !signalled() {
		t.Error("not signalled on a second partial chunk")
	}
	w.Write([]byte("\n"))
	if !signalled() {
		t.Error("not signalled when the line completed")
	}
	w.Write([]byte("tail"))
	if !signalled() {
		t.Error("not signalled on the next partial chunk")
	}
	w.Write(nil)
	if signalled() {
		t.Error("signalled on an empty write")
	}
	w.(*logWriter).flush()
	if !signalled() {
		t.Error("flush did not signal")
	}
	if got := logTexts(l); len(got) != 2 || got[0] != "abcdef" || got[1] != "tail" {
		t.Errorf("got %q", got)
	}
	w.(*logWriter).flush() // nothing pending: no entry, no signal
	if signalled() || len(logTexts(l)) != 2 {
		t.Error("empty flush changed the log")
	}
}

func TestLogWriterPartialLines(t *testing.T) {
	l := NewLog(10)
	w := l.Writer(KindOutput)
	if n, err := w.Write([]byte("ab")); n != 2 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if got := logTexts(l); len(got) != 1 || got[0] != "ab" {
		t.Fatalf("partial not shown: %q", got)
	}
	w.Write([]byte("c\nd"))
	if got := logTexts(l); len(got) != 2 || got[0] != "abc" || got[1] != "d" {
		t.Fatalf("got %q", got)
	}
	w.Write([]byte("\n"))
	if got := logTexts(l); len(got) != 2 || got[1] != "d" {
		t.Fatalf("got %q", got)
	}
	// Kinds have independent partial buffers.
	e := l.Writer(KindError)
	w.Write([]byte("x"))
	e.Write([]byte("y\n"))
	w.Write([]byte("z\n"))
	got := logTexts(l)
	if len(got) != 4 || got[2] != "y" || got[3] != "xz" {
		t.Fatalf("got %q", got)
	}
	lines, _ := l.Lines()
	if lines[2][0].Role != RoleError || lines[3][0].Role != RoleNormal {
		t.Errorf("roles: %+v %+v", lines[2], lines[3])
	}
	// A control sequence split across writes is stripped once complete.
	w.Write([]byte("a\x1b[3"))
	w.Write([]byte("1mb\r\n"))
	if got := logTexts(l); got[len(got)-1] != "ab" {
		t.Errorf("split sgr: %q", got)
	}
}

func TestLogAddSanitizes(t *testing.T) {
	l := NewLog(10)
	l.Add(KindOutput, "\x1b[31mred\x1b[0m\r\nnext\x07\x00line\x1b]0;title\x07!\n")
	l.Add(KindInfo, "")
	l.Add(KindInfo, "a\n\nb")
	l.Add(KindInfo, "x\ty")
	got := logTexts(l)
	want := []string{"red", "nextline!", "", "a", "", "b", "x y"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLogConcurrent(t *testing.T) {
	l := NewLog(50)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			w := l.Writer(Kind(g % 4))
			for i := 0; i < 200; i++ {
				fmt.Fprintf(w, "g%d line %d\n", g, i)
				if i%50 == 0 {
					l.Add(KindInfo, "add")
				}
			}
		}(g)
	}
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			default:
				l.Lines()
				l.Scroll(Key{Code: KeyPgUp}, 3)
				l.Scroll(Key{Code: KeyEnd, Mod: ModCtrl}, 3)
			}
		}
	}()
	wg.Wait()
	close(done)
	l.Scroll(Key{Code: KeyEnd, Mod: ModCtrl}, 3)
	if lines, _ := l.Lines(); len(lines) != 50 {
		t.Errorf("len = %d, want 50", len(lines))
	}
}

func TestLogCapAndClear(t *testing.T) {
	l := NewLog(10)
	for i := 0; i < 25; i++ {
		l.Add(KindOutput, fmt.Sprint(i))
	}
	got := logTexts(l)
	if len(got) != 10 || got[0] != "15" || got[9] != "24" {
		t.Fatalf("got %q", got)
	}
	select {
	case <-l.Changed():
	default:
		t.Fatal("Changed not signalled by Add")
	}
	select {
	case <-l.Changed():
		t.Fatal("signal not coalesced")
	default:
	}
	l.Clear()
	if lines, following := l.Lines(); len(lines) != 0 || !following {
		t.Errorf("after Clear: %d lines, following=%v", len(lines), following)
	}
	select {
	case <-l.Changed():
	default:
		t.Fatal("Changed not signalled by Clear")
	}
	if got := NewLog(0); got.max != 1000 {
		t.Errorf("default max = %d", got.max)
	}
}

// logLines is the log's lines as "N:text" (output) or "E:text" (error).
func logLines(l *Log) []string {
	lines, _ := l.Lines()
	var out []string
	for _, ln := range lines {
		tag := "N"
		if ln[0].Role == RoleError {
			tag = "E"
		}
		out = append(out, tag+":"+ln[0].Text)
	}
	return out
}

func TestLogWriterPartialVisible(t *testing.T) {
	l := NewLog(10)
	w := l.Writer(KindInfo)
	w.Write([]byte("hel"))
	lines, following := l.Lines()
	if !following || len(lines) != 1 || lines[0][0].Text != "hel" || lines[0][0].Role != RoleMuted {
		t.Fatalf("after the first chunk: %+v following=%v", lines, following)
	}
	w.Write([]byte("lo"))
	if got := logTexts(l); len(got) != 1 || got[0] != "hello" {
		t.Fatalf("after the second chunk: %q", got)
	}
	// The newline commits it: one entry, no duplicate.
	w.Write([]byte("\n"))
	if got := logTexts(l); len(got) != 1 || got[0] != "hello" {
		t.Fatalf("after the newline: %q", got)
	}
	w.Write([]byte("next"))
	if got := logTexts(l); len(got) != 2 || got[1] != "next" {
		t.Fatalf("a second line: %q", got)
	}
	// A sanitized-away partial shows nothing.
	l2 := NewLog(10)
	l2.Writer(KindOutput).Write([]byte("\x1b[31m\r"))
	if got := logTexts(l2); len(got) != 0 {
		t.Errorf("empty partial shown: %q", got)
	}
}

func TestLogWriterPartialsInterleave(t *testing.T) {
	l := NewLog(10)
	a, b := l.Writer(KindOutput), l.Writer(KindError)
	a.Write([]byte("a1"))
	b.Write([]byte("b1"))
	a.Write([]byte("a2")) // a began first, so it stays first
	want := []string{"N:a1a2", "E:b1"}
	if got := logLines(l); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	// a finishes a line and begins another: its new line began last.
	a.Write([]byte("\na3"))
	want = []string{"N:a1a2", "E:b1", "N:a3"}
	if got := logLines(l); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	b.Write([]byte("\n"))
	want = []string{"N:a1a2", "E:b1", "N:a3"}
	if got := logLines(l); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	a.Write([]byte("\n"))
	want = []string{"N:a1a2", "E:b1", "N:a3"}
	if got := logLines(l); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLogPartialsDoNotCountAgainstTheRing(t *testing.T) {
	l := NewLog(2)
	w := l.Writer(KindOutput)
	l.Add(KindOutput, "one")
	l.Add(KindOutput, "two")
	w.Write([]byte("par"))
	if got := logTexts(l); !slices.Equal(got, []string{"one", "two", "par"}) {
		t.Fatalf("got %q", got)
	}
	w.Write([]byte("tial\n"))
	if got := logTexts(l); !slices.Equal(got, []string{"two", "partial"}) {
		t.Fatalf("got %q", got)
	}
	// Scrolled back, the view stops at the entries it shows.
	l.Add(KindOutput, "three")
	l.Scroll(Key{Code: KeyPgUp}, 1)
	w.Write([]byte("more"))
	lines, following := l.Lines()
	if following || len(lines) != 1 {
		t.Errorf("scrolled back: %d lines, following=%v", len(lines), following)
	}
}

func TestLogClearDropsPartials(t *testing.T) {
	l := NewLog(10)
	w := l.Writer(KindOutput)
	l.Add(KindOutput, "old")
	w.Write([]byte("half"))
	l.Clear()
	if got := logTexts(l); len(got) != 0 {
		t.Fatalf("after Clear: %q", got)
	}
	w.Write([]byte("-new\n"))
	if got := logTexts(l); !slices.Equal(got, []string{"-new"}) {
		t.Errorf("after Clear and more text: %q", got)
	}
}

func TestLogPartialsRace(t *testing.T) {
	l := NewLog(50)
	var wg sync.WaitGroup
	for g := range 4 {
		w := l.Writer(Kind(g % 4))
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				fmt.Fprintf(w, "%d ", i)
				if i%7 == 0 {
					io.WriteString(w, "\n")
				}
				if i%50 == 0 {
					l.Clear()
				}
				l.Lines()
			}
		}()
	}
	wg.Wait()
}

// Observe sees every committed line, in order, with its kind: Add's lines
// and a writer's completed ones, not its unterminated part until it is
// committed; stop ends it.
func TestLogObserve(t *testing.T) {
	l := NewLog(2)
	var got []string
	stop := l.Observe(func(e Entry) { got = append(got, e.Kind.String()+":"+e.Text) })
	l.Add(KindInfo, "a\nb")
	w := l.Writer(KindOutput)
	_, _ = io.WriteString(w, "par")
	if len(got) != 2 {
		t.Fatalf("an unterminated line was observed: %q", got)
	}
	_, _ = io.WriteString(w, "tial\nc\x1b[31m!\n")
	l.Add(KindError, "e")
	stop()
	stop()
	l.Add(KindEcho, "late")
	want := []string{"info:a", "info:b", "output:partial", "output:c!", "error:e"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("observed %q, want %q", got, want)
	}
	if KindEcho.String() != "echo" || Kind(9).String() != "kind(9)" {
		t.Errorf("kind names %q %q", KindEcho, Kind(9))
	}
}

// U+0080 to U+009F are control characters too: U+009B alone starts a control
// sequence.
func TestLogDropsC1Controls(t *testing.T) {
	l := NewLog(0)
	l.Add(KindOutput, "a\u009b31mb\u0085c\té")
	if got, want := l.Entries()[0].Text, "a31mbc é"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The log's text is UTF-8 whatever is written, so taking a control character
// out never joins the bytes around it into another.
func TestLogTextIsUTF8(t *testing.T) {
	l := NewLog(0)
	l.Add(KindOutput, "a\xc2\x01\x9bb")
	if got := l.Entries()[0].Text; !utf8.ValidString(got) || strings.IndexFunc(got, unicode.IsControl) >= 0 {
		t.Errorf("got %q", got)
	}
}

func TestPending(t *testing.T) {
	l := NewLog(0)
	if got := testing.AllocsPerRun(100, func() { l.Pending() }); got != 0 {
		t.Errorf("%v allocations with nothing pending", got)
	}
	a, b := l.Writer(KindOutput), l.Writer(KindError)
	_, _ = io.WriteString(a, "one\nload\x1b[31ming")
	_, _ = io.WriteString(b, "bad")
	pending := func() (out []string) {
		for _, e := range l.Pending() {
			out = append(out, e.Kind.String()+" "+e.Text)
		}
		return out
	}
	if got, want := pending(), []string{"output loading", "error bad"}; !slices.Equal(got, want) {
		t.Errorf("pending %q, want %q", got, want)
	}
	_, _ = io.WriteString(a, "\n")
	if got, want := pending(), []string{"error bad"}; !slices.Equal(got, want) {
		t.Errorf("after its newline, pending %q, want %q", got, want)
	}
	// A line that is only a control sequence so far shows nothing.
	_, _ = io.WriteString(a, "\x1b[1m")
	if got, want := pending(), []string{"error bad"}; !slices.Equal(got, want) {
		t.Errorf("with a line of no text, pending %q, want %q", got, want)
	}
}

func TestWake(t *testing.T) {
	l := NewLog(0)
	l.Wake()
	l.Wake()
	<-l.Changed()
	select {
	case <-l.Changed():
		t.Error("two wakes left two signals")
	default:
	}
	// It takes no lock, so an observer may call it.
	defer l.Observe(func(Entry) { l.Wake() })()
	done := make(chan struct{})
	go func() { l.Add(KindOutput, "x"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Wake from an observer hangs")
	}
}

func TestEntryMark(t *testing.T) {
	l := NewLog(0)
	l.AddMarked(KindRemote, "⇢ ", "x")
	l.Add(KindOutput, "y")
	es := l.Entries()
	if got := es[0].Mark(); got != "⇢ " {
		t.Errorf("mark %q, want %q", got, "⇢ ")
	}
	if got := es[1].Mark(); got != "" {
		t.Errorf("mark %q of a line with none", got)
	}
}

func TestKindRole(t *testing.T) {
	for k, want := range map[Kind]Role{
		KindEcho: RoleEcho, KindOutput: RoleNormal, KindError: RoleError,
		KindInfo: RoleMuted, KindRemote: RoleMuted, Kind(99): RoleNormal,
	} {
		if got := k.Role(); got != want {
			t.Errorf("%v has role %d, want %d", k, got, want)
		}
	}
}
