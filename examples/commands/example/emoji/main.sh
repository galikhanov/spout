#!/bin/sh
# @spout.root "Search Emoji"
# @spout.item emoji title keywords character
# @spout.action emoji "Copy {character}" spout/copy {character}
# @spout.action emoji "Copy name" spout/copy {title}
cat data/emoji.tsv
