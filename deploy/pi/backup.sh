#!/usr/bin/env bash
# Nightly Postgres dump for the development box. Writes to /var/backups/pocd
# (the NVMe -- /var is mounted there), keeps 14 days.
#
# Restore:
#   gunzip -c pocd-YYYY-MM-DD-HHMM.sql.gz | \
#     docker compose -f ~/poc-toolset/deploy/pi/compose.yaml exec -T db \
#       psql -U pocd -d pocd
set -euo pipefail

DIR=/var/backups/pocd
COMPOSE_DIR="$(cd "$(dirname "$0")" && pwd)"
STAMP="$(date +%F-%H%M)"

mkdir -p "$DIR"
cd "$COMPOSE_DIR"

docker compose exec -T db pg_dump -U pocd -d pocd --no-owner --clean --if-exists \
  | gzip > "$DIR/pocd-$STAMP.sql.gz.part"
mv "$DIR/pocd-$STAMP.sql.gz.part" "$DIR/pocd-$STAMP.sql.gz"

# Retention: 14 days.
find "$DIR" -name 'pocd-*.sql.gz' -mtime +14 -delete

echo "$(date -Is) ok $(du -h "$DIR/pocd-$STAMP.sql.gz" | cut -f1)"
