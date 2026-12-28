package cli

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/dj-skn/schedule-send/internal/input"
	"github.com/dj-skn/schedule-send/internal/limit"
	"github.com/dj-skn/schedule-send/internal/show"
	"github.com/dj-skn/schedule-send/internal/term"
	"github.com/dj-skn/schedule-send/internal/when"
)

// noOverlay is the exit status of a run whose --overlay cannot be shown: no
// terminal or too small a one, or options that need another way of asking.
// It is also what a program too old to know the flag ends with, so the
// plugin asks the plain way after either.
const noOverlay = 2

// linger is how long the receipt stays before the overlay closes itself. A
// key closes it sooner.
const linger = 1800 * time.Millisecond

// sheet is the terminal a run under --overlay takes over: it draws every
// frame, and gets every key.
type sheet struct {
	tty      io.ReadWriteCloser
	c        term.Colors
	size     func() (cols, rows int)
	keys     <-chan []input.Press // closed at the end of the input
	resized  chan os.Signal
	restore  func()
	pause    time.Duration // linger, for isolated tests
	view     show.Sheet
	behind   []string // the text of the pane the overlay is on
	warnings []string // shown with the receipt
}

// openSheet takes over the terminal, or says why it cannot.
func (a *app) openSheet() error {
	tty, err := a.openTTY()
	if err != nil {
		return err
	}
	s := &sheet{
		tty: tty, c: term.ColorsFor(tty), size: a.ttySize, restore: func() {}, pause: linger,
		resized: make(chan os.Signal, 1),
	}
	f, real := tty.(*os.File)
	if s.size == nil && real {
		s.size = func() (int, int) { return term.Size(f.Fd()) }
	}
	cols, rows := 0, 0
	if s.size != nil {
		cols, rows = s.size()
	}
	if cols < show.SheetMinCols || rows < show.SheetMinRows {
		tty.Close()
		return fmt.Errorf("The terminal is too small for the overlay.")
	}
	if real {
		restore, err := term.Raw(f)
		if err != nil {
			tty.Close()
			return err
		}
		s.restore = restore
	}
	signal.Notify(s.resized, syscall.SIGWINCH)
	keys := make(chan []input.Press)
	s.keys = keys
	go func() {
		defer close(keys)
		var d input.Decoder
		buf := make([]byte, 4096)
		for {
			n, err := tty.Read(buf)
			if presses := d.Feed(buf[:n]); len(presses) > 0 {
				keys <- presses
			}
			if err != nil {
				return
			}
		}
	}()
	// The other screen, pastes marked as such, and long rows cut off at the
	// edge rather than wrapped.
	io.WriteString(tty, "\x1b[?1049h\x1b[?2004h\x1b[?7l\x1b[?25l\x1b[2J")
	a.sheet = s
	return nil
}

func (s *sheet) close() {
	signal.Stop(s.resized)
	io.WriteString(s.tty, "\x1b[?7h\x1b[?2004l\x1b[?25h\x1b[?1049l")
	s.restore()
	s.tty.Close()
}

// draw puts the sheet on the terminal, in one write.
func (s *sheet) draw() {
	cols, rows := s.size()
	if cols < 1 || rows < 1 {
		return
	}
	f := s.view.Draw(s.c, cols, rows, s.behind)
	var b strings.Builder
	b.WriteString("\x1b[?25l")
	for i, l := range f.Lines {
		fmt.Fprintf(&b, "\x1b[%d;1H%s\x1b[K", i+1, l)
	}
	if f.CursorRow >= 0 {
		fmt.Fprintf(&b, "\x1b[%d;%dH\x1b[?25h", f.CursorRow+1, f.CursorCol+1)
	}
	io.WriteString(s.tty, b.String())
}

// next draws the sheet and waits for keys, drawing again when the terminal
// changes size. ok is false at the end of the input, and once timeout is up
// when it is not nil.
func (s *sheet) next(timeout <-chan time.Time) (presses []input.Press, ok bool) {
	for {
		s.draw()
		select {
		case presses, ok = <-s.keys:
			return presses, ok
		case <-s.resized:
		case <-timeout:
			return nil, false
		}
	}
}

// done shows the receipt and lets the overlay close by itself, unless there
// is something to read beside it.
func (s *sheet) done(sched show.Scheduled, now int64) {
	s.view.End = sched.SheetEnd(s.c, now)
	if len(s.warnings) > 0 {
		s.hold(show.SheetWarnings(s.c, s.warnings))
		return
	}
	s.next(time.After(s.pause))
}

// fail shows why the run stopped, until a key is pressed. A cancelled run
// needs no telling.
func (s *sheet) fail(f failure) {
	if f.kind == "cancelled" {
		return
	}
	s.view.End = nil
	s.hold(show.SheetFailure(s.c, f.msg))
}

