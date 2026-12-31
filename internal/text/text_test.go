package text

import (
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

func TestSanitize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"clean ascii", "Hello, world!", "Hello, world!"},
		{"old csharp case", "My\x1b[31mGame\x1b[0m\x07\x00\u202e!\u0085", "MyGame!"},
		{"osc bel", "a\x1b]0;title\x07b", "ab"},
		{"osc st", "a\x1b]8;;http://example\x1b\\link\x1b]8;;\x1b\\b", "alinkb"},
		{"two char esc upper", "a\x1bMb", "ab"},
		{"two char esc digit", "a\x1b0b", "ab"},
		{"two char esc lower", "a\x1bcb", "ab"},
		{"charset esc", "a\x1b(Bb", "ab"},
		{"c0 del c1", "a\x00\x01\x1f\x7f\u0080\u009fb", "ab"},
		{"bidi", "a\u061c\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069b", "ab"},
		{"combining preserved", "e\u0301", "e\u0301"},
		{"cjk emoji preserved", "\u4f60\u597d\U0001F600", "\u4f60\u597d\U0001F600"},
		{"invalid utf8 dropped", "a\xffb\xc3", "ab"},
		{"unterminated csi", "a\x1b[31", "a"},
		{"unterminated esc", "a\x1b", "a"},
		{"newline tab dropped", "a\nb\tc", "abc"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Sanitize(tt.in); got != tt.want {
				t.Fatalf("Sanitize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSanitizeFastPathZeroAllocs(t *testing.T) {
	clean := "MyGame \u4f60\u597d e\u0301"
	if got := Sanitize(clean); got != clean {
		t.Fatalf("Sanitize clean = %q, want unchanged", got)
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = Sanitize(clean)
	})
	if allocs != 0 {
		t.Fatalf("Sanitize clean allocs = %v, want 0", allocs)
	}
}

func TestPasteLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"simple", "/path/to/project", "/path/to/project"},
		{"preserve spaces", "  /path  ", "  /path  "},
		{"first line", "first\nsecond", "first"},
		{"leading blank lines", "\r\n\n/path\r\nnext", "/path"},
		{"skip whitespace lines", " \n\t\n  /x", "  /x"},
		{"tabs", "a\tb", "a b"},
		{"leading tab", "\t/path", " /path"},
		{"ansi", "\x1b[31m/path\x1b[0m", "/path"},
		{"controls", "a\x00b\x07c\u0085d", "abcd"},
		{"invalid utf8", "a\xffb", "ab"},
		{"ansi only line skipped", "\x1b[31m\n/path", "/path"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := PasteLine(tt.in); got != tt.want {
				t.Fatalf("PasteLine(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCompactHome(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
		home string
		want string
	}{
		{"unix", "/home/me/projects/demo", "/home/me", "~/projects/demo"},
		{"exact unix", "/home/me", "/home/me", "~"},
		{"windows", `C:\Users\me\Games\Demo`, `C:\Users\me`, `~\Games\Demo`},
		{"case insensitive", `c:\users\ME\proj`, `C:\Users\me`, `~\proj`},
		{"slash boundary", "/home/me/", "/home/me", "~/"},
		{"not a prefix component", "/home/me2/proj", "/home/me", "/home/me2/proj"},
		{"empty home", "/home/me/proj", "", "/home/me/proj"},
		{"empty path", "", "/home/me", ""},
		{"different root", "D:/x", "C:/", "D:/x"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := CompactHome(tt.path, tt.home); got != tt.want {
				t.Fatalf("CompactHome(%q, %q) = %q, want %q", tt.path, tt.home, got, tt.want)
			}
		})
	}
}

func FuzzSanitize(f *testing.F) {
	seeds := []string{
		"",
		"clean text",
		"My\x1b[31mGame\x1b[0m\x07\x00\u202e!\u0085",
		"\u4f60\u597d",
		"e\u0301",
		"a\x1b]0;title\x07b",
		"a\x1b]0;title\x1b\\b",
		"a\x1b[31",
		"a\xffb\xc3",
		"\u009b31m",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := Sanitize(s)
		if !utf8.ValidString(out) {
			t.Fatalf("Sanitize(%q) produced invalid UTF-8: %q", s, out)
		}
		for _, r := range out {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) ||
				r == 0x061c || r == 0x200e || r == 0x200f ||
				(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
				t.Fatalf("Sanitize(%q) kept forbidden rune %U in %q", s, r, out)
			}
		}
		if ansi.StringWidth(out) > ansi.StringWidth(s) {
			t.Fatalf("Sanitize(%q) = %q has width %d > %d", s, out, ansi.StringWidth(out), ansi.StringWidth(s))
		}
		if again := Sanitize(out); again != out {
			t.Fatalf("Sanitize not idempotent: %q -> %q -> %q", s, out, again)
		}
	})
}

var benchStringSink string

func BenchmarkSanitizeClean(b *testing.B) {
	s := "MyGame/Assets/Scenes/Main.unity \u4f60\u597d e\u0301"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Sanitize(s)
	}
}

func BenchmarkSanitizeDirty(b *testing.B) {
	s := "My\x1b[31mGame\x1b[0m\x07\x00\u202e!\u0085/path"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Sanitize(s)
	}
}
