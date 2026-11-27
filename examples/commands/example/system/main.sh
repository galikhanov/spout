#!/bin/sh
# @spout.start
# @spout.title System
# @spout.item example/system-run title subtitle
# @spout.item spout/confirm-alert title
# Lists actions for example/system-run; the subtitle shows current state where macOS exposes it.

if [ "$(defaults read -g AppleInterfaceStyle 2>/dev/null)" = Dark ]; then dark=on; else dark=off; fi
case "$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null)" in
  1|true|TRUE|YES) hidden=on ;; *) hidden=off ;;
esac

printf 'example/system-run\tLock Screen\t\tlock\n'
printf 'example/system-run\tSleep\t\tsleep\n'
printf 'example/system-run\tToggle Dark Mode\tcurrently %s\tdark-mode\n' "$dark"
printf 'example/system-run\tToggle Hidden Files in Finder\tcurrently %s\thidden-files\n' "$hidden"
printf 'example/system-run\tEject All Disks\t\teject-all\n'
printf 'spout/confirm-alert\tEmpty Trash\texample/system-run\tempty-trash\n'
