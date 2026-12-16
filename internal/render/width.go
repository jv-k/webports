package render

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// ellipsis marks where text was cut. It is one cell wide.
const ellipsis = "…"

// Width is the number of terminal cells s takes. It ignores ANSI escape
// sequences and counts wide characters and emoji as two cells, the same way
// Lip Gloss measures them.
func Width(s string) int { return ansi.StringWidth(s) }

// TruncRight shortens s to at most w cells, ending in "…" if it was cut.
func TruncRight(s string, w int) string {
	if Width(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, ellipsis)
}

// TruncLeft shortens s to at most w cells by cutting from the start, so the
// end of a path, which names the project, stays visible.
func TruncLeft(s string, w int) string {
	sw := Width(s)
	if sw <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	// Remove enough cells from the left to make room for the ellipsis. A
	// wide character at the cut can leave one cell too many, so cut again.
	n := sw - w + 1
	out := ansi.TruncateLeft(s, n, ellipsis)
	for Width(out) > w && n < sw {
		n++
		out = ansi.TruncateLeft(s, n, ellipsis)
	}
	return out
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
