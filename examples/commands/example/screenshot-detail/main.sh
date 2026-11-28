#!/bin/sh
# @spout.output detail
# Prints the screenshot itself, which Spout draws as an image. Spout reads
# PNG, JPEG and GIF; other formats are described instead.
# Arguments: path.
case $1 in
  *.[pP][nN][gG] | *.[jJ][pP][gG] | *.[jJ][pP][eE][gG] | *.[gG][iI][fF])
    exec cat "$1"
    ;;
esac
echo "$(basename "$1")"
echo
stat -f 'Size      %z bytes%nModified  %Sm' -t '%Y-%m-%d %H:%M' "$1"
