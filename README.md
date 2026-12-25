<div align="center">
  <img src="docs/hero-banner.png" alt="WhatsApp Bridge Studio" width="100%" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>The Ultra-Light, Native Go WhatsApp Suite for Home Assistant (~30 MB RAM)</strong><br />
    Full-Screen WhatsApp Web Card · Multi-Account in 1 Container · 1-Click Assist AI (Text &amp; Voice) · Zero Cloud Fees
  </p>
  <p>
    <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app/releases/latest">
      <img src="https://img.shields.io/github/v/release/dariogemi/ha-whatsapp-bridge-app?style=for-the-badge&color=d4af37&label=Release" alt="Latest Release" />
    </a>
    <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app/actions/workflows/validate.yaml">
      <img src="https://img.shields.io/github/actions/workflow/status/dariogemi/ha-whatsapp-bridge-app/validate.yaml?style=for-the-badge&label=Hassfest%20%26%20HACS" alt="CI Status" />
    </a>
    <img src="https://img.shields.io/badge/RAM-~30%20MB-34d399?style=for-the-badge" alt="~30 MB RAM" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-38bdf8?style=for-the-badge" alt="Architectures" />
    <img src="https://img.shields.io/badge/i18n-EN%20%7C%20ES%20%7C%20DE-a78bfa?style=for-the-badge" alt="Languages EN ES DE" />
    <img src="https://img.shields.io/badge/License-MIT-gold?style=for-the-badge" alt="MIT License" />
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Add Add-on Repository to Home Assistant" />
    </a>
    &nbsp;
    <a href="https://my.home-assistant.io/redirect/hacs_repository/?owner=dariogemi&repository=ha-whatsapp-bridge-app&category=integration">
      <img src="https://my.home-assistant.io/badges/hacs_repository.svg" alt="Open HACS Repository in Home Assistant" />
    </a>
  </p>
  <p>
    <strong>English</strong> · <a href="README.es.md">Español</a> · <a href="docs/WHATSAPP_DASHBOARD.md">Full-Screen Card</a> · <a href="docs/EXAMPLES.md">Examples</a> · <a href="docs/DOCKER_STANDALONE.md">Docker</a> · <a href="whatsapp_bridge/CHANGELOG.md">Changelog</a>
  </p>
</div>

---

## Two Pieces in One Repository: Home Assistant App + Marketplace / HACS Integration

This repository (`dariogemi/ha-whatsapp-bridge-app`) includes **both** components so you can start simple or unlock full Home Assistant automation:

1. **Home Assistant App (Add-on) / Docker Gateway** *(Settings → Apps → App Store)*: Ultralight ~30 MB Go engine with QR + 8-digit pairing, multi-account profiles, REST/WebSocket/OpenAPI, and a built-in **💬 Chats (WhatsApp Web)** tab inside the sidebar Ingress UI (works standalone).
2. **Home Assistant Marketplace / HACS Integration (`whatsapp_studio`)** *(Settings → Marketplace / HACS → Integration, same repo URL)*: Auto-detects the running App in 1 click and unlocks the full-screen **Lovelace Card** (`custom:whatsapp-studio-chat-card`), native HA entities (`sensor`, `switch`, `button`, `notify`), **20 `whatsapp_studio.*` actions**, **Direct Camera Snapshots (`camera_entity_id`)**, **Hybrid Google Nest / Alexa Speaker Intercom with Auto Volume Restore**, **AI Inbox with 1-Click Scope Control**, **1-Click Assist AI (Text & Voice)**, multi-account Device Triggers, and **4 official Blueprints**.

---

## Full-Screen WhatsApp Web Inside Home Assistant (`v2.10.1`)

Turn any Home Assistant view — or open the **💬 Chats** tab built directly into the App's sidebar Ingress panel — into a live **WhatsApp Web** interface (`custom:whatsapp-studio-chat-card` bundled with the HACS/Marketplace integration, or standalone inside the App):

<div align="center">
  <img src="docs/screenshot-ha-whatsapp-card.png" alt="WhatsApp Web Full-Screen Dashboard Card inside Home Assistant" width="100%" />
</div>

