<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/hero-banner.png" alt="WhatsApp Bridge Studio" width="100%" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Private, Ultra-Light Bidirectional WhatsApp Gateway for Home Assistant</strong><br />
    Powered by native Go (<code>whatsmeow</code>) · ~30 MB RAM · Zero Chromium · Zero Cloud Fees
  </p>
  <p>
    <img src="https://img.shields.io/badge/Bridge%20&%20HACS-2.10.0-gold.svg" alt="Version 2.10.0" />
    <img src="https://img.shields.io/badge/RAM-~30%20MB-34d399.svg" alt="~30 MB RAM" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-blue.svg" alt="Architectures" />
    <img src="https://img.shields.io/badge/Home%20Assistant-Ingress%20Ready-41BDF5.svg" alt="Ingress Ready" />
    <img src="https://img.shields.io/badge/License-MIT-gold.svg" alt="MIT License" />
  </p>
  <p>
    <strong>English (Add-on Docs)</strong> · <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/README.es.md">Leer en Español</a> · <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app">GitHub Repository</a>
  </p>
</div>

---

## Two Complementary Pieces Included in This Repository (App + Marketplace / HACS)

The repository [`dariogemi/ha-whatsapp-bridge-app`](https://github.com/dariogemi/ha-whatsapp-bridge-app) ships **both** parts of the suite in one unified project:

| Component | How to Install | What It Gives You |
| :--- | :--- | :--- |
| **1. Home Assistant App (Add-on / Docker Gateway)** | **Settings → Apps → App Store → Repositories** → add `https://github.com/dariogemi/ha-whatsapp-bridge-app` (or [`docker-compose.yml`](https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/docker-compose.yml)) | Runs the ultralight **~30 MB Go (`whatsmeow`) engine**, multi-account manager, QR + 8-digit pairing, REST/WebSocket/OpenAPI 3.0, and the built-in **💬 Chats (WhatsApp Web)** tab directly inside the sidebar Ingress panel (**works 100% standalone**). |
| **2. Marketplace / HACS Integration (`whatsapp_studio`)** | **Settings → Marketplace → Add from link** (or **HACS → Custom repositories**, category **Integration**) → add the **same URL** `https://github.com/dariogemi/ha-whatsapp-bridge-app` | Auto-detects the running App in 1 click (`http://53921abc-whatsapp-bridge:8765` / `local-whatsapp-bridge:8765`) and adds native HA entities (`sensor`, `binary_sensor`, `switch`, `button`, `notify`), 13 `whatsapp_studio.*` actions, **1-Click Assist AI (Text & Voice)**, multi-account Device Triggers, 3 Blueprints, and the full-screen Lovelace Card (`custom:whatsapp-studio-chat-card`). |

> **Need both?** Start with the **App** to connect WhatsApp and use **💬 Chats** right away in the sidebar; then add the **Marketplace / HACS Integration** from the exact same GitHub link whenever you want Lovelace dashboard cards, HA automations, `notify` entities, or Assist voice control.

---

## What You Can Build

Turn WhatsApp into a fast, two-way smart home interface without paying per-message cloud fees or bogging down your Raspberry Pi:

- **Camera & Doorbell Alerts** — Send instant motion snapshots or video clips directly to your phone or family group.
- **Interactive Security Polls** — Ask *"Front door motion detected — what should we do?"* and map each poll option directly to a Home Assistant `action_id`.
- **Family Group Broadcasts & `@Mentions`** — Find your group or channel ID in 1 click from the built-in explorer and ping specific family members.
- **Calendar Events & GPS Locations** — Push scheduled maintenance reminders or shared locations right into chat.
- **PDFs, Reports & Voice Notes** — Deliver generated PDF dossiers, images (`view_once` supported), or Ogg Opus audio notes.
- **Real-Time Automations** — Listen to incoming messages, poll votes, and emoji reactions over the authenticated WebSocket (`/api/ws`) or signed webhooks.

---

## Why Go (~30 MB RAM) Instead of Chromium?

Most self-hosted WhatsApp bridges wrap **WhatsApp Web inside headless Chromium / Puppeteer**, consuming 500 MB–1.5 GB of RAM on Raspberry Pi hardware. **WhatsApp Bridge Studio** compiles into a single native Go binary using `whatsmeow`:

| Feature | WhatsApp Bridge Studio | Chromium / Puppeteer Bridges |
| :--- | :---: | :---: |
| **Memory Footprint** | **~30 MB RAM** | 500 MB – 1.5 GB RAM |
| **Raspberry Pi 3/4/5 (`aarch64`/`armv7`)** | Instant startup, minimal CPU | Heavy swap / frequent crashes |
| **Phone Linking** | **QR Code + 8-Digit Phone Code** | QR Code only |
| **Ingress Studio UI** | Built-in 5-tab dashboard | Basic logs or none |
| **Polls, Events, Reactions, Edits** | Built-in | Usually requires custom scripts |

<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/architecture-flow.png" alt="WhatsApp Bridge Studio Architecture Flow" width="100%" />
</div>

---

## Quick Start in 3 Simple Steps

### Step 1 — Configure Basics & Start
Open the **Configuration** tab, verify your `default_country_code` (e.g. `1`, `34`, `54`, `598` — prepended automatically to local numbers), optionally set an `api_key`, save, and click **Start**.

### Step 2 — Link Your Phone (QR or 8-Digit Code)
Click **Open Web UI** (or enable **Show in sidebar**). Inside the **Session & Pairing** tab:
- Scan the **QR code** from **WhatsApp → Linked Devices → Link a Device**, **OR**
- Enter your phone number and click **Generar Código de 8 Dígitos** to pair from the **very same phone** without needing a second camera.

<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/screenshot-dashboard.png" alt="Session & Dual Pairing Dashboard" width="100%" />
</div>

Your encrypted session persists safely in `/data/store/whatsapp.db` across restarts and updates.

### Step 3 — Test & Watch Events in Real Time
Use the **Consola de Pruebas** tab to test messages, camera URLs, polls, calendar events, GPS pins, or reactions without touching YAML:

<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/screenshot-console.png" alt="Multi-Type Test Console" width="100%" />
</div>

Switch to **Eventos & Logs** to watch live incoming messages, resolved poll votes, and server diagnostics over the built-in WebSocket stream:

<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/screenshot-events.png" alt="Live WebSocket Events & Server Logs" width="100%" />
</div>

---

## Ready-to-Use Home Assistant Integration (HACS — Zero YAML)

Install the companion **`whatsapp_studio`** custom integration via HACS to get native `whatsapp_studio.*` actions in the UI, `notify` entities per contact/group, live connectivity & counter sensors, diagnostic buttons, Repairs alerts, and native automation triggers without writing `rest_command` YAML:

1. In Home Assistant, open **HACS → Integrations → ⋮ → Custom repositories**.
2. Add `https://github.com/dariogemi/ha-whatsapp-bridge-app` with category **Integration**, download **WhatsApp Bridge Studio**, and restart Home Assistant.
3. Go to **Settings → Devices & services → Add Integration → WhatsApp Bridge Studio** — it auto-detects `http://53921abc-whatsapp-bridge:8765` / `http://local-whatsapp-bridge:8765` (or enter your Docker host IP + optional `api_key`) and submit.

Use **Configure** on the integration entry anytime to add saved contacts or groups as native `notify` entities, enable the **1-Click Home Assistant Assist Bridge** (answer authorized text and voice notes via STT → Assist → TTS), or call actions directly in Automations (`whatsapp_studio.send_message`, `whatsapp_studio.send_poll`, `whatsapp_studio.send_event`, `whatsapp_studio.send_broadcast`, `whatsapp_studio.react`, `whatsapp_studio.edit_message`, `whatsapp_studio.get_groups`, and more).

<div align="center">
  <img src="https://raw.githubusercontent.com/dariogemi/ha-whatsapp-bridge-app/main/docs/screenshot-ha-whatsapp-card.png" alt="WhatsApp Web Full-Screen Card in Home Assistant" width="100%" />
</div>

### Built-in Ingress Chats, Avatars, Bulk Actions, Voice Notes PTT & Lists (`v2.10.0`)
- **Built-in `💬 Chats` Tab in App Ingress UI:** Chat, sync 1:1 contacts & custom WhatsApp Lists, filter Archived chats, send/receive media, record voice notes, launch polls, pin/archive, and react directly from the App sidebar UI even without installing the HACS/Marketplace integration.
- **Full-Screen WhatsApp Web Card (`custom:whatsapp-studio-chat-card`):** Bundled automatically inside the HACS integration — adapts below Home Assistant's top header and right of the sidebar ([Dashboard Guide](https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/docs/WHATSAPP_DASHBOARD.md)).
- **Multi-Account in One Add-on (~35 MB total RAM):** Click **+ Nueva Cuenta** in the Studio Web UI to link additional WhatsApp numbers cleanly inside the same container (`X-Account-ID` / `?account_id=<id>`), then add extra entries in Home Assistant targeting each `account_id`.
- **Docker Standalone Ready (`WA_*` env vars):** Run outside HA OS / Supervisor using [`docker-compose.yml`](https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/docker-compose.yml) and [Standalone Guide](https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/docs/DOCKER_STANDALONE.md).
- **Disappearing Messages, Switches & Admin Tools:** Add `expiration` (seconds) to alerts, toggle Assist/Admin Alerts from native `switch` entities, use `!wa-status` / `!wa-diagnose` / `!wa-logs` from authorized admin numbers, and inspect matching groups via `create_notification: true`.
- **3 Ready-to-Import Blueprints** in [`blueprints/automation/whatsapp_studio/`](https://github.com/dariogemi/ha-whatsapp-bridge-app/tree/main/blueprints/automation/whatsapp_studio): Camera Motion Alert + Actionable Poll, Daily Home Digest, and Keyword Command + Emoji Reaction.
- **Interactive OpenAPI 3.0 Spec:** Available live at `GET /api/openapi.json` and inside the **Configuración & API** tab with 1-click *Copy cURL*.
- **Full EN / ES / DE Translations:** Native English, Spanish, and German localization in HACS.

---

## Alternative: YAML `rest_command` Recipes

First, add reusable `rest_command` entries in your Home Assistant `/config/configuration.yaml` (check your add-on's **Hostname** on the **Info** tab, e.g. `local-whatsapp-bridge` or `<slug>-whatsapp-bridge`):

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

  whatsapp_event:
    url: "http://local-whatsapp-bridge:8765/api/event"
    method: POST
    headers:
      Content-Type: "application/json"
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "group_id": group_id | default(""),
        "name": name,
        "start_time": start_time,
        "location": location | default(""),
        "description": description | default("")
      } | tojson }}
    timeout: 30
