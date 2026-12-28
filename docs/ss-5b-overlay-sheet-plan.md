# SS-5b: the overlay as a sheet

A second design for the plugin's overlay, built from the same commit as SS-5
(`ca2662e`) without its code, so the owner can compare the two and keep one.

**Status:** built on `ss-5b`, 2026-12-28. Not pushed or merged. Waiting for the
owner to choose between `ss-5` and `ss-5b`; the other branch is then dropped.

## What it is

The overlay covers the whole pane, and Herdr has no size setting for it. Instead
of a card on an empty screen, the program reads the pane's text, draws it
dimmed where it was, and puts the questions on a sheet below its last line. A
full screen keeps its last lines, which is where the agent stopped.

Typing goes to the message and the arrows choose the time, so neither needs a
way over to the other. One time is always chosen, and the bottom line names it:
"enter schedule for 16:01".

## Decisions, and what else was considered

None of these were in the request. Settled by the builder on 2026-12-28, open
to change.

| # | Decision | Instead of |
| --- | --- | --- |
| 1 | The pane stays in view, dimmed | An empty screen; the pane in full colour |
| 2 | The dimmed text is one grey | Its own colours, fainter; the panel would stand out less |
| 3 | The sheet follows the last line of text | Fixed to the bottom; centred |
| 4 | A full screen shows its end | Its top, unmoved, with the agent's last words covered |
| 5 | One rule across the top, no box | A frame around it; a filled background, which needs colours a theme may not have |
| 6 | Times are a list, always visible | Cycling through them in one field; typing only |
| 7 | One Enter, from anywhere | Enter to go on, then Enter to schedule |
| 8 | Arrows always choose the time, typing always goes to the message | Two fields and a focus to move |
| 9 | Without a limit, "in 15 minutes" is chosen to begin with | Nothing chosen, so Enter does nothing; 30 minutes |
| 10 | 15 and 30 minutes, 1 and 2 hours, 9:00 next morning | More times; times set in a file |
| 11 | Times before a certain reset are left out | Shown greyed out; shown with a warning |
| 12 | An earlier time typed by hand is allowed, with a warning | Refused |
| 13 | The bottom line names the time Enter takes | "enter schedule" |
| 14 | Filled and empty circles for the choice | An arrow; a bar across the row, which reads as where typing goes |
| 15 | The program's cyan as the only accent | Yellow, which already means a limit or a warning here; Herdr's accent, which would have to be read out of its config |
| 16 | "resume" stands in grey until something is typed | Typed in already, to be deleted first |
| 17 | `--message` in the args file replaces that stand-in | Fixed, with no way to change it for one send |
| 18 | A long message wraps, up to 6 rows | Scrolls sideways on one row |
| 19 | A pasted line break stays in the message; Alt-Enter types one | Taken as Enter, which would schedule half a message |
| 20 | The receipt is in the pane for 1.8 s | A Herdr toast (see below); waiting for a key every time |
| 21 | An error waits for a key | Closes with the rest |
| 22 | Cancelling closes at once | "Cancelled", shown first |
| 23 | The sheet shows no working directory | Agent, pane and directory; the pane is in view |
| 24 | "in 15 minutes" shows only its time | Also "in 16m", which is the rounding |
| 25 | In a short pane, empty rows go first, then facts, then times far from the chosen one | The plain questions |
| 26 | `--overlay` is a flag, and status 2 means "ask the plain way" | An environment variable and a file for the answer |
| 27 | The plugin script passes on herdr's path | The program looks for it, which would need a newer program too |
| 28 | Times are worked out again at each key | A clock that ticks |

## Found while building

- **Herdr says a toast was shown when it was not.** Toasts are off unless
  `[ui.toast] delivery` is set. With them off, `herdr notification show` still
  answers `"shown": true` (0.9.5, tried in a separate Herdr). A receipt in a
  toast can go missing with no way to tell, hence decision 20. The program's
  own notice of a failed job goes the same way.
- **The plugin could not find herdr** when its server's `PATH` lacks
  `~/.local/bin`; 0.1.3 has this too. Fixed in `plugin/prompt.sh`.

## Checks

- `tools/check`, `tools/plugin-smoke`, race tests of the new packages, and the
  parity cases for the help text and the picker.
- A separate Herdr 0.9.5 with its own configuration, a copy of the owner's
  settings, and a stand-in agent: the key to the sheet took about 50 ms; Esc,
  a dry run, and closing by itself worked.
- Not tried: macOS, and a real armed send from the overlay in Herdr. The tests
  arm one with stand-ins.

## Left for after the choice

- `docs/media/plugin.png` in the README still shows the old overlay.
- `bin/tryout`, which is not in git, holds a manifest with its own plugin id, so
  both designs can be linked at once. It goes with the worktree.