- **Pixel-Fitted Viewport:** Expands seamlessly below Home Assistant's top bar and right of the sidebar (adapts live to sidebar collapse, mobile drawers, and Dashboard Edit Mode).
- **1:1 Chats, Avatars, Bulk Selection & Horizontally Scrollable Lists:** Displays circular contact & group profile photos, active conversations in strict newest-first chronological order, a horizontally scrollable **WhatsApp Lists & `⭐ Favoritos`** chip bar (`‹` / `›` + wheel + touch), `☑️` multi-select toolbar (**Select All, Archive, Unarchive, Read, Unread, Delete**), and 1-click Pin/Archive & `🔄` Sync.
- **Multi-Account, Voice Notes (PTT) & Live Media Cache:** Switch WhatsApp numbers in the header, listen to inbound & outbound voice notes with `1x / 1.5x / 2x` speed controls (including Safari/iOS MP3 fallback and zero-config private caching), record microphone voice notes with live preview & automatic Ogg Opus PTT transcoding, inspect camera snapshots/videos inline, react with emojis, and launch interactive polls — all proxied securely over Home Assistant WebSocket (works remotely via Nabu Casa without exposing your bridge API key).

---

## Why WhatsApp Bridge Studio?

Most WhatsApp gateways for Home Assistant wrap **headless Chromium** or heavy **Node.js/Baileys** runtimes. **WhatsApp Bridge Studio** compiles into a single native Go binary (`whatsmeow`) with a full-featured HACS integration in one unified monorepo:

| Capability | WhatsApp Bridge Studio | Node.js / Baileys Bridges | Chromium / Puppeteer Bridges |
| :--- | :---: | :---: | :---: |
| **Memory Footprint** | **~30–35 MB RAM** | ~150–300+ MB RAM | 500 MB – 1.5 GB RAM |
| **Multi-Account in 1 Container** | **Native (`+ New Account` UI)** | Separate containers | Separate containers |
| **Full-Screen WhatsApp Web Card** | **Built-in (`whatsapp-studio-chat-card`)** | Not included | No HA card |
| **1-Click HA Assist (Text & Voice)** | **Native (`STT` → `Assist` → `TTS Opus`)** | Requires custom YAML | Not included |
| **HA Version Compatibility** | **HA `>= 2024.6.0`** | Often requires bleeding-edge HA | Varies |
| **Phone Linking** | **QR Code + 8-Digit Code** | QR / Pairing | QR only |
| **Polls, Calendar, vCard, `expiration`** | **All Built-in + OpenAPI 3.0** | Partial | Custom scripts |
| **HA OS + Docker Standalone** | **Both (`WA_*` env vars included)** | Both | Heavy on Pi |

<div align="center">
  <img src="docs/architecture-flow.png" alt="WhatsApp Bridge Studio Architecture Flow" width="100%" />
</div>

---

## Everything Included Out of the Box

- **Zero-YAML HACS Integration (`custom_components/whatsapp_studio`):** 20 UI-guided `whatsapp_studio.*` actions — including **Direct Camera Snapshots (`camera_entity_id`)**, **Hybrid Home Speaker Announcements (`announce` for Google Nest/Cast & Alexa with automatic volume boost/restore)**, **AI Inbox (`get_recent_messages`, `get_chats`, `get_chat_messages`, `mark_chat_read` with 1-click `🚫🤖` Scope Control & prompt-injection tagging)**, `transcribe_audio` STT, `send_tts` Opus PTT voice replies, multi-recipient `send_message`, and auto-expiring `expiration` timers — plus per-chat `notify` entities, `switch` toggles, diagnostic `button` entities, native **Device Triggers**, and **HA Repairs**.
- **1-Click Home Assistant Assist (Text & Voice Notes):** Authorize trusted numbers in Options to talk directly to Assist via `stt` → `conversation.process` → text or **Opus voice note** reply (with live `recording...` presence).
- **Proactive Admin Alerts & Commands:** Optional HA startup and reconnect-downtime alerts plus authorized WhatsApp commands (`!wa-status`, `!wa-diagnose`, `!wa-logs`, `!wa-reconnect`, `!wa-help`).
- **Group & Channel Discovery:** Inspect IDs in the Ingress Studio UI or run `whatsapp_studio.get_groups` with `create_notification: true` for an instant Markdown table in HA Notifications.
- **EN / ES / DE Native Localization:** Full English, Spanish, and German UI translations.

---

## Documentation Hub

