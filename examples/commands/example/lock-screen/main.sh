#!/bin/sh
# @spout.root "Lock Screen"
# @spout.output hud
# Turning the display off locks the screen when "Require password" is set to immediately.
pmset displaysleepnow && echo 'Screen locked'
