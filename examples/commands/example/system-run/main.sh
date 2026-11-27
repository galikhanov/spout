#!/bin/sh
# @spout.final
# Argument: the action name printed by example/system.
case "$1" in
  lock)
    # Turning the display off locks the screen when "Require password" is set to immediately.
    pmset displaysleepnow && echo 'Screen locked' ;;
  sleep)
    pmset sleepnow && echo 'Going to sleep' ;;
  dark-mode)
    osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to not dark mode' && echo 'Dark Mode toggled' ;;
  hidden-files)
    case "$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null)" in
      1|true|TRUE|YES) new=false ;; *) new=true ;;
    esac
    defaults write com.apple.finder AppleShowAllFiles -bool "$new" && killall Finder && echo "Hidden files: $new" ;;
  eject-all)
    osascript -e 'tell application "Finder" to eject (every disk whose ejectable is true)' && echo 'Disks ejected' ;;
  empty-trash)
    osascript -e 'tell application "Finder" to empty trash' && echo 'Trash emptied' ;;
  *)
    echo "unknown system action: $1" >&2
    exit 1 ;;
esac
