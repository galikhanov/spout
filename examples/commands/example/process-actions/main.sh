#!/bin/sh
# @spout.actions
# @spout.item example/process-kill title
# @spout.item spout/confirm-alert title
# @spout.item spout/copy-to-clipboard title
# Arguments: pid, name, path.
printf 'example/process-kill\tQuit %s\t%s\tTERM\t%s\n' "$2" "$1" "$2"
printf 'spout/confirm-alert\tForce quit %s\texample/process-kill\t%s\tKILL\t%s\n' "$2" "$1" "$2"
printf 'spout/copy-to-clipboard\tCopy PID %s\t%s\n' "$1" "$1"
printf 'spout/copy-to-clipboard\tCopy path\t%s\n' "$3"
