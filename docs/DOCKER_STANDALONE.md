# Docker Standalone Guide (Home Assistant Container / Core)

Run **WhatsApp Bridge Studio** (~30 MB RAM) on any Docker host without Home Assistant Supervisor or OS.

## 1. Quick Start with Docker Compose

Use the [`docker-compose.yml`](../docker-compose.yml) at the repository root:

```bash
mkdir -p data media
docker compose up -d
```

Open `http://localhost:8765` in your browser to scan the QR code or pair with an 8-digit phone code, then add the **WhatsApp Bridge Studio** integration in Home Assistant pointing to `http://<docker-host>:8765`.

> **Architecture tags:**
> - `ghcr.io/dariogemi/whatsapp-bridge-amd64:latest` (x86_64 PCs / VMs / NUCs)
> - `ghcr.io/dariogemi/whatsapp-bridge-aarch64:latest` (Raspberry Pi 4/5 64-bit, ARM64 servers)
> - `ghcr.io/dariogemi/whatsapp-bridge-armv7:latest` (32-bit ARMv7 boards)

---

## 2. Environment Variable Reference

Precedence order: **Built-in defaults → `/data/store/config.json` → `WA_*` environment variables**.

| Variable | Default | Description |
| :--- | :--- | :--- |
| `WA_API_PORT` | `8765` | HTTP/WebSocket listening port (`1024`–`65535`). |
| `WA_BIND_HOST` | `0.0.0.0` | Network bind address. |
| `WA_STORE_DIR` | `/data/store` | Directory where `whatsapp.db`, `bridge_meta.db`, and `accounts.json` are stored. |
| `WA_API_KEY` | `""` | Optional shared secret (`X-API-Key` or `Authorization: Bearer`). |
| `WA_REQUIRE_API_KEY` | `false` | Require `WA_API_KEY` (minimum 16 characters) on all `/api/*` endpoints. `/health` stays public. |
| `WA_ALLOW_CORS` | `true` | Enable CORS and Private Network Access headers. |
| `WA_DEFAULT_COUNTRY_CODE` | `598` | Default numeric country code prepended to local phone numbers. |
| `WA_LOG_LEVEL` | `info` | Gateway log level (`debug`, `info`, `warn`, `error`). |
| `WA_AUTO_RECONNECT` | `true` | Automatically reconnect WhatsApp WebSocket after network drops. |
| `WA_INCOMING_MESSAGES_MODE` | `all` | Filter incoming traffic (`all`, `disabled`, `groups_only`, `numbers_only`). |
| `WA_INCOMING_LOG_LEVEL` | `COMPACT` | Incoming message log verbosity (`COMPACT`, `FULL`, `NONE`). |
| `WA_DETECT_OWN_MESSAGES` | `false` | Emit events for messages sent from your own linked phone in groups. |
| `WA_ALLOWED_GROUPS` | `""` | Comma-separated allowlist of group names or JIDs. |
| `WA_ALLOWED_NUMBERS` | `""` | Comma-separated allowlist of phone numbers (no `+`). |
| `WA_MEDIA_DOWNLOAD_PATH` | `""` | Container directory to save inbound attachments (e.g. `/media/whatsapp`). Never use `/config/www`. |
| `WA_MEDIA_MAX_MB` | `25` | Maximum inbound attachment download size in MB (`1`–`100`). |
| `WA_MEDIA_RETENTION_DAYS` | `14` | Auto-purge downloaded media older than N days (`0` disables cleanup). |
| `WA_WEBHOOK_URL` | `""` | Optional HTTP/HTTPS endpoint for incoming webhook POST events. |
| `WA_WEBHOOK_SECRET` | `""` | Optional HMAC-SHA256 secret (`X-WA-Signature: sha256=...`). |
| `WA_TYPING_SIMULATION` | `false` | Briefly simulate typing/recording before outbound messages. |
| `WA_BROADCAST_DELAY_MS` | `1500` | Base delay between targets in `/api/broadcast` (`250`–`15000` ms, ±40% jitter). |

---

## 3. Standalone Behavior & Security Tips

- **Auto-detected standalone mode:** If `/data/options.json` and `SUPERVISOR_TOKEN` are absent, the gateway automatically runs in standalone mode and reads/persists runtime config edits from `/data/store/config.json`.
- **Open LAN compatibility:** Leaving `WA_REQUIRE_API_KEY="false"` and `WA_API_KEY=""` preserves open access to `/health` and `/api/ha-send` on trusted home LANs. When exposing across untrusted networks, set `WA_REQUIRE_API_KEY="true"` with a 32-byte key (`openssl rand -hex 32`) behind a TLS reverse proxy.
