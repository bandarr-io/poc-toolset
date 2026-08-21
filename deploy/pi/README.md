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

## Notes

- Ports 80 and 443 on this host are already in use (pihole and another service), which
  is why the app publishes on 8080. It also means Tailscale Funnel, which requires 443,
  would need those freed first.
- This is a development environment. See `CONSTRAINTS.md`.
