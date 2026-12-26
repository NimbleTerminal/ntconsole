// Copyright (c) 2026 Neomantra Corp.

// Package guide holds the code shown in the guide (docs/hugo/content) and the
// README. TestSnippets checks that each Go example there is also here, or in
// one of the example programs, so that it compiles; the other tests run it
// and check what the pages say it does.
package guide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../.."

// lines is s without blank lines and indentation, so that an example matches
// wherever it is nested in the code.
func lines(s string) string {
	var b strings.Builder
	b.WriteString("\n")
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

func TestSnippets(t *testing.T) {
	var code strings.Builder
	for _, pattern := range []string{"*.go", "../hello/*.go", "../jobs/*.go", "../snake/*.go", root + "/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no files, %v", pattern, err)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			code.WriteString(lines(string(b)))
		}
	}
	pages, err := filepath.Glob(root + "/docs/hugo/content/guide/*.md")
	if err != nil || len(pages) < 10 {
		t.Fatalf("found %d pages, %v", len(pages), err)
	}
	pages = append(pages, root+"/docs/hugo/content/_index.md", root+"/README.md")
	snippets := 0
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		blocks := strings.Split(string(b), "```go\n")
		for _, block := range blocks[1:] {
			snippet, _, ok := strings.Cut(block, "\n```")
			if !ok {
				t.Errorf("%s: a go block is not closed", page)
			}
			snippets++
			if !strings.Contains(code.String(), lines(snippet)) {
				t.Errorf("%s: this example is not in the compiled code:\n%s", page, snippet)
			}
		}
	}
	if snippets < 25 {
		t.Errorf("only %d examples found", snippets)
	}
}

// wantPage checks that a page shows text, the output of its example.
func wantPage(t *testing.T, page, text string) {
	t.Helper()
	b, err := os.ReadFile(root + "/docs/hugo/content/guide/" + page + ".md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), text) {
		t.Errorf("%s.md does not show:\n%s", page, text)
	}
}
