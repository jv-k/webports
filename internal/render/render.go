// Package render prints the server list as a table that fits the terminal.
//
// A wide terminal gets every column. As the terminal narrows, the flexible
// columns (TITLE, DIR, KIND) shrink with an ellipsis, then the least useful
// columns are dropped one at a time. When even the smallest table does not
// fit, each server is printed as a short block of lines instead.
package render

import (
	"fmt"
	"io"
	"strings"
)

// Row is one server, already formatted as text.
type Row struct {
	Port    string
	PID     string
	Kind    string
	URL     string
	Network string // the address other machines on the network use, if any
	Title   string
	Dir     string
}

// Options control the output.
type Options struct {
	Width int  // terminal width in cells; 0 means no limit
	Color bool // use ANSI colours and styles
}

type truncMode int

const (
	truncRight truncMode = iota
	truncLeft
)

type column struct {
	head    string
	get     func(Row) string
	flex    bool // may shrink below its natural width
	min     int  // narrowest a flexible column may get
	comfort int  // narrowest a flexible column gets while a layout still has room
	trunc   truncMode
	style   string // ANSI SGR parameters for the cells
}

var (
	colPort    = column{head: "PORT", get: func(r Row) string { return r.Port }, style: "1;36"}
	colPID     = column{head: "PID", get: func(r Row) string { return r.PID }}
	colKind    = column{head: "KIND", get: func(r Row) string { return r.Kind }, flex: true, min: 7, comfort: 12, style: "32"}
	colURL     = column{head: "URL", get: func(r Row) string { return r.URL }}
	colNetwork = column{head: "NETWORK", get: func(r Row) string { return r.Network }}
	colTitle   = column{head: "TITLE", get: func(r Row) string { return r.Title }, flex: true, min: 10, comfort: 20, style: "2"}
	colDir     = column{head: "DIR", get: func(r Row) string { return r.Dir }, flex: true, min: 14, comfort: 28, trunc: truncLeft}
)

// layouts are tried in order; the first that fits the width is used. PORT
// goes before KIND because the URL already ends in the port.
var layouts = [][]column{
	{colPort, colPID, colKind, colURL, colNetwork, colTitle, colDir},
	{colPort, colPID, colKind, colURL, colNetwork, colDir},
	{colPort, colPID, colKind, colURL, colDir},
	{colPID, colKind, colURL, colDir},
	{colPID, colURL, colDir},
}

// Render writes the rows to w as a table, or as blocks of lines when the
// width is too small for any table.
func Render(w io.Writer, rows []Row, opt Options) error {
	for i := range rows {
		rows[i] = cleanRow(rows[i])
	}
	if opt.Width <= 0 {
		cols := nonEmpty(layouts[0], rows)
		return table(w, rows, cols, natural(cols, rows), opt)
	}
	// The first pass keeps flexible columns at a comfortable width, so a
	// column is dropped before the paths shrink to a few characters. The
	// second pass lets them shrink to their minimum.
	for _, comfortable := range []bool{true, false} {
		for _, l := range layouts {
			cols := nonEmpty(l, rows)
			if widths, ok := fit(cols, rows, opt.Width, comfortable); ok {
				return table(w, rows, cols, widths, opt)
			}
		}
	}
	return cards(w, rows, opt)
}

func cleanRow(r Row) Row {
	return Row{
		Port: Clean(r.Port), PID: Clean(r.PID), Kind: Clean(r.Kind), URL: Clean(r.URL),
		Network: Clean(r.Network), Title: Clean(r.Title), Dir: Clean(r.Dir),
	}
}

