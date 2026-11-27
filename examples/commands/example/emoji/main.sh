#!/bin/sh
# @spout.start
# @spout.title Search Emoji
# @spout.items spout/copy
cat "$(dirname "$0")/data/emoji.tsv"
