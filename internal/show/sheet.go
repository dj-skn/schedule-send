package show

import (
	"slices"
	"strings"

	"github.com/dj-skn/schedule-send/internal/term"
	"github.com/dj-skn/schedule-send/internal/when"
)

// Sheet is the plugin's screen: the pane it was opened on stays in view,
// dimmed, and below its last line a sheet asks what to send and when. The
// times are a list with one always chosen, so what Enter does is on screen
// before it is pressed.
type Sheet struct {
	Title   string
	Tag     string   // set apart after the title, such as "dry run"
	Target  string   // who it is for, at the right of the title's rule
	Facts   []string // what to know first, styled, such as a usage limit
	Message Entry
	Times   []TimeRow
	Chosen  int    // the time chosen, an index into Times
	Note    string // about the chosen time or the last Enter, styled
	Hints   [][2]string

	// End replaces everything under the rule with how the run came out.
	End []string
}

// Entry is a place to type.
type Entry struct {
	Text  []rune
	At    int    // the cursor, as an index into Text
	Empty string // what stands there, dim, while nothing is typed
	Fixed bool   // Empty is what is sent; nothing can be typed
}

// TimeRow is a time to choose: a name for it, or a place to type one, then
// the time and how far off it is.
type TimeRow struct {
	Label, Clock, Delay string
	Entry               *Entry
}

// Frame is a drawn screen: one line per row of the terminal, and where the
// cursor goes, counted from 0; CursorRow is -1 when there is none.
type Frame struct {
	Lines                []string
	CursorRow, CursorCol int
}

const (
	sheetIndent  = 2 // columns left of the sheet's text
	marker       = 2 // columns of "❯ " and "● "
	labelCells   = 22
	clockCells   = 10
	messageRows  = 6  // the most rows a long message takes before it scrolls
	delayFrom    = 50 // the narrowest pane that has room for how far off a time is
	SheetMinCols = 24 // below these a sheet cannot be used
	SheetMinRows = 5

	wholeFrom = 70  // the drop from which rows that share it go together: a fact's
	gapDrop   = 100 // an empty row's, the first to go
)

// sheetRow is a line of the sheet. In a short pane the rows with the highest
// drop go first, the lowest of equals before the ones above it.
type sheetRow struct {
	text   string
	drop   int
	cursor int // the cursor's column on it, or -1
}

// Draw lays the sheet out on a pane of cols by rows, over behind, which is
// the text of the pane it was opened on.
func (s Sheet) Draw(c term.Colors, cols, rows int, behind []string) Frame {
	body := s.body(c, cols)
	for len(body) > rows {
		worst := 0
		for i, r := range body {
			if r.drop >= body[worst].drop {
				worst = i
			}
		}
		if drop := body[worst].drop; drop >= wholeFrom && drop < gapDrop {
			// Half of a wrapped fact would say something else.
			body = slices.DeleteFunc(body, func(r sheetRow) bool { return r.drop == drop })
			continue
		}
		body = slices.Delete(body, worst, worst+1)
	}

	// What the pane shows keeps its place while it fits above the sheet;
	// otherwise its last lines stay, which is where the agent stopped.
	above := backdrop(behind)
	if c.Dim == "" {
		above = nil // it could not be told from the sheet
	}
	room := rows - len(body)
	top := min(len(above)+1, room)
	if len(above) == 0 {
		top = room
	}
	above = above[max(0, len(above)-top):]

	f := Frame{Lines: make([]string, rows), CursorRow: -1}
	for i, l := range above {
		f.Lines[i] = c.Dim + draw(cut(glyphs(l), cols)) + c.Reset
	}
	for i, r := range body {
		f.Lines[top+i] = r.text
		if r.cursor >= 0 {
			f.CursorRow, f.CursorCol = top+i, r.cursor
		}
	}
	return f
}

// backdrop is a pane's text without the blank rows under it.
func backdrop(lines []string) []string {
	out := make([]string, len(lines))
	last := 0
	for i, l := range lines {
		if out[i] = strings.TrimRight(l, " \r"); out[i] != "" {
			last = i + 1
		}
	}
	return out[:last]
}

