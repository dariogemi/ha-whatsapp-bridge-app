<div align="center">
  <img src="whatsapp_bridge/logo.png" alt="WhatsApp Bridge Studio" width="420" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Ultra-lightweight Bidirectional WhatsApp Gateway in Go (<code>whatsmeow</code>, ~30 MB RAM)</strong><br />
    Built for <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi ARM64 / ARMv7 &amp; x86_64) and <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled." />
    </a>
  </p>
  <p>
    <img src="https://img.shields.io/badge/Version-1.1.0-gold.svg" alt="Version 1.1.0" />
    <img src="https://img.shields.io/badge/License-MIT-gold.svg" alt="MIT License" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-blue.svg" alt="Architectures" />
    <img src="https://img.shields.io/badge/Go-whatsmeow-00ADD8.svg" alt="Go whatsmeow" />
    <img src="https://img.shields.io/badge/Home%20Assistant-Ingress%20Ready-41BDF5.svg" alt="Home Assistant Ingress" />
  </p>
  <p>
    <strong>English</strong> · <a href="README.es.md">Español</a>
  </p>
</div>

---

## Why WhatsApp Bridge Studio?

Most self-hosted WhatsApp bridges run **WhatsApp Web inside Chromium / Puppeteer**, consuming 500 MB–1.5 GB of RAM on Raspberry Pi hardware.

**WhatsApp Bridge Studio** compiles into a single native **Go binary** powered by [`whatsmeow`](https://github.com/tulir/whatsmeow):

- **~30 MB RAM footprint** — zero Chromium, zero Node.js; ideal for Raspberry Pi 3/4/5 (`aarch64`, `armv7`) and mini PCs (`amd64`).
- **Dual Pairing (QR + 8-Digit Phone Code)** — pair via QR code or generate an 8-digit pairing code directly inside Home Assistant Ingress (no second camera needed).
- **Rich Messaging, Groups & Channels** — send text, PDFs, images, videos (`gif_playback`), Ogg Opus voice notes (with real duration parsing), polls, calendar events, GPS locations, vCards, reactions, edits, revokes, mentions, and queued broadcasts with anti-ban jitter.
- **Bidirectional WebSocket & Webhooks** — real-time `/api/ws` stream for `message_received`, `poll_vote_received` (SHA-256 hash resolution), and `reaction_received`, with LID-to-phone resolution, group/number filters, and automatic media downloads to `/media/whatsapp`.
- **Hardened Security** — constant-time `api_key` checks across all `/api/*` routes, Supervisor proxy IP validation for HA Ingress, strict allowlist on `media_path`, and automatic blocking of `/config/www` for private incoming media.

---

## Web UI & Ingress Preview

![WhatsApp Bridge Studio Web UI](docs/screenshot-dashboard.png)

---

## Installation in Home Assistant

### Option 1 — One-Click Install (Recommended)

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

### Option 2 — Manual Repository Setup

1. Open **Settings → Apps → App Store** (or **Add-ons → Add-on Store**).
2. Click **⋮** (top right) → **Repositories** and add:
   ```text
   https://github.com/dariogemi/ha-whatsapp-bridge-app
   ```
3. Click **Add**, check for updates, install **WhatsApp Bridge Studio**, configure options, and **Start**.
4. Open the **Web UI** (via Ingress) and link your device with QR or an 8-digit phone pairing code.

---

## Configuration Options

| Option | Default | Description |
| :--- | :--- | :--- |
| `api_port` | `8765` | HTTP/WebSocket API & Studio UI port (`8765/tcp`). |
| `api_key` | `""` | Recommended secret (≥ 16 chars) required on all `/api/*` endpoints via `X-API-Key` or `Authorization: Bearer`. |
| `require_api_key` | `false` | When `true`, refuses startup unless `api_key` has ≥ 16 characters. |
| `allow_cors` | `true` | Enables CORS + `Access-Control-Allow-Private-Network: true` for HA web portals. |
| `default_country_code` | `"598"` | Default calling prefix prepended to short local numbers. |
| `incoming_messages_mode` | `"all"` | `all`, `disabled`, `groups_only`, or `numbers_only`. |
| `incoming_log_level` | `"COMPACT"` | `FULL`, `COMPACT`, or `NONE` for incoming message logs. |
| `detect_own_messages` | `false` | Forward self-sent messages in group chats. |
| `allowed_groups` / `allowed_numbers` | `[]` | Optional allowlists for incoming message filtering. |
| `media_download_path` | `""` | Directory to save received media (use `/media/whatsapp`; `/config/www` is rejected). |
| `media_max_mb` / `media_retention_days` | `25` / `14` | Max attachment size and auto-cleanup retention window. |
| `webhook_url` / `webhook_secret` | `""` | Optional webhook POST target signed with `X-WA-Signature: sha256=...`. |
| `typing_simulation` / `broadcast_delay_ms` | `false` / `1500` | Optional typing indicator and base delay (±40% jitter) for broadcasts. |

---

## Home Assistant `rest_command` & Automation Examples

```yaml
rest_command:
  whatsapp_send:
    url: "http://local-whatsapp-bridge:8765/api/ha-send"
    method: POST
    headers:
      Content-Type: "application/json"
      # X-API-Key: !secret whatsapp_bridge_api_key
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "message": message | default(""),
        "media_url": media_url | default(""),
        "filename": filename | default("")
      } | tojson }}
    timeout: 60
```

> **Note:** Check the **Hostname** shown on the add-on's **Info** page if Supervisor assigns a repository prefix (e.g. `http://<slug>-whatsapp-bridge:8765/api/ha-send`) or use `http://homeassistant.local:8765/api/ha-send`.

---

## HTTP & WebSocket API Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/health` | Lightweight health probe (`{ok, bridge, connected, state, jid, version, account_id}`). |
| `GET` | `/api/ws` | Authenticated real-time WebSocket stream + optional JSON RPC actions. |
| `GET` | `/api/status` | Full runtime status, counters (`sent`, `received`, `failed`), LAN IPs, WS clients. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | QR PNG image or 8-digit phone pairing code (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | List joined groups/channels with IDs & admin status; update group name/photo. |
| `POST` | `/api/ha-send` / `/api/send` | Rich outbound messaging (`recipient`, `number`, `group`, `group_id`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`). |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Create polls (with HA `action_ids`), calendar events, GPS pins, and vCards. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` | Message lifecycle actions using returned `message_id`. |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Queued multi-target broadcast with anti-ban jitter (`202 Accepted` + job tracking). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout` | Recent events, live logs, config inspection/editing, and session control. |

---

## License

- Built for personal home automation and self-hosted notifications. Distributed under the [MIT License](LICENSE).

## Disclaimer

This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
