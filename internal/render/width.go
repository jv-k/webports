package render

import (
	"strings"
	"unicode"
)

// runeWidth is the number of terminal cells a rune takes: 0 for combining
// marks and zero-width characters, 2 for wide East Asian characters and most
// emoji, 1 otherwise. It is an approximation that is right for the text a
// port list shows: paths, URLs and page titles.
func runeWidth(r rune) int {
	switch {
	case r == 0x200B || r == 0x200C || r == 0x200D || r == 0xFEFF:
		return 0
	case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
		return 0
	case r >= 0xFE00 && r <= 0xFE0F: // variation selectors
		return 0
	case isWide(r):
		return 2
	}
	return 1
}

func isWide(r rune) bool {
	return (r >= 0x1100 && r <= 0x115F) || // Hangul Jamo
		(r >= 0x2E80 && r <= 0x303E) || // CJK radicals, punctuation
		(r >= 0x3041 && r <= 0x33FF) || // Kana, CJK symbols
		(r >= 0x3400 && r <= 0x4DBF) || // CJK extension A
		(r >= 0x4E00 && r <= 0x9FFF) || // CJK unified ideographs
		(r >= 0xA000 && r <= 0xA4CF) || // Yi
		(r >= 0xAC00 && r <= 0xD7A3) || // Hangul syllables
		(r >= 0xF900 && r <= 0xFAFF) || // CJK compatibility ideographs
		(r >= 0xFE30 && r <= 0xFE4F) || // CJK compatibility forms
		(r >= 0xFF00 && r <= 0xFF60) || // fullwidth forms
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1F64F) || // pictographs, emoticons
		(r >= 0x1F900 && r <= 0x1F9FF) || // supplemental symbols
		(r >= 0x1FA70 && r <= 0x1FAFF) ||
		(r >= 0x20000 && r <= 0x3FFFD) // CJK extensions B and later
}

// Width is the number of terminal cells s takes.
func Width(s string) int {
	n := 0
	for _, r := range s {
		n += runeWidth(r)
	}
	return n
}

const ellipsis = "…"

// TruncRight shortens s to at most w cells, ending in "…" if it was cut.
func TruncRight(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := runeWidth(r)
		if used+rw > w-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return b.String() + ellipsis
}

// TruncLeft shortens s to at most w cells by cutting from the start, so the
// end of a path, which names the project, stays visible.
func TruncLeft(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	rs := []rune(s)
	used := 0
	i := len(rs)
	for i > 0 {
		rw := runeWidth(rs[i-1])
		if used+rw > w-1 {
			break
		}
		used += rw
		i--
	}
	return ellipsis + string(rs[i:])
}

// Clean removes control characters, so text from a web page cannot move the
// cursor or change the terminal's colours, and turns tabs and newlines into
// spaces.
func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return ' '
		case unicode.IsControl(r):
			return -1
		case r == 0x2028 || r == 0x2029 || (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
			return -1 // line separators and bidirectional overrides
		}
		return r
	}, s)
}