func (s Sheet) body(c term.Colors, cols int) []sheetRow {
	p := palette(c)
	pad := strings.Repeat(" ", sheetIndent)
	inner := cols - 2*sheetIndent
	var out []sheetRow
	add := func(text string, drop int) { out = append(out, sheetRow{text, drop, -1}) }
	gap := func() { add("", gapDrop) }

	add(s.rule(p, cols), 25)
	gap()
	if len(s.End) > 0 {
		for i, l := range s.End {
			for j, row := range wrapped(l, inner) {
				add(pad+row, i+j)
			}
		}
		gap()
		return out
	}
	for i, fact := range s.Facts {
		for _, row := range wrapped(fact, inner) {
			add(pad+row, wholeFrom+min(i, gapDrop-wholeFrom-1))
		}
	}
	if len(s.Facts) > 0 {
		gap()
	}

	typing := s.Chosen < len(s.Times) && s.Times[s.Chosen].Entry != nil
	out = append(out, s.Message.rows(p, pad, inner, !typing)...)
	gap()
	for i, t := range s.Times {
		row := t.row(p, inner, i == s.Chosen)
		row.text = pad + row.text
		if row.cursor >= 0 {
			row.cursor += sheetIndent
		}
		if i != s.Chosen {
			row.drop = 50 + max(i-s.Chosen, s.Chosen-i)
		}
		out = append(out, row)
	}
	// The sheet ends with an empty row, which makes room for the note, so the
	// list does not move when one comes.
	if s.Note != "" {
		for _, row := range wrapped(s.Note, inner-marker) {
			add(pad+strings.Repeat(" ", marker)+row, 10)
		}
	}
	gap()
	add(pad+hints(p, s.Hints, inner), 20)
	if s.Note == "" {
		gap()
	}
	return out
}

// rule is the sheet's top edge, with its title and who it is for.
func (s Sheet) rule(p palette, cols int) string {
	line := func(n int) string { return p.cyan(strings.Repeat("─", max(0, n))).s }
	title := p.paint(p.Bold, s.Title).s
	if s.Tag != "" {
		title += p.dim(" · ").s + p.yellow(s.Tag).s
	}
	used := 2 + 1 + cells(glyphs(title)) + 1
	if fill := cols - used - 1 - cells(glyphs(s.Target)) - 1 - 2; s.Target != "" && fill >= 2 {
		return line(2) + " " + title + " " + line(fill) + " " + p.dim(s.Target).s + " " + line(2)
	}
	return draw(cut(glyphs(line(2)+" "+title+" "+line(cols-used)), cols))
}

// rows is the message as it is typed, wrapped, with a marker before its first
// row. A long one shows the rows around the cursor.
func (e Entry) rows(p palette, pad string, width int, focused bool) []sheetRow {
	mark := p.cyan("❯").s + " "
	if !focused {
		mark = p.dim("❯").s + " "
	}
	if len(e.Text) == 0 {
		text := p.dim(e.Empty).s
		if e.Fixed {
			text = e.Empty
		}
		r := sheetRow{text: pad + mark + draw(fit(glyphs(text), width-marker)), cursor: -1}
		if focused && !e.Fixed {
			r.cursor = sheetIndent + marker
		}
		return []sheetRow{r}
	}
	// One column stays free for the cursor after a full row.
	starts := breaks(e.Text, width-marker-1)
	at := 0
	for at+1 < len(starts) && starts[at+1] <= e.At {
		at++
	}
	var out []sheetRow
	first := min(max(0, at-messageRows+1), max(0, len(starts)-messageRows))
	for i := first; i < min(len(starts), first+messageRows); i++ {
		to := len(e.Text)
		if i+1 < len(starts) {
			to = starts[i+1]
		}
		lead := strings.Repeat(" ", marker)
		switch {
		case i == 0:
			lead = mark
		case i == first:
			lead = p.dim("⋮").s + " "
		}
		text := strings.TrimSuffix(string(e.Text[starts[i]:to]), "\n")
		r := sheetRow{text: pad + lead + text, drop: 30, cursor: -1}
		if i == at {
			r.drop = 0
			if focused {
				r.cursor = min(sheetIndent+width, sheetIndent+marker+cells(glyphs(string(e.Text[starts[i]:e.At]))))
			}
		}
		out = append(out, r)
	}
	return out
}

