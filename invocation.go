// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"errors"
	"strconv"
	"strings"
)

// Invocation is one parsed command line handed to [Command].Run. Name is the
// command's canonical name (an alias resolves to it), Raw is the trimmed
// line as typed, ArgLine is the text after the command word, and Args is
// ArgLine split by [Split].
type Invocation struct {
	Name    string
	Raw     string
	ArgLine string
	Args    []string
}

// Arg returns argument n (0-based), or "" when there is no such argument.
func (i Invocation) Arg(n int) string {
	if n < 0 || n >= len(i.Args) {
		return ""
	}
	return i.Args[n]
}

// Float parses argument n (0-based) as a float64. The error names n.
func (i Invocation) Float(n int) (float64, error) {
	s, err := i.required(n)
	if err != nil {
		return 0, err
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, errors.New("argument " + strconv.Itoa(n) + ": not a number: " + strconv.Quote(s))
	}
	return f, nil
}

// Int parses argument n (0-based) as an int. The error names n.
func (i Invocation) Int(n int) (int, error) {
	s, err := i.required(n)
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return 0, errors.New("argument " + strconv.Itoa(n) + ": not an integer: " + strconv.Quote(s))
	}
	return v, nil
}

func (i Invocation) required(n int) (string, error) {
	if n < 0 || n >= len(i.Args) {
		return "", errors.New("argument " + strconv.Itoa(n) + ": missing")
	}
	return i.Args[n], nil
}

// KV splits the arguments into k=v pairs and the rest, which keeps its
// order. An argument is a pair when it has a non-empty key before the first
// "="; a later pair with the same key wins. The map is never nil.
func (i Invocation) KV() (map[string]string, []string) {
	kv := map[string]string{}
	var rest []string
	for _, a := range i.Args {
		if k, v, ok := strings.Cut(a, "="); ok && k != "" {
			kv[k] = v
			continue
		}
		rest = append(rest, a)
	}
	return kv, rest
}

// Split breaks line into arguments on whitespace. Single quotes keep their
// contents literally; double quotes keep whitespace and honor backslash
// escapes; outside quotes a backslash escapes the next character. A quoted
// empty string is an empty argument. An unterminated quote or a trailing
// backslash is an error.
func Split(line string) ([]string, error) {
	var args []string
	var cur []rune
	inTok := false
	var quote rune
	esc := false
	for _, r := range line {
		switch {
		case esc:
			cur = append(cur, r)
			esc = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur = append(cur, r)
			}
		case r == '\\':
			esc = true
			inTok = true
		case quote == '"':
			if r == '"' {
				quote = 0
			} else {
				cur = append(cur, r)
			}
		case r == '\'' || r == '"':
			quote = r
			inTok = true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inTok {
				args = append(args, string(cur))
				cur = cur[:0]
				inTok = false
			}
		default:
			cur = append(cur, r)
			inTok = true
		}
	}
	if esc {
		return nil, errors.New("trailing backslash")
	}
	if quote != 0 {
		return nil, errors.New("unterminated " + string(quote) + " quote")
	}
	if inTok {
		args = append(args, string(cur))
	}
	return args, nil
}
