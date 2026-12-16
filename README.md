<div align="center">
  <img src="docs/hero-banner.png" alt="WhatsApp Bridge Studio" width="100%" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Private, Ultra-Light Bidirectional WhatsApp Gateway for Home Assistant (~30 MB RAM)</strong><br />
    Compiled natively in Go (<code>whatsmeow</code>) for <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi <code>aarch64</code> / <code>armv7</code> &amp; <code>amd64</code>) and <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled." />
    </a>
  </p>
  <p>
    <img src="https://img.shields.io/badge/Version-2.2.0-gold.svg" alt="Version 2.2.0" />
    <img src="https://img.shields.io/badge/RAM-~30%20MB-34d399.svg" alt="~30 MB RAM" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-blue.svg" alt="Architectures" />
    <img src="https://img.shields.io/badge/Go-whatsmeow-00ADD8.svg" alt="Go whatsmeow" />
    <img src="https://img.shields.io/badge/Home%20Assistant-Ingress%20Ready-41BDF5.svg" alt="Home Assistant Ingress" />
    <img src="https://img.shields.io/badge/License-MIT-gold.svg" alt="MIT License" />
  </p>
  <p>
    <strong>English</strong> · <a href="README.es.md">Español</a> · <a href="whatsapp_bridge/CHANGELOG.md">Changelog</a>
  </p>
</div>

---

## What You Can Build

Turn WhatsApp into a zero-fee, private, two-way automation channel for your smart home:

- **Camera & Doorbell Snapshots** — Send instant JPEG/PNG/MP4 alerts straight from Home Assistant automations.
- **Interactive Security Polls** — Dispatch single or multi-choice polls (`POST /api/poll`) and trigger automations when someone votes (`poll_vote_received` with HA `action_ids`).
- **Family Groups, Channels & `@Mentions`** — Discover Group/Channel IDs in 1 click from the built-in explorer, ping members with `@mentions`, update group titles/photos, or target newsletters.
- **Rich Lifecycle & Utilities** — Calendar events, GPS locations, vCards, emoji reactions, message edits/revokes, reply quoting, `view_once` images, disappearing messages (`expiration`), `POST /api/presence`, and Ogg Opus voice notes.
- **Multi-Account Native (~35 MB RAM total)** — Run multiple WhatsApp numbers inside a single Go add-on (`+ Nueva Cuenta` in UI, `X-Account-ID` header, separate SQLite session stores) — zero extra containers or paid licenses.
- **1-Click Home Assistant Assist (Text & Voice Notes)** — Authorize specific phone numbers inside HACS integration Options (or toggle via native `switch`) to talk directly to Assist via `stt` → `conversation.process` → `tts` Opus voice note (with live `recording` presence) or text replies.
- **Docker Standalone + Admin Control** — Run outside HA OS via [`docker-compose.yml`](docker-compose.yml) and `WA_*` env vars ([Standalone Guide](docs/DOCKER_STANDALONE.md)), get proactive HA startup/reconnect alerts, and run `!wa-status` / `!wa-diagnose` / `!wa-logs` from authorized admin numbers.
- **Full-Screen WhatsApp Web Dashboard Card (`v2.2.0`)** — Add `custom:whatsapp-studio-chat-card` to any Home Assistant dashboard for a live WhatsApp Web UI (multi-account switcher, inline photos/voice notes, browser mic recording, quick reactions & polls) that fills the screen below the top menu bar and right of the sidebar ([Dashboard Guide](docs/WHATSAPP_DASHBOARD.md)).
- **Official Blueprints, OpenAPI 3.0 & EN/ES/DE i18n** — Import 3 ready-made automations from `blueprints/automation/whatsapp_studio/`, browse [`docs/EXAMPLES.md`](docs/EXAMPLES.md), and inspect `GET /api/openapi.json` live in the UI.
- **Real-Time Bidirectional Stream** — Receive messages, resolved poll votes, and reactions over `/api/ws` WebSocket or HMAC-signed webhooks with LID-to-phone resolution and smart allowlists.

---

## Why Go (~30 MB RAM) Instead of Chromium?

Most self-hosted WhatsApp bridges run **WhatsApp Web inside headless Chromium / Puppeteer**, consuming 500 MB–1.5 GB of RAM on Raspberry Pi hardware. **WhatsApp Bridge Studio** runs as a single native Go binary (~30 MB RAM):