| Guide | What's Inside |
| :--- | :--- |
| [**Full-Screen WhatsApp Card**](docs/WHATSAPP_DASHBOARD.md) | 1-step `type: panel` View YAML, card options, dark/light/auto themes, troubleshooting |
| [**Automation Examples**](docs/EXAMPLES.md) | Disappearing camera alerts, multi-recipient alerts, interactive polls, Assist, `!wa-*` admin commands |
| [**Docker Standalone Guide**](docs/DOCKER_STANDALONE.md) | [`docker-compose.yml`](docker-compose.yml) & full `WA_*` environment variable reference for HA Container/Core |
| [**Add-on Docs & Changelog**](whatsapp_bridge/CHANGELOG.md) | Release history (`v2.10.1`) and Supervisor add-on details |

---

## Quick Start (Zero YAML)

### Step 1 — Install the Gateway (Choose Add-on or Docker)
- **Home Assistant OS / Supervised:** Click **Add Add-on Repository** above (or add `https://github.com/dariogemi/ha-whatsapp-bridge-app` in **Settings → Apps → App Store → Repositories**), install **WhatsApp Bridge Studio**, and click **Start**.
- **Docker Standalone (HA Container / Core):** Use [`docker-compose.yml`](docker-compose.yml) and follow [`docs/DOCKER_STANDALONE.md`](docs/DOCKER_STANDALONE.md).

Open the Studio Web UI and link your WhatsApp via **QR Code** or **8-digit phone pairing code** (works on a single phone with no second camera).

### Step 2 — Install the Native HACS Integration
1. Click **Open HACS Repository** above (or add `https://github.com/dariogemi/ha-whatsapp-bridge-app` as a custom **Integration** repository in HACS) and download **WhatsApp Bridge Studio**.
2. **Restart Home Assistant** once, then go to **Settings → Devices & services → Add Integration → WhatsApp Bridge Studio** — the setup wizard auto-detects your installed App (`http://53921abc-whatsapp-bridge:8765` / `http://local-whatsapp-bridge:8765`).
3. *(Optional)* Add extra entries with distinct `account_id` values (`work`, `alerts`, etc.) for multi-account setups.

### Step 3 — Open Your Full-Screen WhatsApp Dashboard
Create a **Panel (1 card)** dashboard view and paste this complete View YAML (see [`docs/WHATSAPP_DASHBOARD.md`](docs/WHATSAPP_DASHBOARD.md)):

```yaml
type: panel
title: Whatsapp
icon: mdi:whatsapp
show_icon_and_title: true
cards:
  - type: custom:whatsapp-studio-chat-card
    layout_mode: fullscreen
    theme: whatsapp_dark
```

---

## 1-Click Official Blueprints

Import any ready-to-use automation directly into Home Assistant:

| Blueprint | What It Does | 1-Click Import |
| :--- | :--- | :---: |
| **Camera Motion + Actionable Poll** | Sends camera snapshot + interactive poll (`Arm Siren`, `Porch Lights`, `Dismiss`) and runs your chosen HA actions when voted. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fcamera_motion_poll.yaml) |
| **Daily Smart Home Digest** | Scheduled morning summary with weather and custom HA status templates to a contact or family group. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fdaily_home_digest.yaml) |
| **Keyword Command + Emoji Reaction** | Listens for authorized keywords, reacts with an acknowledgment emoji, executes HA actions, and quotes a reply. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fwhatsapp_keyword_action.yaml) |

---

## Studio Web Panel Tour (Ingress)

<details>
<summary><strong>Preview the 5-tab Gateway Console, Dual Pairing & Live WebSocket Inspector</strong></summary>

<div align="center">
  <img src="docs/screenshot-dashboard.png" alt="Session & Dual Pairing Dashboard" width="100%" />
  <br /><br />
  <img src="docs/screenshot-console.png" alt="Multi-Type Test Console" width="100%" />
  <br /><br />
  <img src="docs/screenshot-events.png" alt="Live WebSocket Events & Server Logs" width="100%" />
</div>

</details>

---

## Configuration & Security Highlights

