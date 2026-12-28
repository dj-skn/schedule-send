package show

import (
	"strings"
	"testing"

	"github.com/dj-skn/schedule-send/internal/term"
)

// dimmed has only the code that tells the pane behind from the sheet, so the
// goldens stay readable.
var dimmed = term.Colors{Dim: "\x1b[2m", Reset: "\x1b[0m"}

func aSheet() Sheet {
	return Sheet{
		Title: "Schedule a send", Tag: "dry run", Target: "claude · wB:p1",
		Facts:   []string{"◷ hit its session limit · resets Sat 16:00, in 38m"},
		Message: Entry{Text: []rune("check the build"), At: 5, Empty: "resume"},
		Times: []TimeRow{
			{Label: "when its limit resets", Clock: "16:01", Delay: "in 39m"},
			{Label: "tomorrow morning", Clock: "09:00"},
			{Entry: &Entry{Empty: "another time"}},
		},
		Hints: [][2]string{{"enter", "schedule for 16:01"}, {"esc", "cancel"}, {"↑↓", "time"}, {"tab", "type a time"}},
	}
}

// screen is a frame as text, with █ at the cursor and no colour codes.
func screen(f Frame) string {
	var b strings.Builder
	for i, l := range f.Lines {
		var r []rune
		for _, g := range glyphs(l) {
			r = append(r, g.r)
		}
		if i == f.CursorRow {
			for len(r) <= f.CursorCol {
				r = append(r, ' ')
			}
			r[f.CursorCol] = '█'
		}
		b.WriteString(strings.TrimRight(string(r), " ") + "\n")
	}
	return b.String()
}

func compare(t *testing.T, got, want string) {
	t.Helper()
	if want = strings.TrimPrefix(want, "\n"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSheetUnderAShortScreen(t *testing.T) {
	f := aSheet().Draw(dimmed, 70, 18, []string{"● All done.", "", "❯", "", ""})
	compare(t, screen(f), `
● All done.

❯

── Schedule a send · dry run ─────────────────────── claude · wB:p1 ──

  ◷ hit its session limit · resets Sat 16:00, in 38m

  ❯ check█the build

  ● when its limit resets      16:01   in 39m
  ○ tomorrow morning           09:00
  ○ another time

  enter schedule for 16:01   esc cancel   ↑↓ time   tab type a time



`)
	if !strings.HasPrefix(f.Lines[0], dimmed.Dim) {
		t.Errorf("the pane behind is not dimmed: %q", f.Lines[0])
	}
}

func TestSheetKeepsTheEndOfAFullScreen(t *testing.T) {
	behind := []string{"one", "two", "three", "four", "five", "six"}
	s := aSheet()
	s.Facts = nil
	compare(t, screen(s.Draw(dimmed, 60, 13, behind)), `
four
five
six
── Schedule a send · dry run ───────────── claude · wB:p1 ──

  ❯ check█the build

  ● when its limit resets      16:01   in 39m
  ○ tomorrow morning           09:00
  ○ another time

  enter schedule for 16:01   esc cancel   ↑↓ time

`)
}

func TestSheetNoteDoesNotMoveTheList(t *testing.T) {
	s := aSheet()
	row := func(f Frame) int {
		for i, l := range f.Lines {
			if strings.Contains(l, "tomorrow morning") {
				return i
			}
		}
		return -1
	}
	before := row(s.Draw(dimmed, 70, 16, nil))
	s.Note = "It already has a send at 16:01."
	after := s.Draw(dimmed, 70, 16, nil)
	if row(after) != before || !strings.Contains(screen(after), "    It already has a send at 16:01.\n\n  enter ") {
		t.Errorf("the list moved from row %d:\n%s", before, screen(after))
	}
}

func TestSheetInAShortPaneKeepsWhatEnterNeeds(t *testing.T) {
	s := aSheet()
	s.Chosen = 1
	compare(t, screen(s.Draw(dimmed, 40, 5, []string{"behind"})), `
── Schedule a send · dry run ───────────
  ❯ check█the build
  ○ when its limit resets      16:01
  ● tomorrow morning           09:00
  enter schedule for 16:01
`)
}

func TestSheetTypedTime(t *testing.T) {
	s := aSheet()
	s.Chosen = 2
	s.Times[2] = TimeRow{Clock: "16:07", Delay: "in 45m", Entry: &Entry{Text: []rune("+45"), At: 3}}
	got := screen(s.Draw(dimmed, 70, 16, nil))
	if !strings.Contains(got, "  ● +45█                       16:07   in 45m\n") || !strings.Contains(got, "  ❯ check the build\n") {
		t.Errorf("the cursor is not in the typed time:\n%s", got)
	}
}

func TestSheetWrapsAMessage(t *testing.T) {
	s := aSheet()
	s.Facts = nil
	s.Message = Entry{Text: []rune("first line\nthen a sentence that needs two rows"), At: 11}
	got := screen(s.Draw(dimmed, 34, 16, nil))
	if !strings.Contains(got, "  ❯ first line\n    █hen a sentence that needs\n    two rows\n") {
		t.Errorf("wrapped wrong:\n%s", got)
	}
	s.Message = Entry{Text: []rune(strings.Repeat("line\n", 9) + "last"), At: 49}
	got = screen(s.Draw(dimmed, 34, 20, nil))
	if strings.Count(got, "line\n") != messageRows-1 || !strings.Contains(got, "  ⋮ line\n") || !strings.Contains(got, "    last█\n") {
		t.Errorf("a long message does not scroll to the cursor:\n%s", got)
	}
}

func TestSheetNeverOverflows(t *testing.T) {
	s := aSheet()
	s.Message.Text = []rune("日本語のメッセージ and a much-too-long-word-for-the-narrowest-of-panes 🚀")
	s.Message.At = len(s.Message.Text)
	s.Note = "Could not read “tomorow” as a time. Try 18:30, +45, Sep 27 1am."
	for cols := SheetMinCols; cols < 90; cols++ {
		for _, rows := range []int{SheetMinRows, 9, 16, 30} {
			f := s.Draw(dimmed, cols, rows, []string{strings.Repeat("界x", 50)})
			if len(f.Lines) != rows {
				t.Fatalf("%dx%d: %d lines", cols, rows, len(f.Lines))
			}
			for i, l := range f.Lines {
				if n := cells(glyphs(l)); n > cols {
					t.Fatalf("%dx%d: row %d takes %d columns: %q", cols, rows, i, n, l)
				}
			}
			if f.CursorRow < 0 || f.CursorCol >= cols {
				t.Fatalf("%dx%d: cursor at %d,%d", cols, rows, f.CursorRow, f.CursorCol)
			}
		}
	}
}

func TestWrappedKeepsColours(t *testing.T) {
	got := wrapped("\x1b[31mone two\x1b[0m three", 8)
	want := []string{"\x1b[31mone two\x1b[0m", "three"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}
