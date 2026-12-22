// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// Completer proposes completions for the text before the cursor. start is
// the byte offset in line where the word being completed begins; each
// candidate's Text replaces line[start:cursor]. [Registry] is a Completer.
type Completer interface {
	Complete(line string, cursor int) (start int, cands []Candidate)
}

// Complete completes the word that ends at cursor, a byte offset into line;
// text after the cursor is ignored. On the first word it offers command
// names and aliases that match the word as a case-insensitive prefix,
// sorted. On later words it calls the command's Complete with the arguments
// before the word (unquoted, as in [Split]) and the word as typed, quotes
// included, and keeps the candidates whose Text matches the word as a
// case-insensitive prefix, in the command's order. A Text that Split would
// not take as one word, such as one with a space, is returned quoted (its
// Display stays plain), and matches with or without the quote typed. A word
// inside an open quote starts at its opening quote. The words of a RawArgs
// command are split at whitespace alone, and its candidates never quoted. An
// unknown command, a command without Complete, and an unparseable earlier
// argument all yield no candidates.
func (r *Registry) Complete(line string, cursor int) (int, []Candidate) {
	if cursor < 0 {
		cursor = 0
	}
	if cursor > len(line) {
		cursor = len(line)
	}
	for cursor > 0 && cursor < len(line) && !utf8.RuneStart(line[cursor]) {
		cursor--
	}
	before := line[:cursor]
	start := wordStart(before)
	word, argLine := cutCommand(before)
	c, ok := r.Lookup(word)
	if ok && c.RawArgs {
		start = strings.LastIndexAny(before, blanks) + 1
	}
	partial := before[start:]

	head := before[:start]
	if strings.TrimSpace(head) == "" {
		return start, r.completeNames(partial)
	}
	if !ok || c.Complete == nil {
		return start, nil
	}
	args, err := c.split(strings.TrimSuffix(argLine, partial))
	if err != nil {
		return start, nil
	}
	var cands []Candidate
	for _, cand := range c.Complete(args, partial) {
		plain := cand.Text
		if !c.RawArgs {
			cand = cand.quoted()
		}
		if hasPrefixFold(plain, partial) || hasPrefixFold(cand.Text, partial) {
			cands = append(cands, cand)
		}
	}
	return start, cands
}

// quoted is c with its Text in double quotes when [Split] would not take it
// as one word, and its Display then the Text without them. A Text the command
// has quoted itself is one word already, and stays as it is.
func (c Candidate) quoted() Candidate {
	if args, err := Split(c.Text); c.Text == "" || err == nil && len(args) == 1 {
		return c
	}
	if c.Display == "" {
		c.Display = c.Text
	}
	c.Text = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(c.Text) + `"`
	return c
}

// completeNames returns the commands and aliases matching prefix, sorted.
func (r *Registry) completeNames(prefix string) []Candidate {
	var cands []Candidate
	for _, c := range r.cmds {
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			if hasPrefixFold(n, prefix) {
				cands = append(cands, Candidate{Text: n, Note: c.Summary})
			}
		}
	}
	sort.Slice(cands, func(i, j int) bool {
		a, b := strings.ToLower(cands[i].Text), strings.ToLower(cands[j].Text)
		if a != b {
			return a < b
		}
		return cands[i].Text < cands[j].Text
	})
	return cands
}

// wordStart returns the offset where the last word of s begins, or len(s)
// when s ends in whitespace. It follows the quoting rules of [Split], so
// whitespace inside quotes or after a backslash does not end a word.
func wordStart(s string) int {
	start := len(s)
	inWord := false
	var quote byte
	esc := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case esc:
			esc = false
		case quote != 0:
			if c == quote {
				quote = 0
			} else if c == '\\' && quote == '"' {
				esc = true
			}
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			inWord = false
			start = len(s)
		default:
			if !inWord {
				inWord = true
				start = i
			}
			if c == '\\' {
				esc = true
			} else if c == '\'' || c == '"' {
				quote = c
			}
		}
	}
	return start
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// CommonPrefix returns the longest prefix shared by every candidate's Text,
// cut at a rune boundary. It is "" for no candidates.
func CommonPrefix(cands []Candidate) string {
	if len(cands) == 0 {
		return ""
	}
	p := cands[0].Text
	for _, c := range cands[1:] {
		n := 0
		for n < len(p) && n < len(c.Text) && p[n] == c.Text[n] {
			n++
		}
		p = p[:n]
	}
	for len(p) > 0 && !utf8.ValidString(p) {
		p = p[:len(p)-1]
	}
	return p
}
