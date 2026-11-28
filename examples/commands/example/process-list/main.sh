#!/bin/sh
# @spout.start
# @spout.title Kill Process
# @spout.item process title subtitle keywords accessories
# @spout.action process "Quit {title}" example/process-kill {1} TERM {title}
# @spout.action process --confirm "Force quit {title}" example/process-kill {1} KILL {title}
# @spout.action process "Copy PID" spout/copy-to-clipboard {1}
# @spout.action process "Copy path" spout/copy-to-clipboard {2}
# Processes sorted by CPU use. The PID is a keyword, so typing it finds the process.
# Arguments of each Item: pid, path.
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
