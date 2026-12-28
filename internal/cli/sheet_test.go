package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dj-skn/schedule-send/internal/job"
	"github.com/dj-skn/schedule-send/internal/limit"
	"github.com/dj-skn/schedule-send/internal/when"
)

// overlay runs the command as the plugin does, with keys typed on a terminal
// of 80 by 24, and returns its status and the last screen it drew.
func (h *harness) overlay(keys string, args ...string) (status int, screen string) {
	h.a.openTTY = func() (io.ReadWriteCloser, error) {
		return fakeTTY{strings.NewReader(keys), h.tty}, nil
	}
	if h.a.ttySize == nil {
		h.a.ttySize = func() (int, int) { return 80, 24 }
	}
	status = h.a.main(append([]string{"--overlay"}, args...))
	frames := strings.Split(h.tty.String(), "\x1b[1;1H")
	return status, frames[len(frames)-1]
}

// stored is the one send the run left behind.
func (h *harness) stored(t *testing.T) (job.State, string) {
	t.Helper()
	files := h.a.paths.StateFiles()
	if len(files) != 1 {
		t.Fatalf("%d sends stored, want 1\n%s", len(files), h.stderr)
	}
	s, err := job.Load(files[0])
	if err != nil {
		t.Fatal(err)
	}
	msg, _ := os.ReadFile(strings.TrimSuffix(files[0], ".json") + ".msg")
	return s, string(msg)
}

func has(t *testing.T, screen string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(screen, w) {
			t.Errorf("the screen lacks %q:\n%s", w, screen)
		}
	}
}

func TestOverlayArmsWhatIsChosen(t *testing.T) {
	for _, tc := range []struct {
		name, keys, pane string
		args             []string
		at, message      string
	}{
		{"Enter alone resumes after the reset", "\r", "wB:p1", nil, "2026-10-03 16:01:00", "resume"},
		{"typing goes to the message while arrows choose", "check \x1b[Bthe build\r", "wB:p1", nil, "2026-10-03 16:22:00", "check the build"},
		{"Up from the first time goes to the typed one", "\x1b[A16:30\r", "wB:p1", nil, "2026-10-03 16:30:00", "resume"},
		{"Tab goes to a typed time and back", "\t18:00\tlater\x1b[A\r", "wB:p1", nil, "2026-10-03 18:00:00", "later"},
		{"Tab back keeps the time chosen before", "\x1b[B\t18:00\t\r", "wB:p1", nil, "2026-10-03 16:22:00", "resume"},
		{"a pasted line break is not Enter", "\x1b[200~one\r\ntwo\x1b[201~\r", "wB:p1", nil, "2026-10-03 16:01:00", "one\ntwo"},
		{"a time given with the message set aside", "\r", "wB:p1", []string{"--message", "continue"}, "2026-10-03 16:01:00", "continue"},
		{"a typed message replaces the one given", "go on\r", "wB:p1", []string{"--message", "continue"}, "2026-10-03 16:01:00", "go on"},
		{"a shell gets a command, in 15 minutes", "make test\r", "wB:p2", []string{"--allow-self"}, "2026-10-03 15:37:00", "make test"},
		{"a refused Enter leaves the rest to go on with", "\tnonsense\r\x1516:30\r", "wB:p1", nil, "2026-10-03 16:30:00", "resume"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil)
			status, screen := h.overlay(tc.keys, append([]string{"--pane", tc.pane}, tc.args...)...)
			if status != 0 {
				t.Fatalf("status %d\n%s\n%s", status, screen, h.stderr)
			}
			s, msg := h.stored(t)
			if s.At != tc.at || msg != tc.message || s.PaneID != tc.pane {
				t.Errorf("armed %q for %s at %s, want %q at %s", msg, s.PaneID, s.At, tc.message, tc.at)
			}
			has(t, screen, "✓ Sends \""+firstLine(tc.message)+"\"", " at "+tc.at[11:16])
			if h.stdout.Len()+h.stderr.Len() != 0 {
				t.Errorf("printed beside the overlay: %s%s", h.stdout, h.stderr)
			}
		})
	}
}

