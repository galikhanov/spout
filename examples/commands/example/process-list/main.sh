#!/bin/sh
# @spout.start
# @spout.title Kill Process
# @spout.item example/process-actions title subtitle keywords accessories
# Processes sorted by CPU use. The PID is a keyword, so typing it finds the process.
ps -Ao pid=,pcpu=,rss=,comm= -r | awk -v self="$$" '
{
  pid = $1; cpu = $2; mb = int($3 / 1024)
  if (pid == self) next
  path = $0
  sub(/^ *[0-9]+ +[0-9.]+ +[0-9]+ /, "", path)
  name = path
  sub(/.*\//, "", name)
  printf "example/process-actions\t%s\tpid %s\t%s\t%s%% CPU · %d MB\t%s\t%s\t%s\n", name, pid, pid, cpu, mb, pid, name, path
}'
