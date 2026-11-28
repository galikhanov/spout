#!/bin/sh
# @spout.output toast
# Arguments: path, title.
trash "$1" || exit 1
echo "Moved $2 to the Trash"