```

### Recipe 1 — Camera Snapshot Alert on Motion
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

### Recipe 2 — Interactive Security Poll
```yaml
alias: "Security: Interactive Night Alarm Poll"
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

### Recipe 3 — Family Group Alert with `@Mention`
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

### Recipe 4 — Calendar Event Reminder
```yaml
alias: "Reminder: Filter Maintenance Calendar Event"
trigger:
  - platform: state
    entity_id: input_boolean.hvac_filter_due
    to: "on"
action:
  - service: rest_command.whatsapp_event
    data:
      recipient: "15550199999"
      name: "Replace HVAC Filter"
      start_time: "{{ (now() + timedelta(days=1)).strftime('%Y-%m-%dT10:00:00') }}"
      location: "Utility Room"
      description: "Triggered automatically by Home Assistant."
```

---

## Configuration Guide (Plain English)

### Core Settings
| Option | Default | What it does |
| :--- | :--- | :--- |
| `api_port` | `8765` | Port for the HTTP API, WebSocket, and Studio web panel. |
| `default_country_code` | `"598"` | Country prefix added automatically when a recipient has no country code. |
| `allow_cors` | `true` | Allows local Home Assistant browser portals to talk directly to the bridge. |
| `auto_reconnect` | `true` | Automatically recovers the WhatsApp connection after temporary network drops. |
| `log_level` | `"info"` | Console log detail (`debug`, `info`, `warn`, `error`). |

