#!/bin/sh
# @spout.start
# @spout.title Search Emoji
# @spout.item emoji title keywords
# @spout.action emoji "Copy {1}" spout/copy-to-clipboard {1}
# @spout.action emoji "Copy name" spout/copy-to-clipboard {title}
cat "$(dirname "$0")/data/emoji.tsv"
