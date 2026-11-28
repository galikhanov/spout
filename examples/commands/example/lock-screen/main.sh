#!/bin/sh
# @spout.start
# @spout.title Lock Screen
# @spout.final
# Turning the display off locks the screen when "Require password" is set to immediately.
pmset displaysleepnow && echo 'Screen locked'
