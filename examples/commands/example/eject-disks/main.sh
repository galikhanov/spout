#!/bin/sh
# @spout.start
# @spout.title Eject All Disks
# @spout.final
osascript -e 'tell application "Finder" to eject (every disk whose ejectable is true)' && echo 'Disks ejected'
