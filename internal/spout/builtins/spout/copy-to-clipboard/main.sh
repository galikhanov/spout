#!/bin/sh
# @spout.output hud
# Copies text to the clipboard. Argument: the text.
[ $# -ge 1 ] || { echo "spout/copy-to-clipboard needs a text argument" >&2; exit 1; }
if command -v pbcopy >/dev/null 2>&1; then
  printf %s "$1" | pbcopy
elif [ -n "$WAYLAND_DISPLAY" ] && command -v wl-copy >/dev/null 2>&1; then
  printf %s "$1" | wl-copy
elif [ -n "$DISPLAY" ] && command -v xclip >/dev/null 2>&1; then
  printf %s "$1" | xclip -selection clipboard
else
  # OSC 52 asks the terminal itself to set the clipboard, which also works over SSH.
  encoded=$(printf %s "$1" | base64 | tr -d '\n')
  { printf '\033]52;c;%s\a' "$encoded" >/dev/tty; } 2>/dev/null ||
    { echo "no clipboard tool found and no terminal for OSC 52" >&2; exit 1; }
fi
echo "Copied to the clipboard"
