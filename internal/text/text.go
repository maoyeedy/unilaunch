// Package text provides terminal-safe text helpers shared by the unilaunch UI.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func isForbiddenRune(r rune) bool {
	if r < 0x20 || r == 0x7f {
		return true
	}
	if r >= 0x80 && r <= 0x9f {
		return true
	}
	switch r {
	case 0x061c, 0x200e, 0x200f:
		return true
	}
	if r >= 0x202a && r <= 0x202e {
		return true
	}
	if r >= 0x2066 && r <= 0x2069 {
		return true
	}
	return false
}

func isClean(s string) bool {
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		if isForbiddenRune(r) {
			return false
		}
		i += size
	}
	return true
}

func stripANSI(s string) string {
	if strings.IndexByte(s, 0x1b) < 0 && utf8.ValidString(s) {
		return s
	}
	return ansi.Strip(s)
}

// Sanitize removes ANSI escapes, C0/C1 controls, DEL, bidi controls and invalid UTF-8.
func Sanitize(s string) string {
	if s == "" || isClean(s) {
		return s
	}
	stripped := stripANSI(s)
	var b strings.Builder
	b.Grow(len(stripped))
	for i := 0; i < len(stripped); {
		r, size := utf8.DecodeRuneInString(stripped[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		i += size
		if isForbiddenRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	rawWidth := ansi.StringWidth(s)
	if ansi.StringWidth(out) > rawWidth {
		if rawWidth <= 0 {
			return ""
		}
		return ansi.Truncate(out, rawWidth, "")
	}
	return out
}

func nextLine(s string) (line, rest string, ok bool) {
	if s == "" {
		return "", "", false
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			return s[:i], s[i+1:], true
		case '\r':
			rest := s[i+1:]
			if len(rest) > 0 && rest[0] == '\n' {
				rest = rest[1:]
			}
			return s[:i], rest, true
		}
	}
	return s, "", true
}

// PasteLine returns the first non-blank pasted line with ANSI and controls removed.
func PasteLine(s string) string {
	for {
		line, rest, ok := nextLine(s)
		if !ok {
			return ""
		}
		clean := stripANSI(line)
		var b strings.Builder
		b.Grow(len(clean))
		for i := 0; i < len(clean); {
			r, size := utf8.DecodeRuneInString(clean[i:])
			if r == utf8.RuneError && size == 1 {
				i++
				continue
			}
			i += size
			if r == '\t' {
				b.WriteByte(' ')
				continue
			}
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
		}
		out := b.String()
		if strings.TrimSpace(out) != "" {
			return out
		}
		if rest == "" {
			return ""
		}
		s = rest
	}
}

// CompactHome replaces a leading home directory prefix with "~".
func CompactHome(path, home string) string {
	if path == "" || home == "" || len(path) < len(home) {
		return path
	}
	if !strings.EqualFold(path[:len(home)], home) {
		return path
	}
	rest := path[len(home):]
	if rest == "" || rest[0] == '/' || rest[0] == '\\' {
		return "~" + rest
	}
	return path
}
