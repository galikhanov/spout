#!/bin/sh
# @spout.root --confirm "Empty Trash"
# @spout.final
osascript -e 'tell application "Finder" to empty trash' && echo 'Trash emptied'