func (s *sheet) hold(lines []string) {
	if s.view.Title == "" {
		s.view.Title = sheetTitle
	}
	s.view.End = append(append(s.view.End, lines...), "", show.SheetClose(s.c))
	s.next(nil)
}

const sheetTitle = "Schedule a send"

// slot is a time the sheet offers. bare leaves out of its row what the label
// says already: how far off it is, or its day.
type slot struct {
	label string
	at    func(now int64) int64
	bare  bool
}

// slots are the times offered to a target: its limit's reset when it has
// one, then times from now and the next morning. While a reset is certain,
// only times after it are offered, as a send before it would not get through.
func slots(st limit.Status, proposed int64, fromNow bool, now int64) []slot {
	var out []slot
	earliest := now
	switch {
	case fromNow:
		out = append(out, slot{"in 1 minute", func(now int64) int64 {
			return when.UpToMinute(now + limitMargin)
		}, true})
	case proposed != 0:
		label := "when its limit resets"
		if st.State == limit.Account {
			label = "when the limit resets"
		}
		out = append(out, slot{label, func(int64) int64 { return proposed }, false})
		if !st.Unconfirmed {
			earliest = proposed
		}
	}
	for _, s := range []struct {
		label   string
		minutes int64
	}{{"in 15 minutes", 15}, {"in 30 minutes", 30}, {"in 1 hour", 60}, {"in 2 hours", 120}} {
		at := func(now int64) int64 { return when.UpToMinute(now + s.minutes*60) }
		if at(now) > earliest {
			out = append(out, slot{s.label, at, true})
		}
	}
	morning := nextMorning(earliest)
	label := when.Format(morning, "Monday") + " morning"
	switch days := show.DaysAhead(morning, now); {
	case days == 0:
		label = "this morning"
	case days == 1:
		label = "tomorrow morning"
	}
	return append(out, slot{label, func(int64) int64 { return morning }, true})
}

// nextMorning is the first 9:00 after epoch.
func nextMorning(epoch int64) int64 {
	t := time.Unix(epoch, 0).In(when.Loc)
	at := time.Date(t.Year(), t.Month(), t.Day(), 9, 0, 0, 0, when.Loc)
	if at.Unix() <= epoch {
		at = time.Date(t.Year(), t.Month(), t.Day()+1, 9, 0, 0, 0, when.Loc)
	}
	return at.Unix()
}

// typedExamples are the ways of typing a time that the sheet has room for.
const typedExamples = "18:30, +45, Sep 27 1am"

// form is what the sheet asks: a message and a time. Typing goes to the
// message, and Up and Down choose the time, so neither needs a way over to
// the other; on the last time, which is typed, typing goes there.
type form struct {
	a       *app
	report  show.Report
	slots   []slot
	message input.Field
	typed   input.Field
	chosen  int    // an index into slots, or len(slots) for the typed time
	preset  int    // the slot last chosen, which Tab goes back to
	problem string // why the last Enter did nothing
}

func (a *app) askOnSheet(report show.Report, proposed int64, fromNow bool) (int64, error) {
	s := a.sheet
	s.behind = a.h.Screen(a.tgt.Pane)
	q := &form{a: a, report: report, slots: slots(report.Limit, proposed, fromNow, a.now)}
	for {
		q.show(a.clock())
		presses, ok := s.next(nil)
		if !ok {
			return 0, die("No send time given.")
		}
		for _, p := range presses {
			at, done, err := q.press(p)
			if err != nil {
				return 0, err
			}
			if done {
				return at, nil
			}
		}
	}
}

func (q *form) typing() bool { return q.chosen == len(q.slots) }

func (q *form) choose(i int) {
	n := len(q.slots) + 1
	if q.chosen = (i + n) % n; !q.typing() {
		q.preset = q.chosen
	}
}

// press acts on a key. done is true once Enter took the time at.
func (q *form) press(p input.Press) (at int64, done bool, err error) {
	q.problem = ""
	switch p.Key {
	case input.Esc, input.Interrupt:
		return 0, false, cancelled()
	case input.Up:
		q.choose(q.chosen - 1)
	case input.Down:
		q.choose(q.chosen + 1)
	case input.Tab, input.BackTab:
		if q.typing() {
			q.choose(q.preset)
		} else {
			q.choose(len(q.slots))
		}
	case input.Enter:
		at, q.problem = q.submit(q.a.clock())
		return at, q.problem == "", nil
	default:
		switch {
		case q.typing():
			p.Text = strings.ReplaceAll(p.Text, "\n", " ")
			if p.Key != input.Newline {
				q.typed.Edit(p)
			}
		case q.a.o.keys == "":
			q.message.Edit(p)
		}
	}
	return 0, false, nil
}