### Privacy & Incoming Filters
| Option | Default | What it does |
| :--- | :--- | :--- |
| `incoming_messages_mode` | `"all"` | Choose `all`, `disabled` (send-only), `groups_only`, or `numbers_only`. |
| `allowed_groups` | `[]` | Optional list of group names or IDs allowed to trigger incoming events. |
| `allowed_numbers` | `[]` | Optional list of phone numbers (without `+`) allowed in `numbers_only` / DM filtering. |
| `detect_own_messages` | `false` | Forward messages sent from your own phone inside group chats. |
| `incoming_log_level` | `"COMPACT"` | `COMPACT` logs sender/type only, `FULL` logs message body, `NONE` suppresses incoming logs. |
| `media_download_path` | `""` | Where received media files are saved (leave empty to skip downloading). |
| `media_max_mb` / `media_retention_days` | `25` / `14` | Max attachment size (MB) and auto-cleanup window in days (`0` disables cleanup). |

> **Security Tip — Never use `/config/www` for received media:**
> Everything inside `/config/www` is served **without authentication** at `/local/`. Always point `media_download_path` to `/media/whatsapp` (the bridge explicitly blocks `/config/www`).

### Security & Webhooks
| Option | Default | What it does |
| :--- | :--- | :--- |
| `api_key` | `""` | Shared secret required on all `/api/*` endpoints via `X-API-Key` or `Authorization: Bearer`. Generate one with `openssl rand -hex 32`. |
| `require_api_key` | `false` | When `true`, refuses startup unless `api_key` has **at least 16 characters**. Home Assistant Ingress UI (`172.30.32.2`) works automatically without entering the key. |
| `webhook_url` | `""` | Optional HTTP/HTTPS endpoint to receive incoming events by POST JSON. |
| `webhook_secret` | `""` | Optional secret to sign webhooks with header `X-WA-Signature: sha256=...`. |

