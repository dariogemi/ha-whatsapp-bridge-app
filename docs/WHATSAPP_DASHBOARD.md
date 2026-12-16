# WhatsApp Web Full-Screen Dashboard Card (`v2.2.0`)

**WhatsApp Bridge Studio** bundles a native, zero-dependency Lovelace card (`custom:whatsapp-studio-chat-card`) served automatically by the HACS integration — **no manual HACS Frontend resource entry needed**.

In `fullscreen` mode (default), the card automatically measures Home Assistant's Shadow DOM layout to fill 100% of the viewport **below the top menu bar** and **to the right of the left navigation sidebar** (and adapts live when you collapse the sidebar, open on mobile, or switch into Dashboard Edit Mode).

---

## 1. 1-Click Full-Screen Dashboard View (Recommended)

1. In Home Assistant, go to **Settings → Dashboards → Add Dashboard** (e.g. *WhatsApp*).
2. Open the new dashboard → **✎ Edit → Add View → Panel (1 card)** (or any empty view).
3. Click **+ Add Card**, search for **WhatsApp Bridge Studio — Web Chat** (or paste YAML below):

```yaml
type: custom:whatsapp-studio-chat-card
layout_mode: fullscreen
theme: whatsapp_dark
```

Save and exit Edit Mode: the card immediately expands to fill the screen below Home Assistant's top header and to the right of the left menu bar.

---

## 2. Card Options

| Option | Default | Values / Description |
| :--- | :--- | :--- |
| `layout_mode` | `"fullscreen"` | `"fullscreen"` (below HA top bar, right of sidebar) or `"embedded"` (fits inside normal grid columns). |
| `theme` | `"whatsapp_dark"` | `"whatsapp_dark"`, `"whatsapp_light"`, or `"auto"` (follows HA dark/light mode). |
| `config_entry_id` | `""` | Optional specific multi-account integration instance ID (blank = switch accounts inside the card header). |
| `default_chat` | `""` | Optional chat JID (e.g. `15550199999@s.whatsapp.net` or `1203630001@g.us`) to open immediately. |
| `height` | `"660px"` | Card height when `layout_mode: embedded`. |

---

## 3. Features Included

- **Multi-Account Switcher:** Switch between your linked WhatsApp numbers directly in the top-left header.
- **Live Sync via HA WebSocket Proxy:** Real-time incoming/outgoing messages and emoji reactions without exposing your bridge `api_key` to the browser (works seamlessly through Nabu Casa / remote HTTPS).
- **Rich Media & Voice Notes:** Inline photos (with lightbox zoom), `<audio>` playback for voice notes, PDF downloads, 📎 file attachment upload, and 🎤 browser microphone voice note recording.
- **Polls, Replies & Quick Reactions:** Hover any bubble to reply (`↩`) or react (`👍 ❤️ 😂 😮 😢 🙏`), or click `📊` to launch an interactive WhatsApp poll right from the chat header.

> **Tip for inbound media:** Set `media_download_path: "/media/whatsapp"` in the WhatsApp Bridge Studio add-on configuration (or `WA_MEDIA_DOWNLOAD_PATH=/media/whatsapp` in Docker Standalone) so received photos, voice notes, and documents stream inline inside the card.
