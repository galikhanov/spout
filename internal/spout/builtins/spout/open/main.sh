#!/bin/sh
# @spout.output hud
# Opens a file, app or URL. Argument: the target.
[ -n "$1" ] || { echo "spout/open needs a target argument" >&2; exit 1; }
# The openers' own output would become the result message, so it goes to stderr.
if [ "$(uname)" = Darwin ]; then
  open "$1" >&2
else
  xdg-open "$1" >&2
fi
