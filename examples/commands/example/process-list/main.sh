#!/bin/sh
# @spout.root "Kill Process"
# @spout.item process title subtitle keywords accessories pid path
# @spout.action process "Quit {title}" example/process-kill {pid} TERM {title}
# @spout.action process --confirm "Force quit {title}" example/process-kill {pid} KILL {title}
# @spout.action process "Copy PID" spout/copy-to-clipboard {pid}
# @spout.action process "Copy path" spout/copy-to-clipboard {path}
# Processes sorted by CPU use. The PID is a keyword, so typing it finds the process.
ps -Ao pid=,pcpu=,rss=,comm= -r | awk -v self="$$" '
{
  pid = $1; cpu = $2; mb = int($3 / 1024)
  if (pid == self) next
  path = $0
  sub(/^ *[0-9]+ +[0-9.]+ +[0-9]+ /, "", path)
  name = path
  sub(/.*\//, "", name)
  printf "process\t%s\tpid %s\t%s\t%s%% CPU · %d MB\t%s\t%s\n", name, pid, pid, cpu, mb, pid, path
}'