| Feature | WhatsApp Bridge Studio | Chromium / Puppeteer Bridges |
| :--- | :---: | :---: |
| **Memory Footprint** | **~30 MB RAM** | 500 MB – 1.5 GB RAM |
| **Raspberry Pi 3/4/5 (`aarch64`/`armv7`)** | Instant startup, minimal CPU | Heavy swap / frequent crashes |
| **Phone Linking** | **QR Code + 8-Digit Phone Code** | QR Code only |
| **Ingress Studio UI** | Built-in 5-tab dashboard | Basic logs or none |
| **Polls, Events, Reactions, Edits** | Built-in | Usually requires custom scripts |

<div align="center">
  <img src="docs/architecture-flow.png" alt="WhatsApp Bridge Studio Architecture Flow" width="100%" />
</div>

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
3. Click **Add**, check for updates, install **WhatsApp Bridge Studio**, adjust options, and **Start**.

### Step 2 — Native HACS Integration (Zero YAML, Recommended)

1. Open **HACS → Integrations → ⋮ → Custom repositories**.
2. Add `https://github.com/dariogemi/ha-whatsapp-bridge-app` (category: **Integration**), download **WhatsApp Bridge Studio**, and restart Home Assistant.
3. Go to **Settings → Devices & services → Add Integration → WhatsApp Bridge Studio** and connect to `http://local-whatsapp-bridge:8765` (or your add-on Hostname / LAN IP + optional `api_key`).
4. Enjoy UI-guided `whatsapp_studio.*` actions (including multi-recipient `send_message`, disappearing `expiration`, and `get_groups` notifications), per-chat `notify` entities, Assist/Admin `switch` entities, connectivity/counter sensors with last-event attributes, Repairs alerts, and native device triggers (`message_received`, `poll_vote_received`, `reaction_received`).

### Option 3 — Standalone Docker (HA Container / Core)

See [`docs/DOCKER_STANDALONE.md`](docs/DOCKER_STANDALONE.md) and [`docker-compose.yml`](docker-compose.yml) to run the Go gateway on any Docker host using `WA_*` environment variables. More automation recipes in [`docs/EXAMPLES.md`](docs/EXAMPLES.md).

---

## Quick Tour of the Studio Web UI (Ingress)

1. **Link without needing a second camera:** Open the Web UI from the sidebar and either scan the QR code or generate an **8-digit phone pairing code**.

<div align="center">
  <img src="docs/screenshot-dashboard.png" alt="Session & Dual Pairing Dashboard" width="100%" />
</div>

2. **Test rich messages without editing YAML:** Send text, URLs/PDFs, interactive polls with Home Assistant `action_ids`, calendar events, locations, or reactions right from the **Consola de Pruebas** tab.

<div align="center">
  <img src="docs/screenshot-console.png" alt="Multi-Type Test Console" width="100%" />
</div>

3. **Monitor incoming events in real time:** Inspect decrypted poll votes, incoming texts, and server diagnostics live inside **Eventos & Logs**.

<div align="center">
  <img src="docs/screenshot-events.png" alt="Live WebSocket Events & Server Logs" width="100%" />
</div>

---

## Ready-to-Use Home Assistant Recipes

```yaml
rest_command:
  whatsapp_send:
    url: "http://local-whatsapp-bridge:8765/api/ha-send"
    method: POST
    headers:
      Content-Type: "application/json"
      # Uncomment if api_key is configured:
      # X-API-Key: !secret whatsapp_bridge_api_key
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "group": group | default(""),
        "group_id": group_id | default(""),
        "message": message | default(""),
        "media_url": media_url | default(""),
        "filename": filename | default(""),
        "mentions": mentions | default([])
      } | tojson }}
    timeout: 60

  whatsapp_poll:
    url: "http://local-whatsapp-bridge:8765/api/poll"
    method: POST
    headers:
      Content-Type: "application/json"
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "group_id": group_id | default(""),
        "question": question,
        "options": options,
        "action_ids": action_ids | default([])
      } | tojson }}
    timeout: 30
```

> **Tip:** Check the **Hostname** on the add-on's **Info** tab if Supervisor assigns a hash prefix (e.g. `http://<slug>-whatsapp-bridge:8765/api/ha-send`) or use `http://homeassistant.local:8765/api/ha-send`.

<details>
<summary><strong>4 Copy-Paste Automation Recipes (Camera Alert, Night Alarm Poll, Group @Mention, Calendar Event)</strong></summary>

