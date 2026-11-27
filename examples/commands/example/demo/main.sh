#!/bin/sh
# @spout.start
# @spout.title Demo
# @spout.item spout/detail title
# @spout.item spout/copy-to-clipboard title
# @spout.item example/demo-colors title subtitle
printf 'spout/detail\tShow a message\tHello from Spout!\\nThis is the second line.\n'
printf 'spout/copy-to-clipboard\tCopy "hello" to the clipboard\thello\n'
printf 'example/demo-colors\tPick a color\tred, green or blue\n'