// nonEmpty drops the columns that no row has a value for.
func nonEmpty(cols []column, rows []Row) []column {
	var out []column
	for _, c := range cols {
		for _, r := range rows {
			if c.get(r) != "" {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func natural(cols []column, rows []Row) []int {
	ws := make([]int, len(cols))
	for i, c := range cols {
		ws[i] = Width(c.head)
		for _, r := range rows {
			ws[i] = max(ws[i], Width(c.get(r)))
		}
	}
	return ws
}

// overhead is the width the borders and cell padding take: "│ a │ b │".
func overhead(n int) int { return 3*n + 1 }

// fit works out column widths for a total width, or reports that the
// columns cannot fit even with every flexible column at its floor: its
// comfortable width, or its minimum when comfortable is false.
func fit(cols []column, rows []Row, total int, comfortable bool) ([]int, bool) {
	nat := natural(cols, rows)
	ws := make([]int, len(cols))
	used := overhead(len(cols))
	for i, c := range cols {
		ws[i] = nat[i]
		if c.flex {
			floor := c.min
			if comfortable {
				floor = c.comfort
			}
			ws[i] = min(nat[i], max(floor, Width(c.head)))
		}
		used += ws[i]
	}
	if used > total {
		return nil, false
	}
	// Share the spare cells among the flexible columns one at a time,
	// always to the narrowest column that still wants more, so they grow
	// evenly until each reaches its natural width.
	spare := total - used
	for spare > 0 {
		best := -1
		for i, c := range cols {
			if c.flex && ws[i] < nat[i] && (best < 0 || ws[i] < ws[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		ws[best]++
		spare--
	}
	return ws, true
}

func table(w io.Writer, rows []Row, cols []column, ws []int, opt Options) error {
	st := styler(opt.Color)
	rule := func(left, mid, right string) string {
		parts := make([]string, len(ws))
		for i, n := range ws {
			parts[i] = strings.Repeat("─", n+2)
		}
		return st("2", left+strings.Join(parts, mid)+right)
	}
	bar := st("2", "│")
	line := func(cells []string, styles []string) string {
		var b strings.Builder
		b.WriteString(bar)
		for i, c := range cells {
			b.WriteString(" ")
			b.WriteString(st(styles[i], c))
			b.WriteString(strings.Repeat(" ", ws[i]-Width(c)))
			b.WriteString(" ")
			b.WriteString(bar)
		}
		return b.String()
	}

	var out strings.Builder
	out.WriteString(rule("┌", "┬", "┐") + "\n")
	heads := make([]string, len(cols))
	headStyles := make([]string, len(cols))
	for i, c := range cols {
		heads[i] = c.head
		headStyles[i] = "1"
	}
	out.WriteString(line(heads, headStyles) + "\n")
	out.WriteString(rule("├", "┼", "┤") + "\n")
	for _, r := range rows {
		cells := make([]string, len(cols))
		styles := make([]string, len(cols))
		for i, c := range cols {
			cells[i] = cut(c.get(r), ws[i], c.trunc)
			styles[i] = c.style
		}
		out.WriteString(line(cells, styles) + "\n")
	}
	out.WriteString(rule("└", "┴", "┘") + "\n")
	_, err := io.WriteString(w, out.String())
	return err
}

func cut(s string, w int, mode truncMode) string {
	if mode == truncLeft {
		return TruncLeft(s, w)
	}
	return TruncRight(s, w)
}

// cards prints each server as a block of short lines, for terminals too
// narrow for a table:
//
//	:3000  Next.js  pid 4242
//	  http://localhost:3000
//	  http://192.168.1.20:3000
//	  ~/Dev/app
func cards(w io.Writer, rows []Row, opt Options) error {
	st := styler(opt.Color)
	width := opt.Width
	var out strings.Builder
	for i, r := range rows {
		if i > 0 {
			out.WriteString("\n")
		}
		// The heading line is built from parts so each keeps its style.
		head := []struct{ text, style string }{{":" + r.Port, "1;36"}}
		if r.Kind != "" {
			head = append(head, struct{ text, style string }{r.Kind, "32"})
		}
		if r.PID != "" {
			head = append(head, struct{ text, style string }{"pid " + r.PID, ""})
		}
		used := 0
		for j, p := range head {
			sep := ""
			if j > 0 {
				sep = "  "
			}
			room := width - used - Width(sep)
			if room <= 0 {
				break
			}
			text := TruncRight(p.text, room)
			out.WriteString(sep + st(p.style, text))
			used += Width(sep) + Width(text)
		}
		out.WriteString("\n")

		indent := "  "
		room := max(width-Width(indent), 1)
		for _, f := range []struct {
			text, style string
			mode        truncMode
		}{
			{r.URL, "", truncRight},
			{r.Network, "", truncRight},
			{r.Title, "2", truncRight},
			{r.Dir, "", truncLeft},
		} {
			if f.text == "" {
				continue
			}
			out.WriteString(indent + st(f.style, cut(f.text, room, f.mode)) + "\n")
		}
	}
	_, err := io.WriteString(w, out.String())
	return err
}

// Fit shortens one line of plain text to the width, for messages printed
// around the table. A width of 0 means no limit.
func Fit(s string, width int) string {
	if width <= 0 {
		return s
	}
	return TruncRight(s, width)
}

// styler returns a function that wraps text in an ANSI style, or leaves it
// as it is when colour is off.
func styler(on bool) func(style, s string) string {
	return func(style, s string) string {
		if !on || style == "" || s == "" {
			return s
		}
		return fmt.Sprintf("\x1b[%sm%s\x1b[0m", style, s)
	}
}
