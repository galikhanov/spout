#!/bin/sh
# Describes the highlighted Demo item. Spout passes the item's command, then its arguments.
bold=$(printf '\033[1m') dim=$(printf '\033[2m') off=$(printf '\033[0m')
cmd=$1
shift
case $cmd in
  spout/show)
    printf '%sShows this text full screen:%s\n\n%s\n' "$bold" "$off" "$1" ;;
  spout/copy)
    printf '%sCopies to the clipboard:%s\n\n  %s\n' "$bold" "$off" "$1" ;;
  example/demo-colors)
    printf '%sOpens a list of colors:%s\n\n' "$bold" "$off"
    for c in '31 red' '32 green' '34 blue'; do
      printf '  \033[%sm████\033[0m %s\n' "${c%% *}" "${c#* }"
    done ;;
  *)
    printf '%sRuns %s%s\n' "$bold" "$cmd" "$off" ;;
esac
printf '\n%sCommand: %s%s\n' "$dim" "$cmd" "$off"
