#!/bin/sh
# @spout.output hud
# Copies a file to the clipboard. Argument: the file's path.
# Images are copied as image data, so they paste into chats and editors; other
# files are copied as a file, so they paste into a file manager.
[ -n "$1" ] || { echo "spout/copy-file-to-clipboard needs a path argument" >&2; exit 1; }
[ -f "$1" ] || { echo "no file $1" >&2; exit 1; }
if [ "$(uname)" = Darwin ]; then
  case $1 in
    *.[pP][nN][gG]) class='«class PNGf»' ;;
    *.[jJ][pP][gG] | *.[jJ][pP][eE][gG]) class='JPEG picture' ;;
    *.[gG][iI][fF]) class='GIF picture' ;;
    *.[tT][iI][fF] | *.[tT][iI][fF][fF]) class='TIFF picture' ;;
    *) class='' ;;
  esac
  if [ -n "$class" ]; then
    script="set the clipboard to (read (POSIX file (item 1 of argv)) as $class)"
  else
    script='set the clipboard to (POSIX file (item 1 of argv))'
  fi
  # AppleScript's own output would become the result message.
  osascript -e 'on run argv' -e "$script" -e 'end run' "$1" >/dev/null || exit 1
else
  type=$(file -b --mime-type "$1" 2>/dev/null)
  case $type in
    image/*) ;;
    *)
      # File managers paste a file from a list of URIs.
      type=text/uri-list
      ;;
  esac
  file_uri_path() {
    printf %s "$(cd "$(dirname "$1")" && pwd)/$(basename "$1")" | sed 's/%/%25/g; s/ /%20/g'
  }
  copy() {
    if [ -n "$WAYLAND_DISPLAY" ] && command -v wl-copy >/dev/null 2>&1; then
      wl-copy --type "$type"
    elif [ -n "$DISPLAY" ] && command -v xclip >/dev/null 2>&1; then
      xclip -selection clipboard -t "$type"
    else
      echo "copying a file needs wl-copy or xclip" >&2
      return 1
    fi
  }
  if [ "$type" = text/uri-list ]; then
    printf 'file://%s\n' "$(file_uri_path "$1")" | copy || exit 1
  else
    copy < "$1" || exit 1
  fi
fi
echo "Copied to the clipboard"
