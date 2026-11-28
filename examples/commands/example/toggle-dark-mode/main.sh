#!/bin/sh
# @spout.root "Toggle Dark Mode"
# @spout.output hud
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to not dark mode' &&
  echo 'Dark Mode toggled'
