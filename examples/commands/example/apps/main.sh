#!/bin/sh
# @spout.root "Applications"
# @spout.item app title path
# @spout.action app "Open {title}" spout/open {path}
# @spout.action app "Copy path" spout/copy-to-clipboard {path}
mdfind "kMDItemContentType == com.apple.application-bundle" | while IFS= read -r p; do
  printf 'app\t%s\t%s\n' "$(basename "$p" .app)" "$p"
done
