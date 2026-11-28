#!/bin/sh
# @spout.root "Toggle Hidden Files in Finder"
# @spout.output hud
case "$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null)" in
  1|true|TRUE|YES) new=false ;; *) new=true ;;
esac
defaults write com.apple.finder AppleShowAllFiles -bool "$new" && killall Finder && echo "Hidden files: $new"
