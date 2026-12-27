// Copyright (c) 2026 Neomantra Corp.

//go:build !js

package guide

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"nimbleterminal.dev/ntconsole"
	"nimbleterminal.dev/ntconsole/blocks"
)

// compile stands for work that writes as it goes, and fails.
func compile(out io.Writer) error {
	fmt.Fprintln(out, "hall-1.txt: ok")
	fmt.Fprintln(out, "hall-2.txt:14: no way out of the room")
	return errors.New("1 map failed")
}

func screenOf(con *blocks.Console, w, h int) string {
	var rows []string
	for _, l := range strings.Split(ansi.Strip(ntconsole.RenderTerm(con.Screen(), w, h, ntconsole.DefaultTermTheme())), "\n") {
		if l = strings.TrimRight(l, " "); l != "" || len(rows) > 0 {
			rows = append(rows, l)
		}
	}
	return strings.Join(rows, "\n")
}

func TestBlocks(t *testing.T) {
	con, _ := blocks.New(ntconsole.Options{Prompt: "> ", Slash: true})
	must(t, con.Registry.Register(ntconsole.Command{
		Name: "compile",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			b := con.Feed.Add(blocks.Info{Title: "compile maps", State: blocks.Running})
			ctx.Go(func(io.Writer) {
				err := compile(b) // writes its progress to b
				b.Update(func(i *blocks.Info) {
					i.State, i.Note = blocks.Done, "2.1 s"
					if err != nil {
						i.State, i.Note, i.Open = blocks.Failed, err.Error(), true
					}
				})
			})
			return nil
		},
	}))
	con.SetSize(56, 12, nil)
	con.Log.Add(ntconsole.KindEcho, "> /build")
	b := con.Feed.Add(blocks.Info{Title: "fetch sprites", Note: "0.6 s", State: blocks.Done})
	fmt.Fprintln(b, "fetched hero.png")
	con.Registry.Dispatch(con.Ctx(), "compile")
	for _, b := range con.Feed.Blocks() {
		for i := 0; b.Info().State == blocks.Running; i++ {
			if i > 5000 {
				t.Fatal("the command does not finish")
			}
			time.Sleep(time.Millisecond)
		}
	}
	b = con.Feed.Add(blocks.Info{Title: "pack sounds", Note: "25%", State: blocks.Running})
	fmt.Fprintln(b, "packed steps.ogg")
	wantPage(t, "blocks", screenOf(con, 56, 12))
	con.SetDetail(blocks.Summary)
	wantPage(t, "blocks", screenOf(con, 56, 12))

	con.Keys.Detail = ntconsole.Binding{"alt+t"}
	for _, tc := range []struct {
		mod  ntconsole.Mod
		want blocks.Detail
	}{{ntconsole.ModCtrl, blocks.Summary}, {ntconsole.ModAlt, blocks.Normal}} {
		if con.Update(ntconsole.Key{Code: 't', Mod: tc.mod}); con.Detail() != tc.want {
			t.Errorf("after a key the detail is %v, want %v", con.Detail(), tc.want)
		}
	}
	con.SetDetail(blocks.Summary)

	con.SetOpen(b, true)
	b.Append(
		ntconsole.Line{{Text: "- the old door", Role: ntconsole.RoleError}},
		ntconsole.Line{{Text: "+ the new door", Role: ntconsole.RoleAccent}},
	)
	if got := screenOf(con, 56, 12); !strings.Contains(got, "  packed steps.ogg\n  - the old door\n  + the new door\n>") {
		t.Errorf("the lines appended do not show:\n%s", got)
	}
}

