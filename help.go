// The help screen. It is drawn by hand, not by the flag package, so it can
// carry the wordmark and the same colours as the table.

package main

import (
	"fmt"
	"image/color"
	"io"
	"os"
	"runtime"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/jv-k/webports/internal/brand"
)

// homepage is the project page the help screen links to.
const homepage = "https://github.com/jv-k/webports"

// tagline is the paragraph under the version: what webports does, in two
// sentences.
const tagline = "Lists the HTTP and HTTPS servers listening on this machine. " +
	"It sends GET / to each listening TCP port and lists the ports that return a status below 400 or an HTML document."

// helpRow is one line of the help: a name (a command, flag or variable), an
// optional argument drawn fainter, and a description. A row with no text,
// as in USAGE, is printed on its own without a description column.
type helpRow struct{ name, arg, text string }

// helpSection is one block of the help under a coloured heading.
type helpSection struct {
	title string
	rows  []helpRow
	gray  bool // examples: a gray heading and gray text
}

// helpSections is the content of the help screen, in order. Keep it in step
// with the flags in parseFlags and the README.
var helpSections = []helpSection{
	{title: "USAGE", rows: []helpRow{
		{"webports", "[flags]", ""},
		{"webports update", "[--dry-run]", ""},
	}},
	{title: "COMMANDS", rows: []helpRow{
		{"update", "", "Update webports with the tool that installed it."},
	}},
	{title: "FLAGS", rows: []helpRow{
		{"-a, --all", "", "Also list ports that return only an error status, non-HTTP ports, and operating system servers."},
		{"    --json", "", "Print JSON instead of a table."},
		{"-w, --width", "N", "Lay out for N columns; 0 means no limit. The default is the terminal width."},
		{"-t, --timeout", "D", "Timeout for each port's request. The default is 800ms."},
		{"    --no-color", "", "Print without colour. NO_COLOR does the same."},
		{"-v, --version", "", "Print the version and exit."},
		{"-h, --help", "", "Show this help."},
	}},
	{title: "ENVIRONMENT", rows: []helpRow{
		{"WEBPORTS_THEME", "", "light or dark: the colour scheme to use, instead of querying the terminal's background colour."},
		{"WEBPORTS_NERD_FONT", "", "0 draws square headings, for terminals without a Nerd Font for the rounded ends."},
	}},
	{title: "EXAMPLES", gray: true, rows: []helpRow{
		{"webports", "", "List the web servers."},
		{"webports --all", "", "List every listening port."},
		{"webports --json", "", "Print JSON for a script."},
		{"webports update", "", "Update to the latest release."},
	}},
}

