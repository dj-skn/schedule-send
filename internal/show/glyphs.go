package show

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// glyph is one character of styled text with the colour codes in force at it.
type glyph struct {
	r    rune
	code string
}

// glyphs reads text with colour codes in it.
func glyphs(s string) []glyph {
	var out []glyph
	code := ""
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "\x1b[") {
			if end := strings.IndexByte(s[i:], 'm'); end >= 0 {
				switch seq := s[i : i+end+1]; seq {
				case "\x1b[0m", "\x1b[m":
					code = ""
				default:
					code += seq
				}
				i += end + 1
				continue
			}
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		out = append(out, glyph{r, code})
		i += n
	}
	return out
}

// draw writes glyphs back as text, each run of one style with its codes.
func draw(g []glyph) string {
	var b strings.Builder
	code := ""
	for _, x := range g {
		if x.code != code {
			if code != "" {
				b.WriteString("\x1b[0m")
			}
			b.WriteString(x.code)
			code = x.code
		}
		b.WriteRune(x.r)
	}
	if code != "" {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// cells is how many columns text takes on a terminal.
func cells(g []glyph) int {
	n := 0
	for _, x := range g {
		n += runeCells(x.r)
	}
	return n
}

// wide are the characters a terminal draws two columns wide: East Asian ones
// and emoji.
var wide = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x1100, Hi: 0x115f, Stride: 1}, {Lo: 0x2e80, Hi: 0x303e, Stride: 1},
		{Lo: 0x3041, Hi: 0xa4cf, Stride: 1}, {Lo: 0xac00, Hi: 0xd7a3, Stride: 1},
		{Lo: 0xf900, Hi: 0xfaff, Stride: 1}, {Lo: 0xfe30, Hi: 0xfe6f, Stride: 1},
		{Lo: 0xff00, Hi: 0xff60, Stride: 1}, {Lo: 0xffe0, Hi: 0xffe6, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x1f300, Hi: 0x1f64f, Stride: 1}, {Lo: 0x1f680, Hi: 0x1f6ff, Stride: 1},
		{Lo: 0x1f900, Hi: 0x1faff, Stride: 1}, {Lo: 0x20000, Hi: 0x3fffd, Stride: 1},
	},
}

func runeCells(r rune) int {
	switch {
	case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		return 0
	case unicode.Is(wide, r):
		return 2
	}
	return 1
}

// fit cuts text to width columns, ending it in "…" when something was cut.
func fit(g []glyph, width int) []glyph {
	if cells(g) <= width {
		return g
	}
	n := 0
	for i, x := range g {
		if n += runeCells(x.r); n > width-1 {
			return append(g[:i:i], glyph{'…', x.code})
		}
	}
	return g
}

// breaks is where text starts each new row when it is wrapped to width
// columns: after a line break, else after the last space that fits, else
// inside a word longer than the row. The first is always 0.
func breaks(text []rune, width int) []int {
	starts := []int{0}
	n, space := 0, -1
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
			n, space = 0, -1
			continue
		}
		w := runeCells(text[i])
		if n+w > width && n > 0 && text[i] != ' ' {
			from := i
			if space >= starts[len(starts)-1] {
				from = space + 1
			}
			starts = append(starts, from)
			n, space = 0, -1
			for _, r := range text[from:i] {
				n += runeCells(r)
			}
		}
		if text[i] == ' ' {
			space = i
		}
		n += w
	}
	return starts
}

// wrapped is styled text on rows of at most width columns.
func wrapped(s string, width int) []string {
	g := glyphs(s)
	text := make([]rune, len(g))
	for i, x := range g {
		text[i] = x.r
	}
	starts := breaks(text, width)
	rows := make([]string, len(starts))
	for i, from := range starts {
		to := len(g)
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		row := g[from:to]
		for len(row) > 0 && (row[len(row)-1].r == ' ' || row[len(row)-1].r == '\n') {
			row = row[:len(row)-1]
		}
		rows[i] = draw(row)
	}
	return rows
}
