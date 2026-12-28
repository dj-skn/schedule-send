#!/bin/sh
# Runs in the plugin's pane. It schedules a send to the pane the action was
# invoked on: with a usage-limit notice on its screen, schedule-send proposes
# the reset time; otherwise it asks for one. The pane closes when this script
# ends. Under --overlay the program takes the whole pane and shows how the run
# came out itself; asked the plain way, this waits for Enter so the receipt can
# be read.
set -u
. "$(dirname "$0")/find.sh"

finish() {
  printf '\n   Press Enter to close.'
  read -r _ || true
}
trap finish EXIT
# Ctrl-C reaches this script as well as the program. Untrapped, dash, which
# is sh on most Linux systems, dies of it without running finish, and the
# pane closes before the program's "Cancelled" can be read. A trap, unlike
# ignoring the signal, leaves the program its own Ctrl-C.
trap : INT

bin="$(find_schedule_send)"
if [ -z "$bin" ]; then
  echo "schedule-send is not installed."
  echo "On macOS:  brew install dj-skn/tap/schedule-send"
  echo "On Linux:  curl -fsSL https://raw.githubusercontent.com/dj-skn/schedule-send/main/install.sh | sh"
  exit 1
fi

# Options that apply to every send from the plugin, one or more per line, in
# a file named "args" in the plugin's configuration directory. Lines that
# start with # are comments.
set --
args="${HERDR_PLUGIN_CONFIG_DIR:-}/args"
if [ -n "${HERDR_PLUGIN_CONFIG_DIR:-}" ] && [ -f "$args" ]; then
  # shellcheck disable=SC2046
  set -- $(grep -v '^[[:space:]]*#' "$args")
fi
if [ -n "${SCHEDULE_SEND_TARGET:-}" ]; then
  set -- --pane "$SCHEDULE_SEND_TARGET" "$@"
fi

# Herdr starts plugins with its server's PATH, which may lack herdr's own
# directory, and names the binary here instead.
if ! command -v herdr > /dev/null 2>&1 && [ -x "${HERDR_BIN_PATH:-}" ]; then
  export HERDR_BIN_OVERRIDE="${HERDR_BIN_OVERRIDE:-$HERDR_BIN_PATH}"
fi

# Status 2 is a run that asked nothing: the program is older than --overlay,
# the pane is too small for it, or the args file has something it cannot take.
if [ -n "${SCHEDULE_SEND_TARGET:-}" ]; then
  status=0
  "$bin" --overlay "$@" 2> /dev/null || status=$?
  if [ "$status" -ne 2 ]; then
    trap - EXIT
    exit "$status"
  fi
fi
"$bin" "$@"
