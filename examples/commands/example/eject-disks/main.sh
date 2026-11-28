#!/bin/sh
# @spout.root "Eject All Disks"
# @spout.output hud
osascript -e 'tell application "Finder" to eject (every disk whose ejectable is true)' && echo 'Disks ejected'
