<div align="center">
  <img src="whatsapp_bridge/logo.png" alt="WhatsApp Bridge Studio" width="420" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Ultra-lightweight WhatsApp Gateway in Go (<code>whatsmeow</code>, ~30 MB RAM)</strong><br />
    Built for <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi ARM64 / ARMv7 &amp; x86_64) and <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled." />
    </a>
  </p>
  <p>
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

Most self-hosted WhatsApp bridges wrap **WhatsApp Web inside headless Chromium / Puppeteer**, consuming 500 MB–1.5 GB of RAM and struggling on Raspberry Pi hardware.

**WhatsApp Bridge Studio** is compiled to a single native **Go binary** using [`whatsmeow`](https://github.com/tulir/whatsmeow):

- **~30 MB RAM footprint** — zero Chromium, zero Node.js, runs smoothly on Raspberry Pi 3/4/5 (`aarch64`, `armv7`) and mini PCs (`amd64`).
- **Home Assistant Ingress UI** — scan your WhatsApp QR code, inspect connection state, test messages, and read live logs directly inside the Home Assistant sidebar.
- **Native HA Configuration Schema** — change API port, optional API key, default country code, CORS/PNA headers, auto-reconnect, and log level right from **Settings → Apps → WhatsApp Bridge Studio → Configuration**.
- **Send Text, Camera Snapshots, PDFs, Images & Media by URL** — `POST /api/ha-send` accepts a local or HTTP `media_url`, fetches it in memory, detects MIME type, and sends it cleanly without cluttering disk storage.
- **Persistent Device Pairing** — WhatsApp session keys live in `/data/store/whatsapp.db` across restarts and updates.

---

## Web UI & Ingress Preview

![WhatsApp Bridge Studio Web UI](docs/screenshot-dashboard.png)

---

## Installation in Home Assistant

### Option 1 — One-Click Install (Recommended)

Click the badge below and confirm adding `https://github.com/dariogemi/ha-whatsapp-bridge-app` to your Home Assistant instance:

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

### Option 2 — Manual Repository Setup

1. In Home Assistant, open **Settings → Apps → App Store** (or **Add-ons → Add-on Store**).
2. Click the **⋮** menu (top right) → **Repositories**.
3. Paste:
   ```text
   https://github.com/dariogemi/ha-whatsapp-bridge-app
   ```
4. Click **Add**, close the dialog, then click **⋮ → Check for updates**.
5. Select **WhatsApp Bridge Studio** → **Install** → configure options → **Start**.
6. Click **Open Web UI** (or enable **Show in sidebar**) and scan the QR code from WhatsApp on your phone (**Linked Devices → Link a Device**).

---

## Configuration Options

All options are managed directly in Home Assistant (**App → Configuration**):

| Option | Default | Description |
| :--- | :--- | :--- |
| `api_port` | `8765` | HTTP API & embedded UI port (`8765/tcp`). |
| `api_key` | `""` | Optional secret required in `X-API-Key` or `Authorization: Bearer <key>` on `/api/ha-send`, `/api/send`, and `/api/config`. |
| `allow_cors` | `true` | Enables CORS + `Access-Control-Allow-Private-Network: true` headers for browser-based HA portals. |
| `default_country_code` | `"598"` | Default calling code prepended when the recipient omits a country prefix (change to your country code, e.g. `1`, `34`, `54`, `52`). |
| `log_level` | `"info"` | Log verbosity (`debug`, `info`, `warn`, `error`). |
| `auto_reconnect` | `true` | Automatically re-establishes the WhatsApp WebSocket connection after transient drops. |

---

## Home Assistant `rest_command` & Automation Examples

Add this to your `configuration.yaml`:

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
        "message": message | default(""),
        "media_url": media_url | default(""),
        "filename": filename | default("")
      } | tojson }}
    timeout: 60
```

> **Note:** If you added the add-on via a GitHub repository URL and your Supervisor assigns a repository hash slug instead of `local-whatsapp-bridge`, check the **Hostname** shown in the add-on's **Info** page in Home Assistant (for example `http://<slug>-whatsapp-bridge:8765/api/ha-send`) or use `http://homeassistant.local:8765/api/ha-send`.

### Example Automation — Send Front Door Snapshot on Motion

```yaml
alias: "Notify: Front Door Motion on WhatsApp"
trigger:
  - platform: state
    entity_id: binary_sensor.front_door_person
    to: "on"
action:
  - service: camera.snapshot
    target:
      entity_id: camera.front_door
    data:
      filename: "/config/www/snapshots/front_door_latest.jpg"
  - service: rest_command.whatsapp_send
    data:
      recipient: "15550199999"
      message: "Person detected at the front door."
      media_url: "http://192.168.1.50:8123/local/snapshots/front_door_latest.jpg"
      filename: "front_door.jpg"
```

---

## HTTP API Endpoints

| Method | Endpoint | Purpose |
| :--- | :--- | :--- |
| `GET` | `/health` | Health check returning `{ok, bridge, connected, qr_pending, state, jid, uptime_sec}`. |
| `GET` | `/api/status` | Runtime status, LAN IPs, message counter, and last error. |
| `GET` | `/api/qr.png` | PNG QR code while pairing (`204` once already connected). |
| `POST` | `/api/ha-send` | Sends text and/or media fetched from `media_url` (`recipient`, `message`, `media_url`, `filename`). |
| `POST` | `/api/send` | Sends text or local container `media_path` (`recipient`, `message`, `media_path`, `filename`). |
| `POST` | `/api/reconnect` | Restarts the WhatsApp socket without wiping session keys. |
| `POST` | `/api/logout` | Unlinks current device and generates a fresh QR code. |
| `GET` | `/api/logs` | Recent gateway log buffer. |
| `GET`/`POST` | `/api/config` | Read/update active configuration. |

---

## Disclaimer & License

- Built for personal home automation and self-hosted notifications. Use responsibly and in accordance with WhatsApp Terms of Service.
- Licensed under the [MIT License](LICENSE).


## Disclaimer

This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