### Anti-Ban Safeguards
| Option | Default | What it does |
| :--- | :--- | :--- |
| `typing_simulation` | `false` | Briefly shows *"typing..."* / *"recording..."* (1–2s) before sending. |
| `broadcast_delay_ms` | `1500` | Base pause between recipients in `/api/broadcast` with ±40% randomized human jitter. |

---

## FAQ & Troubleshooting

- **Can I link WhatsApp if I only have one phone?**
  Yes! In the **Session & Pairing** tab, enter your phone number and click **Generar Código de 8 Dígitos**, then enter that code in WhatsApp → *Linked Devices → Link with phone number instead*.
- **How do I find a Group or Channel ID?**
  Open the **Grupos & Canales** tab in the Studio Web UI and click **Copiar ID** next to any group or channel.
- **Will updating the add-on unlink my WhatsApp?**
  No. Your keys stay safely in `/data/store/whatsapp.db` across restarts and updates.
- **How do I avoid WhatsApp account restrictions?**
  Use a dedicated secondary number if sending frequent automations, avoid bulk spam, enable `broadcast_delay_ms` jitter for multi-recipient alerts, and keep `typing_simulation` for natural chat flows.

---

<details>
<summary><strong>Developer Reference — Complete HTTP & WebSocket API (v2.10.0)</strong></summary>

