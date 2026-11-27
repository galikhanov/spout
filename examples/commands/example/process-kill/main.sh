#!/bin/sh
# @spout.final return
# Arguments: pid, signal name, process name.
kill -s "$2" "$1" || exit 1
case $2 in KILL) verb="Force quit" ;; *) verb=Quit ;; esac
echo "$verb $3 ($1)"
