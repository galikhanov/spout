#!/bin/sh
# @spout.start
# @spout.title Toggle Dark Mode
# @spout.final
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to not dark mode' &&
  echo 'Dark Mode toggled'