func TestOverlayCancels(t *testing.T) {
	for _, key := range []string{"\x1b", "\x03"} {
		h := newHarness(t, nil)
		if status, screen := h.overlay("a message"+key, "--pane", "wB:p1"); status != 130 {
			t.Errorf("%q: status %d\n%s", key, status, screen)
		}
		if n := len(h.a.paths.StateFiles()); n != 0 {
			t.Errorf("%q: %d sends stored", key, n)
		}
		if !strings.HasSuffix(h.tty.String(), "\x1b[?1049l") {
			t.Errorf("%q: the terminal is not handed back", key)
		}
	}
}

func TestOverlayShowsWhatIsKnown(t *testing.T) {
	h := newHarness(t, nil)
	h.overlay("", "--pane", "wB:p1")
	screen := h.tty.String()
	has(t, screen, "Schedule a send", "claude · wB:p1", "resets Sat 16:00", "❯ resume",
		"● when its limit resets", "16:01   in 39m", "○ in 1 hour", "tomorrow morning", "enter schedule for 16:01")
	// Both come before the reset, when a send would not get through.
	for _, gone := range []string{"in 15 minutes", "in 30 minutes"} {
		if strings.Contains(screen, gone) {
			t.Errorf("offers a send %s, before the reset", gone)
		}
	}
}

func TestOverlayRefusals(t *testing.T) {
	for _, tc := range []struct{ name, keys, pane, want string }{
		{"no time typed", "\t\r", "wB:p1", "Type a time first, like 18:30, +45, Sep 27 1am."},
		{"an unreadable time", "\tsoonish\r", "wB:p1", "Could not read “soonish” as a time."},
		{"a time that has passed", "\t2026-10-03 09:00\r", "wB:p1", "Sat 09:00 has already passed."},
		{"no command for a shell", "\r", "wB:p2", "Type the command to run first."},
		{"before the reset, a caution", "\t15:40", "wB:p1", "That is before the limit resets"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil)
			_, screen := h.overlay(tc.keys, "--pane", tc.pane, "--allow-self")
			// The input ends there, which shows on the last screen; the note is
			// on one before it.
			has(t, h.tty.String(), tc.want)
			if n := len(h.a.paths.StateFiles()); n != 0 {
				t.Errorf("%d sends stored\n%s", n, screen)
			}
		})
	}
}

func TestOverlayRefusesATakenTime(t *testing.T) {
	h := newHarness(t, nil)
	if status, screen := h.overlay("\r", "--pane", "wB:p1"); status != 0 {
		t.Fatal(screen)
	}
	h2 := newHarness(t, nil)
	h2.a.paths = h.a.paths
	h2.overlay("\r", "--pane", "wB:p1")
	has(t, h2.tty.String(), "It already has a send at 16:01. Choose another time.")
	h2.stored(t)
}

func TestOverlayHoldsAFailure(t *testing.T) {
	h := newHarness(t, nil)
	status, screen := h.overlay("x", "--pane", "wZ:p9")
	if status != 1 {
		t.Errorf("status %d", status)
	}
	has(t, screen, "✗ No such pane: wZ:p9", "any key closes this")

	// One that comes after Enter.
	h = newHarness(t, nil)
	file := filepath.Join(h.dir, "file")
	os.WriteFile(file, nil, 0o644)
	h.a.paths.StateDir = filepath.Join(file, "state")
	status, screen = h.overlay("\r", "--pane", "wB:p1")
	if status != 1 {
		t.Errorf("status %d", status)
	}
	has(t, screen, "✗ Could not", "any key closes this")
}

