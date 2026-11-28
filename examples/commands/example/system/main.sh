#!/bin/sh
# @spout.start
# @spout.title System
# @spout.item task title subtitle
# @spout.item destructive title subtitle
# @spout.action task "{title}" example/system-run {1}
# @spout.action destructive --confirm "{title}" example/system-run {1}
# The subtitle shows current state where macOS exposes it. Argument: the action
# name example/system-run takes.

if [ "$(defaults read -g AppleInterfaceStyle 2>/dev/null)" = Dark ]; then dark=on; else dark=off; fi
case "$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null)" in
  1|true|TRUE|YES) hidden=on ;; *) hidden=off ;;
esac

printf 'task\tLock Screen\t\tlock\n'
printf 'task\tSleep\t\tsleep\n'
printf 'task\tToggle Dark Mode\tcurrently %s\tdark-mode\n' "$dark"
printf 'task\tToggle Hidden Files in Finder\tcurrently %s\thidden-files\n' "$hidden"
printf 'task\tEject All Disks\t\teject-all\n'
printf 'destructive\tEmpty Trash\t\tempty-trash\n'