func TestBlocksAsk(t *testing.T) {
	now := time.Unix(0, 0)
	con, _ := blocks.New(ntconsole.Options{Prompt: "> ", Slash: true, Now: func() time.Time { return now }})
	must(t, con.Registry.Register(ntconsole.Command{
		Name: "skip",
		Run: func(ctx *ntconsole.Ctx, inv ntconsole.Invocation) error {
			b, ok := con.Marked()
			if !ok {
				return errors.New("mark a step first, with alt+up")
			}
			ctx.Ask(ntconsole.Question{
				Text: fmt.Sprintf("Skip %q?", b.Info().Title),
				Done: func(answer string) error {
					if answer == "yes" {
						b.Update(func(i *blocks.Info) { i.State = blocks.Skipped })
					}
					return nil
				},
			})
			return nil
		},
	}))
	con.SetSize(56, 12, nil)
	maps := con.Feed.Add(blocks.Info{Title: "compile maps", State: blocks.Running})
	sounds := con.Feed.Add(blocks.Info{Title: "pack sounds", State: blocks.Running})
	press := func(k ntconsole.Key) { con.Update(k) }
	press(ntconsole.Key{Code: ntconsole.KeyUp, Mod: ntconsole.ModAlt})
	press(ntconsole.Key{Code: ntconsole.KeyUp})
	press(ntconsole.Key{Text: "/skip", Paste: true})
	press(ntconsole.Key{Code: ntconsole.KeyEnter})
	if got := screenOf(con, 56, 12); !strings.HasSuffix(got, "> /skip\nSkip \"compile maps\"?\ny yes · n no") {
		t.Errorf("it asks:\n%s", got)
	}
	if _, ok := con.Marked(); ok {
		t.Error("still marked after the line has run")
	}
	now = now.Add(time.Second)
	press(ntconsole.Key{Code: 'y', Text: "y"})
	if maps.Info().State != blocks.Skipped || sounds.Info().State != blocks.Running {
		t.Errorf("the states are %v and %v", maps.Info().State, sounds.Info().State)
	}
}

// prefs are what a program with blocks may keep between runs.
type prefs struct {
	Detail        blocks.Detail
	CopyOnRelease bool
}

func TestBlocksPrefs(t *testing.T) {
	con, _ := blocks.New(ntconsole.Options{Prompt: "> "})
	con.SetDetail(blocks.Verbose)
	con.CopyOnRelease = false

	saved, err := json.Marshal(prefs{con.Detail(), con.CopyOnRelease})
	must(t, err)

	con, _ = blocks.New(ntconsole.Options{Prompt: "> "})
	p := prefs{CopyOnRelease: true} // for the first run
	if json.Unmarshal(saved, &p) == nil {
		con.SetDetail(p.Detail)
		con.CopyOnRelease = p.CopyOnRelease
	}
	if con.Detail() != blocks.Verbose || con.CopyOnRelease {
		t.Errorf("after a restart the detail is %v, and a drag copies: %v", con.Detail(), con.CopyOnRelease)
	}
}

// The guide says that a program changes to blocks by its constructor and type.
func TestHelloWithBlocks(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("needs the go command")
	}
	hello, err := filepath.Abs("../hello/main.go")
	must(t, err)
	src, err := os.ReadFile(hello)
	must(t, err)
	changed := string(src)
	for _, r := range [][2]string{
		{"ntconsole.New(", "blocks.New("},
		{"*ntconsole.Model", "*blocks.Console"},
		{"\t\"nimbleterminal.dev/ntconsole\"\n", "\t\"nimbleterminal.dev/ntconsole\"\n\t\"nimbleterminal.dev/ntconsole/blocks\"\n"},
	} {
		if strings.Count(changed, r[0]) != 1 {
			t.Fatalf("%q is not in hello once", r[0])
		}
		changed = strings.Replace(changed, r[0], r[1], 1)
	}
	// The changed file stands in for the real one in this one build.
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(changed), 0o600))
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {hello: filepath.Join(dir, "main.go")}})
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, "overlay.json"), overlay, 0o600))
	if out, err := exec.Command("go", "vet", "-overlay", filepath.Join(dir, "overlay.json"), "../hello").CombinedOutput(); err != nil || len(out) > 0 {
		t.Errorf("hello with blocks: %v\n%s", err, out)
	}
}
