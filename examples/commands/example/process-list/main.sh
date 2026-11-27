#!/bin/sh
# @spout.start
# @spout.title Kill Process
# @spout.items example/process-actions
# Processes sorted by CPU use. Picking one opens example/process-actions.
ps -Ao pid=,pcpu=,rss=,comm= -r | awk -v self="$$" '
{
  pid = $1; cpu = $2; mb = int($3 / 1024)
  if (pid == self) next
  path = $0
  sub(/^ *[0-9]+ +[0-9.]+ +[0-9]+ /, "", path)
  name = path
  sub(/.*\//, "", name)
  printf "example/process-actions\t%s  \033[2mpid %s · %s%% CPU · %d MB\033[0m\t%s\t%s\t%s\n", name, pid, cpu, mb, pid, name, path
}'
