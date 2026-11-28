#!/bin/sh
# @spout.item color title
# @spout.action color "Show" spout/detail "You picked {title}."
# @spout.action color "Copy {title}" spout/copy-to-clipboard {title}
for c in red green blue; do
  printf 'color\t%s\n' "$c"
done
