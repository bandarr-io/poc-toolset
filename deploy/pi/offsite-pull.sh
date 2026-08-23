#!/bin/sh
# Off-site copy of the Pi's nightly backups. Runs on a second machine (the
# Mac, via launchd -- see deploy/pi/README.md), pulling over Tailscale SSH so
# a dead Pi never takes the backups with it. --delete mirrors the Pi's 14-day
# retention; the window, not the mirror, is the protection model.
set -eu
DEST="${1:-$HOME/Backups/pocd-offsite}"
mkdir -p "$DEST"
rsync -a --delete dan@nexus:/var/backups/pocd/ "$DEST/"
echo "$(date '+%F %T') pull ok: $(find "$DEST" -name '*.sql.gz' | wc -l | tr -d ' ') dumps on hand" >> "$DEST/pull.log"
