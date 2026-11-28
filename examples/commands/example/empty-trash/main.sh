#!/bin/sh
# @spout.start
# @spout.title Empty Trash
# @spout.confirm
# @spout.final
osascript -e 'tell application "Finder" to empty trash' && echo 'Trash emptied'
