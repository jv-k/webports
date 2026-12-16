// Package render prints the server list as a table that fits the terminal,
// styled with Lip Gloss.
//
// A wide terminal gets every column. As the terminal narrows, the flexible
// columns (TITLE, DIR, KIND) shrink with an ellipsis, then the least useful
// columns are dropped one at a time. When even the smallest table does not
// fit, each server is printed as a short card instead.
package render

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/charmbracelet/colorprofile"
)

// Row is one server, already formatted as text. An empty field is left
// blank, and a column that is blank in every row is not drawn.
type Row struct {
	Port    string
	PID     string
	Kind    string
	Status  string // the HTTP status, set only for an error answer
	URL     string
	Network string // the address other machines on the network use, if any
	Title   string
	Dir     string
}

// Options control the output.
type Options struct {
	Width int // terminal width in cells; 0 means no limit
	// Profile is the colour profile of the output. The zero value and
	// NoTTY print plain text, ASCII keeps bold and italic without colour,
	// and the others add colour.
	Profile colorprofile.Profile
	Dark    bool // the terminal has a dark background
}

// truncMode says which end of a value to cut when it is too wide.
type truncMode int

const (
	truncRight truncMode = iota // keep the start: "http://localho…"
	truncLeft                   // keep the end: "…/projects/app", where the project name is
)

// field names one of the Row fields, so columns and cards can refer to
// them without reflection.
type field int

const (
	fPort field = iota
	fPID
	fKind
	fStatus
	fURL
	fNetwork
	fTitle
	fDir
)

// column describes one table column: its heading, the field it shows and
// how it may shrink. Columns that are not flexible always get the width of
// their widest value.
type column struct {
	head    string
	field   field
	flex    bool // may shrink below its natural width
	min     int  // narrowest a flexible column may get
	comfort int  // narrowest a flexible column gets while a layout still has room
	trunc   truncMode
}

// get returns the value of field f.
func (r Row) get(f field) string {
	switch f {
	case fPort:
		return r.Port
	case fPID:
		return r.PID
	case fKind:
		return r.Kind
	case fStatus:
		return r.Status
	case fURL:
		return r.URL
	case fNetwork:
		return r.Network
	case fTitle:
		return r.Title
	default:
		return r.Dir
	}
}

// The columns. Only KIND, TITLE and DIR shrink: a cut port, PID or URL
// would be wrong, not shorter.
var (
	colPort    = column{head: "PORT", field: fPort}
	colPID     = column{head: "PID", field: fPID}
	colKind    = column{head: "KIND", field: fKind, flex: true, min: 7, comfort: 12}
	colStatus  = column{head: "STATUS", field: fStatus}
	colURL     = column{head: "URL", field: fURL}
	colNetwork = column{head: "NETWORK", field: fNetwork}
	colTitle   = column{head: "TITLE", field: fTitle, flex: true, min: 10, comfort: 20}
	colDir     = column{head: "DIR", field: fDir, flex: true, min: 14, comfort: 28, trunc: truncLeft}
)

// layouts are tried in order; the first that fits the width is used. PORT
// goes before KIND because the URL already ends in the port.
var layouts = [][]column{
	{colPort, colPID, colKind, colStatus, colURL, colNetwork, colTitle, colDir},
	{colPort, colPID, colKind, colStatus, colURL, colNetwork, colDir},
	{colPort, colPID, colKind, colStatus, colURL, colDir},
	{colPort, colPID, colKind, colURL, colDir},
	{colPID, colKind, colURL, colDir},
	{colPID, colURL, colDir},
}

// Render writes the rows to w as a table, or as cards when the width is too
// small for any table.
func Render(w io.Writer, rows []Row, opt Options) error {
	// Text from other programs (page titles, paths) may hold escape codes
	// that would break the layout or the terminal: remove them first.
	for i := range rows {
		rows[i] = cleanRow(rows[i])
	}
	th := newTheme(opt.Dark)
	th.assignKinds(rows)
	// No width limit (output to a pipe or a file): every column at full
	// width.
	if opt.Width <= 0 {
		cols := nonEmpty(layouts[0], rows)
		return write(w, th.table(rows, cols, natural(cols, rows))+"\n", opt)
	}
	// The first pass keeps flexible columns at a comfortable width, so a
	// column is dropped before the paths shrink to a few characters. The
	// second pass lets them shrink to their minimum.
	for _, comfortable := range []bool{true, false} {
		for _, l := range layouts {
			cols := nonEmpty(l, rows)
			if widths, ok := fit(cols, rows, opt.Width, comfortable); ok {
				return write(w, th.table(rows, cols, widths)+"\n", opt)
			}
		}
	}
	// No table fits: cards. A blank line after the last card keeps it apart
	// from the summary.
	return write(w, th.cards(rows, opt.Width)+"\n\n", opt)
}

