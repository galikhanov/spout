#!/bin/sh
# @spout.start
# @spout.title System
# @spout.items example/system-run spout/confirm
# Lists actions for example/system-run; the display shows current state where macOS exposes it.
dim() { printf '\033[2m%s\033[0m' "$1"; }

if [ "$(defaults read -g AppleInterfaceStyle 2>/dev/null)" = Dark ]; then dark=on; else dark=off; fi
case "$(defaults read com.apple.finder AppleShowAllFiles 2>/dev/null)" in
  1|true|TRUE|YES) hidden=on ;; *) hidden=off ;;
esac

printf 'example/system-run\tLock Screen\tlock\n'
printf 'example/system-run\tSleep\tsleep\n'
printf 'example/system-run\tToggle Dark Mode  %s\tdark-mode\n' "$(dim "currently $dark")"
printf 'example/system-run\tToggle Hidden Files in Finder  %s\thidden-files\n' "$(dim "currently $hidden")"
printf 'example/system-run\tEject All Disks\teject-all\n'
printf 'spout/confirm\tEmpty Trash\texample/system-run\tempty-trash\n'
