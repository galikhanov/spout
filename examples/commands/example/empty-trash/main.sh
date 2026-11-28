#!/bin/sh
# @spout.root --confirm "Empty Trash" "Empty the Trash"
# @spout.output hud
osascript -e 'tell application "Finder" to empty trash' && echo 'Trash emptied'