// Summary writes the lines under the table: how many servers there are,
// how many listening ports are hidden, and how to stop a server.
func Summary(w io.Writer, servers, hidden int, opt Options) error {
	th := newTheme(opt.Dark)
	line := th.strong.Render(fmt.Sprintf("%d web %s", servers, plural(servers, "server", "servers")))
	plain := fmt.Sprintf("%d web %s", servers, plural(servers, "server", "servers"))
	// The note about hidden ports is left out, not cut, when it does not
	// fit: half a hint is worse than none. plain measures the line without
	// its styles.
	if hidden > 0 {
		more := fmt.Sprintf(", %d more listening %s hidden (", hidden, plural(hidden, "port", "ports"))
		if opt.Width <= 0 || Width(plain+more+"--all)") <= opt.Width {
			line += th.faint.Render(more) + th.key.Render("--all") + th.faint.Render(")")
		}
	}
	stop := th.faint.Render("Stop one with ") + th.key.Render("kill <PID>")
	if opt.Width > 0 && opt.Width < Width("Stop one with kill <PID>") {
		stop = th.key.Render(TruncRight("kill <PID>", opt.Width))
	}
	return write(w, line+"\n"+stop+"\n", opt)
}

// Message writes one line of plain text, such as the note that no server
// was found, cut to the width.
func Message(w io.Writer, text string, opt Options) error {
	return write(w, newTheme(opt.Dark).faint.Render(Fit(text, opt.Width))+"\n", opt)
}

// Fit shortens one line of plain text to the width. A width of 0 means no
// limit.
func Fit(s string, width int) string {
	if width <= 0 {
		return s
	}
	return TruncRight(s, width)
}

// write sends styled text to w through a colorprofile.Writer, which
// converts the true-colour styles to the colours the output supports, or
// removes every style for plain text.
func write(w io.Writer, s string, opt Options) error {
	_, err := io.WriteString(&colorprofile.Writer{Forward: w, Profile: opt.Profile}, s)
	return err
}

// plural picks the singular or plural form of a word for a count.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// cleanRow applies Clean to every field.
func cleanRow(r Row) Row {
	return Row{
		Port: Clean(r.Port), PID: Clean(r.PID), Kind: Clean(r.Kind), Status: Clean(r.Status), URL: Clean(r.URL),
		Network: Clean(r.Network), Title: Clean(r.Title), Dir: Clean(r.Dir),
	}
}