| Group | Options | Highlights |
| :--- | :--- | :--- |
| **Core** | `api_port` (`8765`), `default_country_code` (`"598"`), `allow_cors`, `auto_reconnect`, `log_level` | Native HA schema & `WA_*` env overrides; CORS + PNA enabled for local web portals. |
| **Security** | `api_key`, `require_api_key` (`false`) | Constant-time auth across all `/api/*` routes. `/health` and `/api/ha-send` stay open by default on trusted LANs; Supervisor Ingress (`172.30.32.2`) authenticated automatically. |
| **Privacy & Media** | `incoming_messages_mode`, `allowed_groups`, `allowed_numbers`, `detect_own_messages`, `incoming_log_level`, `media_download_path`, `media_max_mb` (`25`), `media_retention_days` (`14`) | Use `/media/whatsapp` for downloads (`/config/www` is blocked so private media is never exposed at `/local/`). |
| **Webhooks & Anti-Ban** | `webhook_url`, `webhook_secret`, `typing_simulation`, `broadcast_delay_ms` (`1500`) | Optional HMAC `X-WA-Signature: sha256=...`, typing indicator, and ±40% jittered broadcast queue. |

---

<details>
<summary><strong>Advanced: REST API & Legacy <code>rest_command</code> YAML Reference (v2.10.1)</strong></summary>

> Interactive OpenAPI 3.0.3 schema available live at `GET /api/openapi.json` and inside the **Configuración & API** tab.

### HTTP & WebSocket Endpoints
| Method | Route | Purpose |
| :--- | :--- | :--- |
| `GET` | `/health` | Public health probe (`{ok, bridge, connected, state, jid, version, account_id}`). |
| `GET` | `/api/ws` | Authenticated real-time WebSocket stream (`status`, `qr`, `pairing_code`, `message_received`, `message_sent`, `poll_vote_received`, `reaction_received`, `broadcast_done`) + JSON RPC. |
| `GET` / `POST` / `DELETE` | `/api/accounts`, `/api/accounts/{id}` | Manage multi-account profiles (`X-Account-ID` / `?account_id=`). |
| `GET` | `/api/chats`, `/api/chats/{jid}/messages` | Paginated SQLite chat list & conversation history for the WhatsApp Web card. |
| `POST` / `GET` | `/api/chats/{jid}/read`, `/api/media/{message_id}` | Reset unread counter & stream stored media attachments securely. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | QR PNG image or 8-digit phone pairing code (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | List joined groups/channels with IDs & admin status; update group name/photo. |
| `POST` | `/api/ha-send` / `/api/send` | Rich outbound messaging (`recipient`, `number`, `group`, `group_id`, `media_url`, `media_path`, `media_base64`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`, `expiration`). |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Polls (with HA `action_ids`), calendar events, GPS pins, and vCards. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` / `/api/presence` | Reactions, edits, revokes, read receipts, and chat/account presence (`composing`, `recording`, `paused`). |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Queued multi-target broadcast with anti-ban jitter (`202 Accepted` + job tracking). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout`, `/api/openapi.json` | Event history, logs, runtime config, session control, and OpenAPI 3.0.3 spec. |

### Legacy `rest_command` Snippet
```yaml
rest_command:
  whatsapp_send:
    url: "http://local-whatsapp-bridge:8765/api/ha-send"
    method: POST
    headers:
      Content-Type: "application/json"
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "message": message | default(""),
        "media_url": media_url | default(""),
        "expiration": expiration | default(0)
      } | tojson }}
    timeout: 60
```

</details>

---

## More Home Assistant Projects by [@dariogemi](https://github.com/dariogemi)

Pair **WhatsApp Bridge Studio** with our companion open-source projects to build a complete, privacy-first Home Assistant AI & desktop ecosystem:

| Project | What It Does | Links |
| :--- | :--- | :--- |
| **🤖 [FreeAI Manager](https://github.com/dariogemi/freeai-manager)** | Unified multi-provider AI gateway & Home Assistant manager (**App + HACS**) with bulk API key import, smart model routing, and privacy filtering — the ideal brain behind WhatsApp Assist & AI Inbox. | [GitHub](https://github.com/dariogemi/freeai-manager) · [Add App](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Ffreeai-manager) |
| **🖥️ [HA Companion for Windows (x86)](https://github.com/dariogemi/home-assistant-companion-windows-x86)** | Native lightweight Home Assistant Companion app for Windows 8 / 8.1 / 10 / 11 (32-bit & 64-bit) with official installer & documentation. | [GitHub](https://github.com/dariogemi/home-assistant-companion-windows-x86) |

---

## License & Disclaimer

- Distributed under the [MIT License](LICENSE).
- This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. It relies on an unofficial client (`whatsmeow`), and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview).
