#!/bin/sh
# @spout.start
# @spout.title Applications
# @spout.item spout/open title
mdfind "kMDItemContentType == com.apple.application-bundle" | while IFS= read -r p; do
  printf 'spout/open\t%s\t%s\n' "$(basename "$p" .app)" "$p"
done