// writeHelp prints the help screen: the wordmark, the version, and each
// section with a coloured heading. Long descriptions wrap to the width.
func writeHelp(w io.Writer, width int, p colorprofile.Profile, dark bool) {
	ld := lipgloss.LightDark(dark)
	c := func(light, dark string) color.Color { return ld(lipgloss.Color(light), lipgloss.Color(dark)) }
	s := lipgloss.NewStyle
	rounded := os.Getenv("WEBPORTS_NERD_FONT") != "0"
	version := newPill(c("#FFFFFF", "#1B1830"), c("#6D28D9", "#B9A8FF"), p, rounded)
	heading := newPill(c("#FFFFFF", "#0B2530"), c("#0369A1", "#7DD3FC"), p, rounded)
	grayHeading := newPill(c("#FFFFFF", "#1A1A1A"), c("#6E6E6E", "#8A8A8A"), p, rounded)
	bold := s().Bold(true)
	faint := s().Foreground(c("#6B6B76", "#8A8A99"))
	gray := s().Foreground(c("#6E6E6E", "#8A8A8A")) // neutral, with no blue tint
	bullet := s().Foreground(c("#BE185D", "#F472B6"))

	if width <= 0 {
		width = 100 // no limit (a pipe): wrap at a width that still reads well
	}
	// The descriptions line up in one column for the whole screen. Its left
	// edge is after the widest name that has a description, so every
	// section matches. Descriptions wrap inside the rest of the width, but
	// never narrower than 24 columns.
	const indent, gap = 2, 2
	nameCol := 0
	for _, sec := range helpSections {
		for _, r := range sec.rows {
			if r.text != "" {
				nameCol = max(nameCol, lipgloss.Width(r.name+" "+r.arg))
			}
		}
	}
	nameCol += gap
	textWidth := max(width-indent-nameCol, 24)

	var b strings.Builder
	b.WriteString(brand.Render(dark) + "\n\n")
	b.WriteString(version.render("webports v"+versionString()) + "\n")
	b.WriteString(" " + bullet.Render("•") + " Homepage: " + homepage + "\n\n")
	b.WriteString(trimLines(faint.Width(min(width, 90)).PaddingLeft(indent).Render(tagline)) + "\n")

	for _, sec := range helpSections {
		h := heading
		if sec.gray {
			h = grayHeading
		}
		b.WriteString("\n" + h.render(sec.title) + "\n")
		for _, r := range sec.rows {
			name := bold.Render(r.name)
			if sec.gray {
				name = gray.Render(r.name)
			}
			left := name
			if r.arg != "" {
				left += " " + faint.Render(r.arg)
			}
			if r.text == "" {
				b.WriteString(strings.Repeat(" ", indent) + left + "\n")
				continue
			}
			pad := strings.Repeat(" ", max(nameCol-lipgloss.Width(left), gap))
			textStyle := s().Width(textWidth)
			if sec.gray {
				textStyle = textStyle.Inherit(gray)
			}
			// The first line follows the name; wrapped lines are indented
			// to the description column.
			lines := strings.Split(textStyle.Render(r.text), "\n")
			for i, l := range lines {
				l = strings.TrimRight(l, " ")
				if i == 0 {
					b.WriteString(strings.Repeat(" ", indent) + left + pad + l + "\n")
				} else {
					b.WriteString(strings.Repeat(" ", indent+nameCol) + l + "\n")
				}
			}
		}
	}
	b.WriteString("\n" + trimLines(faint.Width(min(width, 90)).Render("Tip: "+privilegeNote())) + "\n")
	// The colorprofile.Writer turns the true-colour styles into what the
	// terminal supports, or removes them all for a pipe.
	_, _ = io.WriteString(&colorprofile.Writer{Forward: w, Profile: p}, b.String())
}

// pill draws a label on a coloured background, such as a section heading.
type pill struct {
	body lipgloss.Style
	cap  lipgloss.Style // the rounded ends: the background colour as text
	// rounded draws the ends with the Powerline round caps U+E0B6 and
	// U+E0B4, which only Nerd Fonts have. Otherwise the label gets one
	// space of padding on each side, a square pill.
	rounded bool
}

// newPill makes a pill with text colour fg on background bg. Without
// colour, a rounded end would print as a bare glyph, so the pill is square.
func newPill(fg, bg color.Color, p colorprofile.Profile, rounded bool) pill {
	return pill{
		body:    lipgloss.NewStyle().Bold(true).Foreground(fg).Background(bg),
		cap:     lipgloss.NewStyle().Foreground(bg),
		rounded: rounded && p > colorprofile.ASCII,
	}
}

// render draws the pill around text.
func (pl pill) render(text string) string {
	if !pl.rounded {
		return pl.body.Padding(0, 1).Render(text)
	}
	return pl.cap.Render("\uE0B6") + pl.body.Render(text) + pl.cap.Render("\uE0B4")
}

// privilegeNote describes how to include other users' servers on this
// platform.
func privilegeNote() string {
	if runtime.GOOS == "windows" {
		return "Without Administrator rights, the command line and working folder of other users' processes cannot be read. " +
			"Run webports from an elevated terminal to include them."
	}
	return "Without root, process details are available for your own processes only. " +
		"Run webports with sudo to include other users' servers."
}

// usageError prints a short error and where to find the help.
func usageError(w io.Writer, format string, a ...any) {
	fmt.Fprintf(w, "webports: "+format+"\nRun 'webports --help' for usage.\n", a...)
}

// trimLines removes the spaces Lip Gloss pads each wrapped line with.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}