### HTTP Endpoints
| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/health` | Public health probe `{ok, bridge, connected, qr_pending, state, jid, api_port, uptime_sec, mode, service, version, account_id}`. |
| `GET` | `/api/status` | Full runtime status, `messages_sent`, `messages_received`, `messages_failed`, `ws_clients`, LAN IPs, active pairing code. |
| `GET` | `/api/qr.png` | PNG QR code while pairing (`204 No Content` once connected). |
| `POST` | `/api/pair-phone` | Generate 8-digit pairing code (`{"phone": "15550199999"}`). |
| `GET` | `/api/groups` | List joined groups & subscribed channels (`?refresh=true` bypasses 60s cache). |
| `POST` | `/api/group/subject` | Update group name (`group` or `group_id`, `subject`). |
| `POST` | `/api/group/picture` | Update group photo (`group` or `group_id`, `media_url` or allowlisted `media_path`). |
| `POST` | `/api/ha-send` | Send text/media from URL or `media_base64` (`recipient`/`number`/`group`/`group_id`, `message`, `media_url`, `filename`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`, `expiration`). Returns `message_id` & `chat_jid`. |
| `POST` | `/api/send` | Same rich options using allowlisted container `media_path` (`/media`, `/share`, `/config/www`) or `media_base64`. |
| `GET` | `/api/chats` | List WhatsApp chats ordered by latest activity and unread counts. |
| `GET` / `POST` | `/api/chats/{jid}/messages`, `/api/chats/{jid}/read` | Fetch paginated chat message history or reset unread counter. |
| `GET` | `/api/media/{message_id}` | Stream stored inbound media attachment with allowlist verification. |
| `POST` | `/api/presence` | Update chat or account presence (`composing`, `recording`, `paused`, `available`, `unavailable`). |
| `POST` | `/api/poll` | Send interactive poll (`question`, `options` [2–12], `allow_multiple_answers`, `action_ids`). |
| `POST` | `/api/event` | Send calendar event (`name`, `start_time`, optional `end_time`, `location`, `description`, `join_link`, `call_type`). |
| `POST` | `/api/location` | Send GPS pin (`latitude`, `longitude`, `name`, `address`). |
| `POST` | `/api/contact` | Send vCard contact (`display_name`, `phone` or `vcard`). |
| `POST` | `/api/react` | React with emoji to `message_id` (`emoji`, empty removes reaction). |
| `POST` | `/api/edit` | Edit a previously sent message (`message_id`, `message`). |
| `POST` | `/api/revoke` | Delete/revoke a sent message for everyone (`message_id`). |
| `POST` | `/api/mark-read` | Mark incoming `message_ids` as read. |
| `POST` | `/api/broadcast` | Queued multi-target broadcast (`targets`, `message`, optional `media_url`, `sync`). Returns `202 Accepted` + `job_id`. |
| `GET` | `/api/jobs`, `/api/jobs/{id}` | Check queued/completed broadcast job results. |
| `GET` | `/api/events`, `/api/logs` | Recent persisted events (`bridge_meta.db`) and gateway log buffer. |
| `GET` / `POST` | `/api/config` | Read active configuration (or update in Windows Desktop mode). |
| `POST` | `/api/reconnect`, `/api/logout` | Restart WhatsApp WebSocket or unlink device for fresh QR. |

### WebSocket `/api/ws`
Connect with `Authorization: Bearer <api_key>` (or `?token=<api_key>`). Every message uses the versioned envelope:
```json
{
  "v": 1,
  "type": "poll_vote_received",
  "account_id": "default",
  "seq": 42,
  "ts": "2026-12-16T18:22:05Z",
  "data": {
    "poll_id": "3EB09F4C12A890B1",
    "voter": "15550199999",
    "selected_options": ["Sound Alarm"],
    "selected_action_ids": ["ALARM_ON"]
  }
}
```
Supported server events: `status`, `qr`, `pairing_code`, `message_received`, `poll_vote_received`, `reaction_received`, `broadcast_done`.
Supported client JSON RPC actions: `ping`, `get_status`, `get_groups`, `send_message`, `send_poll`, `react`, `edit`, `revoke`.

</details>

---

## License

- Distributed under the [MIT License](https://github.com/dariogemi/ha-whatsapp-bridge-app/blob/main/LICENSE).

## Disclaimer

This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
