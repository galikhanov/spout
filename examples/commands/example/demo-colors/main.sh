#!/bin/sh
# @spout.item spout/detail title
for c in red green blue; do
  printf 'spout/detail\t%s\tYou picked %s.\n' "$c" "$c"
done
