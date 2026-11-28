#!/bin/sh
# @spout.start
# @spout.title Applications
# @spout.item app title
# @spout.action app "Open {title}" spout/open {1}
# @spout.action app "Copy path" spout/copy-to-clipboard {1}
mdfind "kMDItemContentType == com.apple.application-bundle" | while IFS= read -r p; do
  printf 'app\t%s\t%s\n' "$(basename "$p" .app)" "$p"
done
