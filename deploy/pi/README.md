# Development box deployment

Target: `nexus` (Raspberry Pi 5, Ubuntu 24.04, aarch64), reachable over Tailscale.

Docker's data directory is `/var/lib/docker`, and `/var` is mounted on the NVMe SSD --
so the Postgres volume lives on the SSD, not the SD card.

## First run

```bash
cd ~/poc-toolset/deploy/pi
cp .env.example .env        # then set a real POSTGRES_PASSWORD
docker compose up -d --build
```

## Environment

| Variable | Purpose |
|---|---|
| `POSTGRES_PASSWORD` | Required. Generated once, kept in `.env`, never committed. |
| `BIND_ADDR` | Address to publish on. Defaults to `127.0.0.1`. Set to the tailnet IP to reach it from other tailnet devices. |
| `TWENTY_URL` | Twenty CRM, reached over Twenty's Docker network: `http://twenty-server-1:3000`. Empty leaves the CRM tab off. |
| `TWENTY_API_KEY` | Touchstone's own Twenty workspace API key (Settings, APIs in Twenty). Not the key `~/crm` uses, so either can be revoked alone. |

The app joins Twenty's `twenty_default` network (declared external in
`compose.yaml`), so Twenty's stack must be up before `docker compose up`.

## Logs

The app logs JSON to stdout. On the Pi, Docker sends that to the system
journal (`logging: journald` in `compose.yaml`), which persists across
deploys and reboots; the default json-file log was deleted every time a
deploy recreated the container.

```bash
journalctl -t pocd --since "2 hours ago"          # everything
journalctl -t pocd -g "transcript draft"          # draft starts, failures, finishes
docker logs pi-app-1                              # current container only
```

Every transcript draft attempt is also in the audit log (`ai.draft_calls*`
actions), visible on the Admin page.

## HTTPS

`tailscale serve` proxies `https://nexus.tail9f3c0e.ts.net` (managed Let's
Encrypt certificate, auto-renewed) to the app on port 8080. Set up once with:

```bash
sudo tailscale serve --bg http://100.118.194.7:8080
```

Google sign-in requires this HTTPS origin; `PUBLIC_URL` in `.env` must match.
The plain `http://nexus:8080` address still works alongside it.

## Notes

- Ports 80 and 443 on this host are already in use (pihole and another service), which
  is why the app publishes on 8080. It also means Tailscale Funnel, which requires 443,
  would need those freed first.
- This is a development environment. See `CONSTRAINTS.md`.

## Off-site backup copy

The Pi's backups would die with the Pi, so the Mac pulls them nightly.
`deploy/pi/offsite-pull.sh` rsyncs `/var/backups/pocd` (SQL dumps + evidence
mirror) to `~/Backups/pocd-offsite` on the Mac over Tailscale SSH. A launchd
agent (`io.bandarr.pocd-offsite.plist`, installed in `~/Library/LaunchAgents`)
runs it daily at 04:17 -- an hour after the Pi's own 03:17 backup -- and
launchd fires a missed run on wake if the Mac was asleep. `pull.log` in the
destination records each pull. To reinstall after a repo move, edit the
script path in the plist, then:

```bash
cp deploy/pi/io.bandarr.pocd-offsite.plist ~/Library/LaunchAgents/
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/io.bandarr.pocd-offsite.plist
```

## Liveness alerts

The Mac checks `http://nexus:8080/healthz` every 30 minutes via launchd
(`io.bandarr.pocd-liveness.plist`) and raises a macOS notification when the
app stops answering — once on failure, once on recovery, silence otherwise.
