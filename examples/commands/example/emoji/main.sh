#!/bin/sh
# @spout.root "Search Emoji"
# @spout.item emoji title keywords character
# @spout.action emoji "Copy {character}" spout/copy-to-clipboard {character}
# @spout.action emoji "Copy name" spout/copy-to-clipboard {title}
cat "$(dirname "$0")/data/emoji.tsv"
