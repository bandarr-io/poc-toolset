#!/bin/sh
# Pings the Pi's health endpoint from the Mac; a macOS notification fires on
# failure (and once on recovery). State in /tmp keeps quiet periods quiet:
# one alert when it goes down, not one every 30 minutes.
set -u
STATE=/tmp/pocd-liveness-down
if curl -sf --max-time 10 http://nexus:8080/healthz >/dev/null 2>&1; then
    if [ -f "$STATE" ]; then
        rm -f "$STATE"
        osascript -e 'display notification "nexus is back up." with title "Touchstone" sound name "Glass"'
    fi
else
    if [ ! -f "$STATE" ]; then
        touch "$STATE"
        osascript -e 'display notification "nexus is not answering on :8080." with title "Touchstone DOWN" sound name "Basso"'
    fi
fi