// nonEmpty drops the columns that no row has a value for.
func nonEmpty(cols []column, rows []Row) []column {
	var out []column
	for _, c := range cols {
		for _, r := range rows {
			if r.get(c.field) != "" {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

// natural is the width each column needs to show every value in full,
// and at least its heading.
func natural(cols []column, rows []Row) []int {
	ws := make([]int, len(cols))
	for i, c := range cols {
		ws[i] = Width(c.head)
		for _, r := range rows {
			ws[i] = max(ws[i], Width(r.get(c.field)))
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

// cut shortens s to w cells from the end that mode names.
func cut(s string, w int, mode truncMode) string {
	if mode == truncLeft {
		return TruncLeft(s, w)
	}
	return TruncRight(s, w)
}

// theme holds the styles for one background. Each colour has a light and a
// dark variant, picked once in newTheme.
type theme struct {
	border, header, port, pid, status, url, network, title, dirParent, dirBase,
	strong, faint, key lipgloss.Style
	kinds []color.Color
	// kindIndex maps each kind in this output to its place in kinds, so
	// different kinds get different colours. See assignKinds.
	kindIndex map[string]int
}

// newTheme builds the styles for a dark or a light background. The dark
// variants are bright and the light variants are deep, so both have enough
// contrast; the palette follows the wordmark (sky, violet, pink).
func newTheme(dark bool) theme {
	ld := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color { return ld(lipgloss.Color(light), lipgloss.Color(dark)) }
	s := lipgloss.NewStyle
	faint := c("#6B6B76", "#8A8A99")
	return theme{
		border:    s().Foreground(c("#C9C9D3", "#45455A")),
		header:    s().Bold(true).Foreground(c("#5B3FD9", "#B9A8FF")),
		port:      s().Bold(true).Foreground(c("#0E7490", "#5EEAD4")),
		pid:       s().Foreground(faint),
		status:    s().Foreground(c("#B91C1C", "#F87171")),
		url:       s().Foreground(c("#1D4ED8", "#7DD3FC")),
		network:   s().Foreground(c("#3B6FD8", "#60A5FA")),
		title:     s().Italic(true).Foreground(faint),
		dirParent: s().Foreground(faint),
		dirBase:   s().Bold(true),
		strong:    s().Bold(true),
		faint:     s().Foreground(faint),
		key:       s().Foreground(c("#B4235F", "#F472B6")),
		// One colour per kind of server, in the order assignKinds hands
		// them out. Red is left out, as it means an error (STATUS).
		kinds: []color.Color{
			c("#BE185D", "#F472B6"), // pink
			c("#B45309", "#FBBF24"), // amber
			c("#047857", "#34D399"), // green
			c("#1D4ED8", "#60A5FA"), // blue
			c("#7E22CE", "#C084FC"), // violet
			c("#C2410C", "#FB923C"), // orange
			c("#0F766E", "#2DD4BF"), // teal
		},
	}
}

// assignKinds gives the kinds in rows their colours in the order they first
// appear, so up to len(kinds) different kinds never share a colour.
func (th *theme) assignKinds(rows []Row) {
	th.kindIndex = map[string]int{}
	for _, r := range rows {
		if _, ok := th.kindIndex[r.Kind]; !ok {
			th.kindIndex[r.Kind] = len(th.kindIndex) % len(th.kinds)
		}
	}
}

// kindColor is the colour of a kind of server: its assigned colour, or one
// picked from a hash of its name. The hash, which stays the same from run to
// run, covers a theme whose kinds were not assigned.
func (th theme) kindColor(kind string) color.Color {
	if i, ok := th.kindIndex[kind]; ok {
		return th.kinds[i]
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(kind))
	return th.kinds[h.Sum32()%uint32(len(th.kinds))]
}

// styleCell styles one cell's text after it has been cut to width.
func (th theme) styleCell(f field, text string, r Row) string {
	if text == "" {
		return ""
	}
	switch f {
	case fPort:
		return th.port.Render(text)
	case fPID:
		return th.pid.Render(text)
	case fStatus:
		return th.status.Render(text)
	case fKind:
		return lipgloss.NewStyle().Foreground(th.kindColor(r.Kind)).Render(text)
	case fURL:
		// OSC 8 link: a cut URL still opens the full address in terminals
		// that support links, and prints as plain text in the others.
		return th.url.Hyperlink(r.URL).Render(text)
	case fNetwork:
		return th.network.Hyperlink(r.Network).Render(text)
	case fTitle:
		return th.title.Render(text)
	default:
		return th.dir(text)
	}
}

// dir dims the parent folders and makes the last folder, the project, bold.
// Both separators count, so Windows paths split the same way.
func (th theme) dir(p string) string {
	i := strings.LastIndexAny(p, `/\`)
	if i < 0 || i == len(p)-1 {
		return th.dirBase.Render(p)
	}
	return th.dirParent.Render(p[:i+1]) + th.dirBase.Render(p[i+1:])
}

// table draws the rows as a bordered table with the given columns and
// widths. Each value is cut to its column's width before it is styled, so
// Lip Gloss never wraps a cell onto a second line.
func (th theme) table(rows []Row, cols []column, ws []int) string {
	heads := make([]string, len(cols))
	for i, c := range cols {
		heads[i] = c.head
	}
	cells := make([][]string, len(rows))
	for ri, r := range rows {
		cells[ri] = make([]string, len(cols))
		for ci, c := range cols {
			cells[ri][ci] = th.styleCell(c.field, cut(r.get(c.field), ws[ci], c.trunc), r)
		}
	}
	cell := lipgloss.NewStyle().Padding(0, 1)
	header := cell.Inherit(th.header)
	t := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(th.border).
		Headers(heads...).
		Rows(cells...).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return header
			}
			return cell
		})
	return t.Render()
}

// cards prints each server as a short block, for terminals too narrow for
// a table. A bar in the colour of the server's kind runs down its left side:
//
//	:3000  Next.js  pid 4242
//	┃ http://localhost:3000
//	┃ http://192.168.1.20:3000
//	┃ ~/Dev/app
func (th theme) cards(rows []Row, width int) string {
	type part struct {
		text  string
		style lipgloss.Style
	}
	var out []string
	for _, r := range rows {
		parts := []part{{":" + r.Port, th.port}}
		if r.Kind != "" {
			parts = append(parts, part{r.Kind, lipgloss.NewStyle().Bold(true).Foreground(th.kindColor(r.Kind))})
		}
		if r.PID != "" {
			parts = append(parts, part{"pid " + r.PID, th.pid})
		}
		if r.Status != "" {
			parts = append(parts, part{r.Status, th.status})
		}
		// The head line takes the parts in order while they fit, cutting
		// the last one that only partly fits and dropping the rest.
		var head strings.Builder
		used := 0
		for j, p := range parts {
			sep := ""
			if j > 0 {
				sep = "  "
			}
			room := width - used - Width(sep)
			if room <= 0 {
				break
			}
			text := TruncRight(p.text, room)
			head.WriteString(sep + p.style.Render(text))
			used += Width(sep) + Width(text)
		}

		room := max(width-2, 1) // the bar and one space
		var body []string
		for _, f := range []struct {
			field field
			text  string
			mode  truncMode
		}{
			{fURL, r.URL, truncRight},
			{fNetwork, r.Network, truncRight},
			{fTitle, r.Title, truncRight},
			{fDir, r.Dir, truncLeft},
		} {
			if f.text != "" {
				body = append(body, th.styleCell(f.field, cut(f.text, room, f.mode), r))
			}
		}
		bar := lipgloss.NewStyle().
			Border(lipgloss.ThickBorder(), false, false, false, true).
			BorderForeground(th.kindColor(r.Kind)).
			PaddingLeft(1)
		out = append(out, head.String()+"\n"+bar.Render(strings.Join(body, "\n")))
	}
	return strings.Join(out, "\n\n")
}
