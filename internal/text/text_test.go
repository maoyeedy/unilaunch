package text

import (
	"strings"
	"testing"
	"unicode/utf8"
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

func TestWidth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want int
	}{
		{"empty", "", 0},
		{"ascii", "abc", 3},
		{"ansi", "\x1b[31mabc\x1b[0m", 3},
		{"cjk", "\u4f60\u597d", 4},
		{"emoji", "\U0001F600", 2},
		{"combining", "e\u0301", 1},
		{"family emoji", "\U0001F468\u200d\U0001F469\u200d\U0001F467\u200d\U0001F466", 2},
		{"flag emoji", "\U0001F3F3\uFE0F\u200d\U0001F308", 2},
		{"skin tone", "\U0001F44D\U0001F3FD", 2},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Width(tt.in); got != tt.want {
				t.Fatalf("Width(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"zero", "abc", 0, ""},
		{"negative", "abc", -2, ""},
		{"fit", "abc", 3, "abc"},
		{"max3 no ellipsis", "abcdef", 3, "abc"},
		{"max2 no ellipsis", "abcdef", 2, "ab"},
		{"max1 no ellipsis", "abcdef", 1, "a"},
		{"overflow", "abcdef", 4, "a..."},
		{"overflow 5", "abcdef", 5, "ab..."},
		{"exact fit smaller", "abc", 10, "abc"},
		{"cjk fit", "\u4f60\u597d", 4, "\u4f60\u597d"},
		{"cjk truncate", "\u4f60\u597d\u4e16\u754c", 6, "\u4f60..."},
		{"cjk truncate narrow", "\u4f60\u597d\u4e16\u754c", 4, "..."},
		{"cjk max3", "\u4f60\u597d\u4e16\u754c", 3, "\u4f60"},
		{"cjk max1", "\u4f60\u597d", 1, ""},
		{"emoji truncate", "\U0001F600\U0001F600\U0001F600", 5, "\U0001F600..."},
		{"emoji narrow overflow", "\U0001F600\U0001F600\U0001F600", 4, "..."},
		{"emoji max3", "\U0001F600\U0001F600", 3, "\U0001F600"},
		{"emoji max1", "\U0001F600", 1, ""},
		{"combining kept", "ae\u0301bc", 3, "ae\u0301b"},
		{"combining repeat", "e\u0301e\u0301e\u0301", 2, "e\u0301e\u0301"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Truncate(tt.in, tt.max)
			if got != tt.want {
				t.Fatalf("Truncate(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
			if w := Width(got); w > tt.max && tt.max > 0 {
				t.Fatalf("Truncate(%q, %d) width %d exceeds max", tt.in, tt.max, w)
			}
		})
	}
}

func TestTruncateFitZeroAllocs(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = Truncate("abc", 3)
		_ = TruncateStart("abc", 3)
	})
	if allocs != 0 {
		t.Fatalf("fit truncation allocs = %v, want 0", allocs)
	}
}

func TestTruncateANSI(t *testing.T) {
	t.Parallel()
	in := "\x1b[31mabcdef\x1b[0m"
	got := Truncate(in, 4)
	if Width(got) != 4 {
		t.Fatalf("Width(Truncate(ansi,4)) = %d, want 4", Width(got))
	}
	if !strings.Contains(got, "a...") {
		t.Fatalf("Truncate(ansi,4) = %q, want a...", got)
	}
	if strings.Contains(got, "\x1b[31mabc") {
		t.Fatalf("Truncate(ansi,4) leaked cut text: %q", got)
	}
}