// needsCommand reports whether nothing can be sent until a message is typed:
// "resume" would run as a command in a shell.
func (q *form) needsCommand() bool {
	return q.a.o.defaulted && !q.a.tgt.IsAgent() && strings.TrimSpace(q.message.String()) == ""
}

// submit is the chosen time, with the message taken over, or why it cannot be.
func (q *form) submit(now int64) (int64, string) {
	if q.needsCommand() {
		q.choose(q.preset)
		return 0, "Type the command to run first."
	}
	at, problem := q.time(now)
	if problem != "" {
		return 0, problem
	}
	if q.a.taken(at) {
		return 0, fmt.Sprintf("It already has a send at %s. Choose another time.", show.Clock(at, now))
	}
	if strings.TrimSpace(q.message.String()) != "" {
		q.a.o.message = q.message.String()
	}
	return at, ""
}

// time is the chosen time, or what is wrong with the one typed.
func (q *form) time(now int64) (at int64, problem string) {
	if !q.typing() {
		return q.slots[q.chosen].at(now), ""
	}
	at, _, problem = q.typedTime(now)
	return at, problem
}

// typedTime is the time typed, or why there is none: in two words for its
// row, and in full for when Enter is pressed on it.
func (q *form) typedTime(now int64) (at int64, short, problem string) {
	text := strings.TrimSpace(q.typed.String())
	if text == "" {
		return 0, "", "Type a time first, like " + typedExamples + "."
	}
	at, ok := when.Resolve(text, now)
	switch {
	case !ok:
		return 0, "no time yet", fmt.Sprintf("Could not read “%s” as a time. Try %s.", text, typedExamples)
	case at <= now:
		return 0, "has passed", show.Time(at, now) + " has already passed."
	}
	return at, "", ""
}

// show sets the sheet to what has been chosen and typed so far.
func (q *form) show(now int64) {
	a, c := q.a, q.a.sheet.c
	v := &a.sheet.view
	v.Title = sheetTitle
	if a.o.dryRun {
		v.Tag = "dry run"
	}
	v.Target = q.report.Who()
	v.Facts = q.report.Facts(c)
	if len(q.report.Queued) > 0 {
		v.Facts = append(v.Facts, show.QueuedLine(c, q.report.Queued, now))
	}

	v.Message = show.Entry{Text: q.message.Text, At: q.message.At, Empty: messageStandIn(a.o.message)}
	switch {
	case a.o.keys != "":
		v.Message = show.Entry{Empty: "keys: " + a.o.keys, Fixed: true}
	case a.o.defaulted && !a.tgt.IsAgent():
		v.Message.Empty = "a command, as this is a shell"
	}

	row := func(at int64) show.TimeRow {
		return show.TimeRow{Clock: show.Clock(at, now), Delay: "in " + when.Delay(at-now)}
	}
	v.Times, v.Chosen = nil, q.chosen
	for _, s := range q.slots {
		at := s.at(now)
		r := row(at)
		if s.bare {
			r = show.TimeRow{Clock: when.Format(at, when.Minute)}
		}
		r.Label = s.label
		v.Times = append(v.Times, r)
	}
	other := show.TimeRow{}
	if at, short, problem := q.typedTime(now); problem == "" {
		other = row(at)
	} else {
		other.Clock = short
	}
	other.Entry = &show.Entry{Text: q.typed.Text, At: q.typed.At, Empty: "another time"}
	if q.typing() {
		other.Entry.Empty = typedExamples
	}
	v.Times = append(v.Times, other)

	v.Note = ""
	at, problem := q.time(now)
	switch {
	case q.problem != "":
		v.Note = show.SheetProblem(c, q.problem)
	case problem == "" && q.tooEarly(at):
		v.Note = show.SheetCaution(c, "That is before the limit resets, so it may not get through.")
	}

	enter := "schedule"
	if problem == "" {
		enter += " for " + show.Clock(at, now)
	}
	tab := "type a time"
	if q.typing() {
		tab = "back to the message"
	}
	v.Hints = [][2]string{{"enter", enter}, {"esc", "cancel"}, {"↑↓", "time"}, {"tab", tab}}
}

// tooEarly reports whether at falls before a reset the target is held by.
func (q *form) tooEarly(at int64) bool {
	st := q.report.Limit
	return (st.State == limit.Limited || st.State == limit.Account) && !st.Unconfirmed && at < st.Reset
}

// messageStandIn is the message sent when none is typed, on one line.
func messageStandIn(message string) string {
	message = strings.TrimSuffix(message, "\n")
	if n := strings.Count(message, "\n"); n > 0 {
		return fmt.Sprintf("%s (+%d more)", firstLine(message), n)
	}
	return message
}