### 1. Front Door Camera Snapshot
```yaml
alias: "Alert: Front Door Snapshot on WhatsApp"
trigger:
  - platform: state
    entity_id: binary_sensor.front_door_person
    to: "on"
action:
  - service: camera.snapshot
    target:
      entity_id: camera.front_door
    data:
      filename: "/config/www/snapshots/front_door.jpg"
  - service: rest_command.whatsapp_send
    data:
      recipient: "15550199999"
      message: "Person detected at the front door."
      media_url: "http://homeassistant.local:8123/local/snapshots/front_door.jpg"
      filename: "front_door.jpg"
```

### 2. Actionable Night Alarm Poll
```yaml
alias: "Security: Night Alarm Poll"
trigger:
  - platform: time
    at: "23:00:00"
condition:
  - condition: state
    entity_id: alarm_control_panel.home
    state: "disarmed"
action:
  - service: rest_command.whatsapp_poll
    data:
      recipient: "15550199999"
      question: "House alarm is still disarmed. Arm night mode?"
      options:
        - "Arm Night Mode"
        - "Remind me in 30m"
        - "Leave Disarmed"
      action_ids:
        - "ALARM_NIGHT"
        - "SNOOZE_30"
        - "IGNORE"
```

### 3. Family Group Alert with `@Mention`
```yaml
alias: "Family: Garage Door Left Open"
trigger:
  - platform: state
    entity_id: cover.garage_door
    to: "open"
    for: "00:15:00"
action:
  - service: rest_command.whatsapp_send
    data:
      group: "Family Group"
      message: "The garage door has been open for 15 minutes!"
      mentions:
        - "15550199999"
```

### 4. Calendar Event Reminder
```yaml
rest_command:
  whatsapp_event:
    url: "http://local-whatsapp-bridge:8765/api/event"
    method: POST
    headers:
      Content-Type: "application/json"
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "name": name,
        "start_time": start_time,
        "location": location | default(""),
        "description": description | default("")
      } | tojson }}
```

</details>

---

## Configuration & Security Highlights

| Group | Options | Highlights |
| :--- | :--- | :--- |
| **Core** | `api_port` (`8765`), `default_country_code` (`"598"`), `allow_cors`, `auto_reconnect`, `log_level` | Native HA schema; CORS + PNA enabled for local web portals. |
| **Security** | `api_key`, `require_api_key` (`false`) | Constant-time auth across all `/api/*` routes. Supervisor Ingress (`172.30.32.2`) authenticated automatically. Generate strong secrets via `openssl rand -hex 32`. |
| **Privacy & Media** | `incoming_messages_mode`, `allowed_groups`, `allowed_numbers`, `detect_own_messages`, `incoming_log_level`, `media_download_path`, `media_max_mb` (`25`), `media_retention_days` (`14`) | Use `/media/whatsapp` for downloads (`/config/www` is blocked so private media is never exposed at `/local/`). |
| **Webhooks & Anti-Ban** | `webhook_url`, `webhook_secret`, `typing_simulation`, `broadcast_delay_ms` (`1500`) | Optional HMAC `X-WA-Signature: sha256=...`, typing indicator, and ±40% jittered broadcast queue. |

---

<details>
<summary><strong>Developer Reference — Complete HTTP & WebSocket API (v1.1.1)</strong></summary>

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/health` | Lightweight health probe (`{ok, bridge, connected, state, jid, version, account_id}`). |
| `GET` | `/api/ws` | Authenticated real-time WebSocket stream + JSON RPC actions (`ping`, `get_status`, `get_groups`, `send_message`, `send_poll`, `react`, `edit`, `revoke`). |
| `GET` | `/api/status` | Full runtime status, counters (`sent`, `received`, `failed`), LAN IPs, WS clients, active pairing code. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | QR PNG image or 8-digit phone pairing code (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | List joined groups/channels with IDs & admin status; update group name/photo. |
| `POST` | `/api/ha-send` / `/api/send` | Rich outbound messaging (`recipient`, `number`, `group`, `group_id`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`). Returns `message_id` & `chat_jid`. |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Create polls (with HA `action_ids`), calendar events, GPS pins, and vCards. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` | Message lifecycle actions using returned `message_id`. |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Queued multi-target broadcast with anti-ban jitter (`202 Accepted` + job tracking). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout` | Recent events, live logs, config inspection/editing, and session control. |

</details>

---

## License

- Built for personal home automation and self-hosted notifications. Distributed under the [MIT License](LICENSE).

## Disclaimer

This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
