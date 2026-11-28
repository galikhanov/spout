#!/bin/sh
# @spout.output hud
# Shows a file or folder in the file manager, selected. Argument: the path.
[ -n "$1" ] || { echo "spout/reveal needs a path argument" >&2; exit 1; }
[ -e "$1" ] || { echo "no file $1" >&2; exit 1; }
# The openers' own output would become the result message, so it goes to stderr.
if [ "$(uname)" = Darwin ]; then
  open -R "$1" >&2
  exit
fi
abs=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
uri=file://$(printf %s "$abs" | sed 's/%/%25/g; s/ /%20/g')
# Most Linux file managers select a file through this D-Bus interface; the
# others can at least open its folder.
dbus-send --session --print-reply --dest=org.freedesktop.FileManager1 \
  /org/freedesktop/FileManager1 org.freedesktop.FileManager1.ShowItems \
  "array:string:$uri" string: >/dev/null 2>&1 ||
  xdg-open "$(dirname "$abs")" >&2