func TestOverlayLeavesTheRestToThePlainQuestions(t *testing.T) {
	small := func(h *harness) { h.a.ttySize = func() (int, int) { return 20, 24 } }
	for _, tc := range []struct {
		name  string
		setup func(*harness)
		args  []string
	}{
		{"no pane given", nil, nil},
		{"JSON asked for", nil, []string{"--pane", "wB:p1", "--json"}},
		{"an unknown option", nil, []string{"--pane", "wB:p1", "--bogus"}},
		{"too narrow a terminal", small, []string{"--pane", "wB:p1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, nil)
			if tc.setup != nil {
				tc.setup(h)
			}
			if status, screen := h.overlay("\r", tc.args...); status != noOverlay {
				t.Errorf("status %d, want %d\n%s", status, noOverlay, screen)
			}
			if n := len(h.a.paths.StateFiles()); n != 0 {
				t.Errorf("%d sends stored", n)
			}
		})
	}
}

func TestOverlayDryRunSaysSo(t *testing.T) {
	h := newHarness(t, nil)
	status, screen := h.overlay("\r", "--pane", "wB:p1", "--dry-run")
	if status != 0 || len(h.a.paths.StateFiles()) != 0 {
		t.Errorf("status %d, %d sends stored", status, len(h.a.paths.StateFiles()))
	}
	has(t, screen, "dry run", `Would send "resume" at 16:01`, "nothing was scheduled")
}

func TestOverlayWithATimeGivenAsksNothing(t *testing.T) {
	h := newHarness(t, nil)
	status, screen := h.overlay("", "--pane", "wB:p1", "--at", "15:40", "--message", "hi")
	if status != 0 {
		t.Fatalf("status %d\n%s", status, screen)
	}
	// It comes before the reset, so the receipt waits with a warning.
	has(t, screen, `✓ Sends "hi" at 15:40`, "comes before the", "any key closes this")
	h.stored(t)
}

func TestSlots(t *testing.T) {
	newHarness(t, nil) // for its time zone
	at := func(s string) int64 {
		v, ok := when.Resolve(s, 0)
		if !ok {
			t.Fatal(s)
		}
		return v
	}
	now := at("2026-10-03 15:22")
	for _, tc := range []struct {
		name     string
		st       limit.Status
		proposed int64
		fromNow  bool
		now      int64
		want     string
	}{
		{"no limit", limit.Status{}, 0, false, now,
			"in 15 minutes 15:37, in 30 minutes 15:52, in 1 hour 16:22, in 2 hours 17:22, tomorrow morning 09:00"},
		{"held till a reset", limit.Status{State: limit.Limited, Reset: now + 5400}, now + 5460, false, now,
			"when its limit resets 16:53, in 2 hours 17:22, tomorrow morning 09:00"},
		{"held for days", limit.Status{State: limit.Limited, Reset: at("2026-10-06 11:00")}, at("2026-10-06 11:01"), false, now,
			"when its limit resets 11:01, Wednesday morning 09:00"},
		{"held, but perhaps no longer", limit.Status{State: limit.Limited, Reset: now + 5400, Unconfirmed: true}, now + 5460, false, now,
			"when its limit resets 16:53, in 15 minutes 15:37, in 30 minutes 15:52, in 1 hour 16:22, in 2 hours 17:22, tomorrow morning 09:00"},
		{"a limit seen elsewhere", limit.Status{State: limit.Account, Reset: now + 5400}, now + 5460, false, now,
			"when the limit resets 16:53, in 2 hours 17:22, tomorrow morning 09:00"},
		{"a limit just over", limit.Status{State: limit.Over}, now + 60, true, now,
			"in 1 minute 15:23, in 15 minutes 15:37, in 30 minutes 15:52, in 1 hour 16:22, in 2 hours 17:22, tomorrow morning 09:00"},
		{"at night", limit.Status{}, 0, false, at("2026-10-03 01:10"),
			"in 15 minutes 01:25, in 30 minutes 01:40, in 1 hour 02:10, in 2 hours 03:10, this morning 09:00"},
	} {
		var got []string
		for _, s := range slots(tc.st, tc.proposed, tc.fromNow, tc.now) {
			got = append(got, s.label+" "+when.Format(s.at(tc.now), when.Minute))
		}
		if g := strings.Join(got, ", "); g != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, g, tc.want)
		}
	}
}
