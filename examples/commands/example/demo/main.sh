#!/bin/sh
# @spout.root "Demo"
# @spout.item message title
# @spout.item text title
# @spout.item colors title subtitle
# @spout.action message "Show" spout/detail {1}
# @spout.action text "Copy" spout/copy-to-clipboard {1}
# @spout.action colors "Pick a color" example/demo-colors
# The image's path is absolute, as Spout reads relative paths from its own
# working directory.
dir=$(cd "$(dirname "$0")" && pwd)
message='# Hello from Spout!\n\nThis Detail is **Markdown**, with *emphasis*, `code` and [links](https://github.com).\n\n- Lists\n- quotes\n- and images:\n\n![A sunset](<'"$dir"'/data/sunset.png>)\n\n> Every line break is kept,\n> as in a GitHub comment.'
printf 'message\tShow a message\t%s\n' "$message"
printf 'text\tCopy "hello" to the clipboard\thello\n'
printf 'colors\tPick a color\tred, green or blue\n'
