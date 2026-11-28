#!/bin/sh
# @spout.start
# @spout.title Demo
# @spout.item message title
# @spout.item text title
# @spout.item colors title subtitle
# @spout.action message "Show" spout/detail {1}
# @spout.action text "Copy" spout/copy-to-clipboard {1}
# @spout.action colors "Pick a color" example/demo-colors
printf 'message\tShow a message\tHello from Spout!\\nThis is the second line.\n'
printf 'text\tCopy "hello" to the clipboard\thello\n'
printf 'colors\tPick a color\tred, green or blue\n'
