#!/bin/sh
for c in red green blue; do
  printf 'spout/show\t%s\tYou picked %s.\n' "$c" "$c"
done