func TestTruncateStart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"zero", "abc", 0, ""},
		{"negative", "abc", -1, ""},
		{"fit", "abc", 3, "abc"},
		{"path", "/aaa/bbb/ccc", 9, "...bb/ccc"},
		{"max3", "abcdef", 3, "def"},
		{"max2", "abcdef", 2, "ef"},
		{"max1", "abcdef", 1, "f"},
		{"overflow", "abcdef", 4, "...f"},
		{"cjk fit", "\u4f60\u597d", 4, "\u4f60\u597d"},
		{"cjk truncate", "\u4f60\u597d\u4e16\u754c", 7, "...\u4e16\u754c"},
		{"cjk narrow", "\u4f60\u597d\u4e16\u754c", 6, "...\u754c"},
		{"cjk tiny overflow", "\u4f60\u597d\u4e16\u754c", 4, "..."},
		{"cjk max3", "\u4f60\u597d\u4e16\u754c", 3, "\u754c"},
		{"cjk max1", "\u4f60\u597d", 1, ""},
		{"cjk max2", "\u4f60\u597d", 2, "\u597d"},
		{"emoji", "\U0001F600\U0001F600\U0001F600", 5, "...\U0001F600"},
		{"emoji tiny", "\U0001F600\U0001F600\U0001F600", 4, "..."},
		{"emoji max3", "\U0001F600\U0001F600", 3, "\U0001F600"},
		{"combining kept", "ae\u0301bc", 3, "e\u0301bc"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := TruncateStart(tt.in, tt.max)
			if got != tt.want {
				t.Fatalf("TruncateStart(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
			}
			if w := Width(got); w > tt.max && tt.max > 0 {
				t.Fatalf("TruncateStart(%q, %d) width %d exceeds max", tt.in, tt.max, w)
			}
		})
	}
}

func TestTruncateStartANSI(t *testing.T) {
	t.Parallel()
	in := "\x1b[31mabcdef\x1b[0m"
	got := TruncateStart(in, 4)
	if Width(got) != 4 {
		t.Fatalf("Width(TruncateStart(ansi,4)) = %d, want 4", Width(got))
	}
	if !strings.Contains(got, "...f") {
		t.Fatalf("TruncateStart(ansi,4) = %q, want ...f", got)
	}
	if !strings.HasSuffix(got, "\x1b[0m") {
		t.Fatalf("TruncateStart(ansi,4) = %q, want trailing reset", got)
	}
}

func TestPad(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		in        string
		width     int
		wantRight string
		wantLeft  string
	}{
		{"short", "abc", 5, "abc  ", "  abc"},
		{"exact", "abc", 3, "abc", "abc"},
		{"zero", "abc", 0, "", ""},
		{"overflow ascii", "abcdef", 4, "a...", "...f"},
		{"overflow cjk", "\u4f60\u597d", 3, "\u4f60 ", " \u597d"},
		{"cjk fit pad", "\u4f60\u597d", 5, "\u4f60\u597d ", " \u4f60\u597d"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := PadRight(tt.in, tt.width); got != tt.wantRight {
				t.Fatalf("PadRight(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.wantRight)
			}
			if got := PadLeft(tt.in, tt.width); got != tt.wantLeft {
				t.Fatalf("PadLeft(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.wantLeft)
			}
		})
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
		if Width(out) > Width(s) {
			t.Fatalf("Sanitize(%q) = %q has width %d > %d", s, out, Width(out), Width(s))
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

func BenchmarkTruncateASCIIFit(b *testing.B) {
	s := "abcdef"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 10)
	}
}

func BenchmarkTruncateASCIIOverflow(b *testing.B) {
	s := "abcdefghijklmnopqrstuvwxyz"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 10)
	}
}

func BenchmarkTruncateCJKFit(b *testing.B) {
	s := "\u4f60\u597d\u4e16\u754c"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 10)
	}
}

func BenchmarkTruncateCJKOverflow(b *testing.B) {
	s := "\u4f60\u597d\u4e16\u754c\u4f60\u597d\u4e16\u754c"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 8)
	}
}

func BenchmarkTruncateEmojiFit(b *testing.B) {
	s := "\U0001F600\U0001F600"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 4)
	}
}

func BenchmarkTruncateEmojiOverflow(b *testing.B) {
	s := "\U0001F600\U0001F600\U0001F600\U0001F600"
	b.ReportAllocs()
	for b.Loop() {
		benchStringSink = Truncate(s, 5)
	}
}