// row is one time of the list, width columns at most, from its left edge.
func (t TimeRow) row(p palette, width int, chosen bool) sheetRow {
	r := sheetRow{cursor: -1}
	mark, label := p.dim("○").s, t.Label
	clock, delay := p.dim(t.Clock).s, p.dim(t.Delay).s
	if chosen {
		mark, label = p.cyan("●").s, p.paint(p.Bold, t.Label).s
		clock = p.paint(p.Bold, t.Clock).s
	}
	if sheetIndent*2+width < delayFrom {
		delay = ""
	}
	labels := min(labelCells, max(8, width-marker-clockCells))
	if t.Entry != nil {
		var col int
		label, col = t.Entry.line(p, labels, chosen)
		if chosen {
			r.cursor = marker + col
		}
	}
	text := mark + " " + fill(fit(glyphs(label), labels), labels)
	if clock != "" {
		text += strings.Repeat(" ", max(1, clockCells-cells(glyphs(clock)))) + clock
	}
	if delay != "" {
		text += "   " + delay
	}
	r.text = draw(fit(glyphs(text), width))
	return r
}

// line is a one-line entry width columns wide, and the cursor's column in it.
// A longer text shows the part around the cursor.
func (e Entry) line(p palette, width int, chosen bool) (string, int) {
	if len(e.Text) == 0 {
		return p.dim(e.Empty).s, 0
	}
	from := 0
	for cells(glyphs(string(e.Text[from:e.At]))) > width-1 {
		from++
	}
	text := string(e.Text[from:])
	if chosen {
		return p.paint(p.Bold, text).s, cells(glyphs(string(e.Text[from:e.At])))
	}
	return p.dim(text).s, 0
}

func fill(g []glyph, width int) string {
	return draw(g) + strings.Repeat(" ", max(0, width-cells(g)))
}

// cut is fit without the "…", for the pane behind, which is only cut off by
// its edge.
func cut(g []glyph, width int) []glyph {
	n := 0
	for i, x := range g {
		if n += runeCells(x.r); n > width {
			return g[:i]
		}
	}
	return g
}

// hints is what the keys do, as many as fit, in their order.
func hints(p palette, keys [][2]string, width int) string {
	var line []glyph
	for _, k := range keys {
		next := glyphs(k[0] + " " + p.dim(k[1]).s)
		if len(line) > 0 {
			next = append(glyphs("   "), next...)
		}
		if cells(line)+cells(next) > width {
			break
		}
		line = append(line, next...)
	}
	return draw(line)
}

// Who names the target as the sheet does.
func (r Report) Who() string {
	if r.Kind == "agent" {
		return r.Agent + " · " + r.Pane
	}
	return "pane " + r.Pane
}

// SheetEnd is the receipt: what is sent and when.
func (s Scheduled) SheetEnd(c term.Colors, now int64) []string {
	p := palette(c)
	what := p.sent(s.Message, s.Keys).s + " at " + p.paint(p.Bold, Clock(s.RunAt, now)).s +
		p.dim(", in "+when.Delay(s.RunAt-now)).s
	if s.DryRun {
		return []string{p.dim("○").s + " Would send " + what, p.dim("  A dry run: nothing was scheduled.").s}
	}
	return []string{p.green("✓").s + " Sends " + what}
}

// SheetWarnings are what to know of a send beside its receipt.
func SheetWarnings(c term.Colors, warnings []string) []string {
	var out []string
	for _, w := range warnings {
		out = append(out, palette(c).yellow(w).s)
	}
	return out
}

// SheetFailure is why a run stopped.
func SheetFailure(c term.Colors, msg string) []string {
	return []string{palette(c).red("✗").s + " " + msg}
}

// SheetClose says how to leave a sheet that waits.
func SheetClose(c term.Colors) string { return palette(c).dim("any key closes this").s }

// SheetProblem is why Enter did nothing, and SheetCaution something to
// consider before pressing it.
func SheetProblem(c term.Colors, msg string) string { return palette(c).red(msg).s }

func SheetCaution(c term.Colors, msg string) string { return palette(c).yellow(msg).s }
