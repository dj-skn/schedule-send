# The plugin's overlay over an agent held by a usage limit: a message, a look
# through the times, and Enter. The agent's screen and the key that opens the
# overlay are stood in for by the shell. Recorded by tools/media.
Output out/plugin.gif

Set Shell bash
Set FontFamily "JetBrains Mono"
Set FontSize 20
Set Width 1300
Set Height 980
Set Padding 24
Set Theme { "name": "Claude Dark", "background": "#262626", "foreground": "#f8f8f6", "selection": "#1f4569", "cursor": "#f8f8f6", "cursorAccent": "#262626", "black": "#373734", "red": "#ff3a30", "green": "#32d74b", "yellow": "#ffd014", "blue": "#0099ff", "magenta": "#ff2c56", "cyan": "#ffb454", "white": "#c3c2b7", "brightBlack": "#6e6c68", "brightRed": "#ff5047", "brightGreen": "#6fe28a", "brightYellow": "#ffd942", "brightBlue": "#42b4ff", "brightMagenta": "#ff6184", "brightCyan": "#ffb454", "brightWhite": "#fdfdfc" }
Set WindowBar Colorful
Set BorderRadius 10
Set Margin 24
Set MarginFill "#373734"
Set TypingSpeed 45ms

Hide
Type "source /work/env.sh; clear; cat $HERDR_STANDIN_DIR/visible-wA-p1.txt; read -rsn1; schedule-send --overlay --pane wA:p1; read -rsn1"
Enter
Sleep 500ms
Show

Sleep 1.2s
Space
Sleep 1.8s
Type "run the backfill, then open a PR"
Sleep 900ms
Down
Sleep 900ms
Up
Sleep 1.2s
Enter
Sleep 3.5s
