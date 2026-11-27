#!/bin/sh
# @spout.menu
# @spout.items example/process-kill spout/confirm spout/copy
# Arguments: pid, name, path.
printf 'example/process-kill\tQuit %s\t%s\tTERM\t%s\n' "$2" "$1" "$2"
printf 'spout/confirm\tForce quit %s\texample/process-kill\t%s\tKILL\t%s\n' "$2" "$1" "$2"
printf 'spout/copy\tCopy PID %s\t%s\n' "$1" "$1"
printf 'spout/copy\tCopy path\t%s\n' "$3"
