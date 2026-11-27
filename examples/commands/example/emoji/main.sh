#!/bin/sh
# @spout.start
# @spout.title Search Emoji
# @spout.item spout/copy-to-clipboard title keywords
cat "$(dirname "$0")/data/emoji.tsv"
