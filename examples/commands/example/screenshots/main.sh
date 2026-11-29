#!/bin/sh
# @spout.root "Search Screenshots"
# @spout.item screenshot title subtitle accessories detail
# @spout.action screenshot "Copy image" spout/copy-file-to-clipboard {1}
# @spout.action screenshot "Copy path" spout/copy-to-clipboard {1}
# @spout.action screenshot "Show in Finder" spout/reveal {1}
# @spout.action screenshot "Open {title}" spout/open {1}
# @spout.action screenshot --confirm "Move to Trash" example/screenshot-trash {1} {title}
# Screenshots found by Spotlight, newest first. The subtitle is the folder,
# the accessory the file size and the detail the screenshot itself. Arguments
# of each Item: path.
mdfind -0 "kMDItemIsScreenCapture == 1" |
  xargs -0 stat -f '%m%t%z%t%N' 2>/dev/null |
  sort -t "$(printf '\t')" -k1,1nr |
  awk -F '\t' -v home="$HOME" '
{
  path = $3
  gsub(/\\/, "\\\\", path)
  dir = path; sub(/\/[^\/]*$/, "", dir)
  if (index(dir, home) == 1) dir = "~" substr(dir, length(home) + 1)
  name = path; sub(/.*\//, "", name); sub(/\.[^.]*$/, "", name)
  size = $2
  if (size >= 1048576) size = sprintf("%.1f MB", size / 1048576)
  else size = sprintf("%d KB", size / 1024)
  printf "screenshot\t%s\t%s\t%s\t![](<%s>)\t%s\n", name, dir, size, path, path
}'
