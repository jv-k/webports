// Package brand draws the webports wordmark: the name in box-drawing glyphs
// under a diagonal gradient, the same style as jv-k's other tools. The help
// screen prints it in the terminal, and cmd/wordmark draws it as an SVG for
// the README.
package brand

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Wordmark is "WEBPORTS", three rows of three cells per letter.
var Wordmark = [3]string{
	"╻ ╻┏━╸┏┓ ┏━┓┏━┓┏━┓╺┳╸┏━┓",
	"┃╻┃┣╸ ┣┻┓┣━┛┃ ┃┣┳┛ ┃ ┗━┓",
	"┗┻┛┗━╸┗━┛╹  ┗━┛╹┗╸ ╹ ┗━┛",
}

// Gradient stops: sky to violet to pink. The light stops are darker, so the
// wordmark reads on a white page.
var (
	StopsDark  = []string{"#7DD3FC", "#B9A8FF", "#F472B6"}
	StopsLight = []string{"#0369A1", "#6D28D9", "#BE185D"}
)

// Shift is how many columns each row's gradient starts to the right of the
// row above, which tilts the gradient into a diagonal.
const Shift = 2

// Stops returns the gradient stops for a dark or a light background.
func Stops(dark bool) []string {
	if dark {
		return StopsDark
	}
	return StopsLight
}

// Blend returns the colour at t, from 0 at the first stop to 1 at the last,
// as #rrggbb.
func Blend(stops []string, t float64) string {
	t = min(max(t, 0), 1)
	at := t * float64(len(stops)-1)
	i := min(int(at), len(stops)-2)
	a, b := rgb(stops[i]), rgb(stops[i+1])
	f := at - float64(i)
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f + 0.5) }
	return fmt.Sprintf("#%02x%02x%02x", mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B))
}

// rgb parses a "#rrggbb" colour. The stops are constants, so a parse error
// cannot happen and is ignored.
func rgb(hex string) color.RGBA {
	var c color.RGBA
	_, _ = fmt.Sscanf(strings.TrimPrefix(hex, "#"), "%02x%02x%02x", &c.R, &c.G, &c.B)
	return c
}

// span is the gradient's length in cells along its diagonal.
func span() float64 {
	cols := len([]rune(Wordmark[0]))
	return float64(max(cols-1+Shift*(len(Wordmark)-1), 1))
}

// Render returns the wordmark for the terminal, each cell in its colour.
func Render(dark bool) string {
	stops := Stops(dark)
	var b strings.Builder
	for y, row := range Wordmark {
		for x, cell := range []rune(row) {
			if cell == ' ' {
				b.WriteRune(cell)
				continue
			}
			// The cell's place along the diagonal, from 0 at the top left
			// to 1 at the bottom right, picks its colour.
			c := Blend(stops, float64(x+Shift*y)/span())
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Render(string(cell)))
		}
		if y < len(Wordmark)-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// arms lists, for each glyph, the strokes it draws from the cell's centre:
// l(eft), r(ight), u(p) and d(own).
var arms = map[rune]string{
	'┏': "rd", '┓': "ld", '┗': "ur", '┛': "ul", '━': "lr", '┃': "ud",
	'┣': "udr", '┫': "udl", '┳': "lrd", '┻': "lru",
	'╸': "l", '╺': "r", '╹': "u", '╻': "d",
}

// The picture's geometry, in SVG units.
const (
	cellW, cellH = 38.5, 63.5 // a cell's width and height
	stroke       = 14.0
	left, top    = 52.0, 55.0 // the first cell's centre
)

// SVG draws the wordmark as an SVG picture, each glyph as thick strokes,
// filled with the gradient for a dark or a light page.
func SVG(dark bool) string {
	stops := Stops(dark)
	rows := make([][]rune, len(Wordmark))
	for i, r := range Wordmark {
		rows[i] = []rune(r)
	}
	half := stroke / 2
	var rects []string
	for y, row := range rows {
		for x, cell := range row {
			cx, cy := left+float64(x)*cellW, top+float64(y)*cellH
			for _, arm := range arms[cell] {
				var rx, ry, rw, rh float64
				switch arm {
				case 'l':
					rx, ry, rw, rh = cx-cellW/2, cy-half, cellW/2+half, stroke
				case 'r':
					rx, ry, rw, rh = cx-half, cy-half, cellW/2+half, stroke
				case 'u':
					rx, ry, rw, rh = cx-half, cy-cellH/2, stroke, cellH/2+half
				case 'd':
					rx, ry, rw, rh = cx-half, cy-half, stroke, cellH/2+half
				}
				rects = append(rects, fmt.Sprintf(`<rect x="%g" y="%g" width="%g" height="%g"/>`, rx, ry, rw, rh))
			}
		}
	}

	// The gradient runs from the first cell's centre along the direction
	// in which a cell's place in it, (x + Shift*y) / span, grows.
	gx, gy := 1/cellW, Shift/cellH
	s := span() / (gx*gx + gy*gy)
	width := int(2*left + float64(len(rows[0])-1)*cellW + 0.5)
	height := int(2*top + float64(len(rows)-1)*cellH + 0.5)
	var stopTags []string
	for i, c := range stops {
		stopTags = append(stopTags, fmt.Sprintf(`<stop offset="%g" stop-color="%s"/>`, float64(i)/float64(len(stops)-1), c))
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">
<defs><linearGradient id="g" gradientUnits="userSpaceOnUse" x1="%g" y1="%g" x2="%g" y2="%g">
%s
</linearGradient></defs>
<g fill="url(#g)" shape-rendering="crispEdges">
%s
</g>
</svg>
`, width, height, width, height, left, top, left+s*gx, top+s*gy, strings.Join(stopTags, "\n"), strings.Join(rects, "\n"))
}
