# Changelog

## 2.7.1 — STT `AudioSampleRates.SAMPLERATE_16000` Fix & TTS Stream Fallback
- **STT Enum Compatibility Fix (`assist_bridge.py`):** Fixed `AudioSampleRates.RATE_16000` → `SAMPLERATE_16000` (with safe `getattr` lookups for `BITRATE_16` and `CHANNEL_MONO`), fixing `whatsapp_studio.transcribe_audio` against Home Assistant's `stt` enum.
- **TTS Stream Fallback (`assist_bridge.py`):** Adds fallback from `tts.async_get_media_source_audio` to `tts.async_create_stream` for forward compatibility with newer Home Assistant Core releases.

## 2.7.0 — Native Voice Note STT & TTS Actions (`transcribe_audio` / `send_tts`) & HTTP Voice Pipeline
- **Two New Home Assistant Actions (`services.py`, `services.yaml`, `assist_bridge.py`):**
  - `whatsapp_studio.transcribe_audio`: fetches WhatsApp voice notes directly over HTTP (`GET /api/media/{id}`) — zero shared filesystem folders required — transcodes to 16 kHz mono PCM via `ffmpeg`, matches BCP-47 locales (`es` → `es-UY` / `es-ES`), and returns `{text, language}` from any HA `stt.*` entity (e.g., `stt.home_assistant_cloud`).
  - `whatsapp_studio.send_tts`: synthesizes text (stripping bot emojis/Markdown) through any HA `tts.*` entity and sends base64 audio to `POST /api/send` (`wa_studio_tts_*` anti-loop prefix) for automatic Ogg Opus PTT voice-note delivery with `"recording..."` presence.
- **Zero-Folder HTTP Audio Transport (`api.py`, `assist_bridge.py`):** Adds `WhatsAppStudioClient.async_get_media_bytes`, routes `media_base64` payloads cleanly to `/api/send`, and updates `WhatsAppAssistBridge` to work without `/media/whatsapp` mounts while preventing self-reply loops via `is_bot_tts_filename`.

## 2.6.1 — Complete WhatsApp List Membership, `@lid` Reconciliation & Archived List Visibility
- **Auto-Create `chats` Rows for List Members & Preserved Limit (`meta_store.go`, `chats.go`):** `SetChatListMember`, `ReplaceChatListMembers`, and SQLite startup migration now ensure every member of a WhatsApp List has a `chats` row, and `ListChats` / `/api/chats` never truncate active list members past the chat limit (raised default limit to `500`).
- **Show Archived Chats Inside Custom Lists (`whatsapp-studio-chat-card.js`, `ui/index.html`, `meta_store.go`):** List counts and `list:<id>` filter chips now include archived list members (badged with `📥`) instead of hiding them.
- **`@lid` Contact Merging & Sync AppState Handling (`main.go`, `sync.go`, `meta_store.go`):** Persists PN↔LID mappings from `HistorySync` & `Contact` events, reconciles lingering `@lid` rows via `MergeChatJID`, processes AppState events synchronously inside `FetchAppState`, hides localized system tabs (`"No leídos"`, `"Grupos"`), and runs a one-time full AppState re-sync on `2.6.1` startup.

## 2.6.0 — Universal Speaker Audio Playback, Bulk Chat Selection & Actions, Scrollable Lists Bar & Keyword Blueprint Upgrade
- **Universal Speaker Audio Playback (`whatsapp-studio-chat-card.js`, `ui/index.html`):** Routes audio playback through cached MP3 (`?format=mp3`) for consistent speaker output across Chrome, Edge, Safari, iOS, Android, and WebViews, and ensures `<audio>` starts unmuted with audible volume on play.
- **Bulk Chat Selection & Multi-Action Toolbar (`meta_store.go`, `chats.go`, `main.go`, `openapi.go`, `api.py`, `websocket_api.py`, UIs):** Adds `☑️` multi-select mode with **All / None**, **📥 Archive / 📤 Unarchive**, **✅ Mark Read**, **🔵 Mark Unread**, and **🗑️ Delete** (mirroring to SQLite + WhatsApp AppState via `POST /api/chats/bulk`, `/unread`, `/delete`, and `whatsapp_studio/bulk_chats`).
- **Horizontally Scrollable WhatsApp Lists Bar (`whatsapp-studio-chat-card.js`, `ui/index.html`):** Adds crisp single-row horizontal scrolling with `‹` / `›` navigation buttons, desktop mouse-wheel horizontal panning, and touch drag.
- **Keyword Blueprint Upgrade (`whatsapp_keyword_action.yaml`):** Adds `allow_own_messages` toggle for testing/triggering from the linked account in groups and makes `confirmation_message` optional (skipping static reply when blank so custom AI/Assist actions can reply dynamically).

## 2.5.0 — Chat Profile Pictures (Avatars), Complete WhatsApp Lists + Favorites Sync & Clean Media Availability UX
- **Chat & Group Profile Pictures (`avatars.go`, `chats.go`, `main.go`, `api.py`, `websocket_api.py`):** Fetches and caches WhatsApp user/group/community profile photos in `<storeDir>/avatars/` (24h TTL, 6h miss cache, concurrency-limited to 4, auto-invalidated via `*events.Picture`), exposed via `GET /api/chats/{jid}/avatar` and `whatsapp_studio/avatar` WebSocket command and rendered circularly in both the Lovelace Card and Ingress Chats UI.
- **Full WhatsApp Lists + ⭐ Favorites + Reordering Sync (`sync.go`, `meta_store.go`, `whatsapp-studio-chat-card.js`, `ui/index.html`):** Includes `WAPatchCriticalBlock`, handles raw `*events.AppState` `FavoritesAction` and `LabelReorderingAction`, normalizes unnamed `FAVORITES` to `"Favoritos"`, hides unnamed duplicate built-in presets (`UNREAD`, `GROUPS`, `ONE_ON_ONE`), and wraps filter chips cleanly with non-zero counts.
- **Clean Legacy Media UX & Audio Content-Type Fix (`meta_store.go`, `chats.go`, UIs):** Adds `media_available` to `StoredChatMessage` so historical uncached messages render clear contextual badges instead of broken images or dead grey Play buttons, serves Ogg Opus cleanly as `audio/ogg`, and tightens `needsMp3Fallback()` so Chromium/Edge/Safari browsers always receive the compatible format.

## 2.4.0 — Native Voice Notes (PTT), Universal Audio Transcoding & Zero-Config Media Cache
- **FFmpeg Voice Note Transcoding (`Dockerfile`, `audio.go`, `messaging.go`):** Automatically converts browser microphone recordings (`.webm`, `.mp4`/`.m4a` from Safari/iOS) and audio files (`.mp3`, `.wav`, `.aac`) into **Ogg Opus PTT voice notes** with real duration and waveform metadata, plus copies sent media to cache so your own outbound audios and photos play inline too.
- **Zero-Config Media Cache + Lazy History Download (`config.go`, `meta_store.go`, `inbound.go`, `sync.go`, `chats.go`):** Automatically stores media in private `/data/store/media` cache when `media_download_path` is left empty (with automatic retention cleanup and strict `/config/www` isolation), persists `media_meta_json` on `HistorySync` and live messages for on-demand lazy downloads, and serves `GET /api/media/{id}` with HTTP Range (`206 Partial Content`) and `?format=mp3` Safari/iOS fallback.
- **WhatsApp-Style Audio Player & Voice Recorder UX (`whatsapp-studio-chat-card.js`, `ui/index.html`, `api.py`, `websocket_api.py`):** Adds `1x / 1.5x / 2x` playback speed toggles, inline outbound/inbound media + `<video>` rendering, live recording timer (`0:04`) with **Preview / Send / Discard** controls and inline composer audio playback before sending, retry button for failed downloads, and clear HTTPS microphone guidance.

## 2.3.2 — Clean Chat Timeline, Live AppState Lists/Archived Sync, Blueprint Group Name Routing & Actionable UI Toasts
- **Service Coordinator Lookup Fix (`services.py`):** Filters non-coordinator internal flags (`_frontend_registered`, `_ws_registered`) in `_resolve_coordinator` so `whatsapp_studio.get_groups`, `send_message`, `send_poll`, and all other integration actions never fail with `'bool' object has no attribute ...`.
- **Full AppState Event Replay on Sync (`main.go`, `sync.go`):** Sets `client.EmitAppStateEventsOnFullSync = true` so `FetchAppState(..., fullSync=true)` replays `*events.LabelEdit`, `*events.LabelAssociationChat`, `*events.Archive`, and `*events.Pin` directly into SQLite (syncing WhatsApp Lists, Archived, and Pinned state reliably).
- **Clean Chronological Chats + Separate `contacts` Search Directory (`meta_store.go`, `sync.go`, `chats.go`, `websocket_api.py`):** Stops polluting `chats` with 1,000+ empty phonebook contacts (`last_ts=0, last_message=''`), cleans existing empty contact rows via SQLite startup migration, and exposes un-chatted contacts & groups in a dedicated `contacts` field rendered under **Contacts & Groups** when searching in both `custom:whatsapp-studio-chat-card` and Ingress `💬 Chats`.
- **Group Name Resolution in `recipient` & Blueprint Polish (`groups.go`, `camera_motion_poll.yaml`):** Automatically resolves WhatsApp group names passed inside `recipient` (e.g., `"Hogar"` in `camera_motion_poll.yaml`) without needing `group:` explicitly, and defaults `ha_base_url` to `"http://homeassistant:8123"`.
- **Clear Sync & Refresh Toast Feedback (`whatsapp-studio-chat-card.js`, `ui/index.html`):** Disables **🔄 Sync** with a spinner while running and shows a live confirmation banner (`Synced X chats · Y lists · Z archived` / `Refreshed · ...`).

## 2.3.1 — Newest-First Chat Sorting & App + HACS/Marketplace Ecosystem Docs
- **Newest-First Chat Ordering (`meta_store.go`, `chats.go`, `whatsapp-studio-chat-card.js`, `ui/index.html`):** Normalizes Unix-second timestamps across SQLite and API merging, sorts pinned chats first followed strictly by most-recent activity (`last_ts DESC`) without truncating recent chats before merging, and renders smart WhatsApp date/time labels (`HH:MM`, `Yesterday`/`Ayer`, `DD/MM`, `DD/MM/YY`).
- **Two-Piece Repository Architecture Highlighted (`DOCS.md`, `README.md`, `README.es.md`):** Clearly documents right at the top that `dariogemi/ha-whatsapp-bridge-app` ships **both** the standalone **Home Assistant App (Add-on / Docker Gateway)** with built-in Ingress `💬 Chats` AND the companion **Marketplace / HACS Integration (`whatsapp_studio`)** for native HA entities, 13 actions, Assist (Voice & Text), Blueprints, and the full-screen Lovelace Card.

## 2.3.0 — Individual Chats, Contacts, WhatsApp Lists, Pinned & Archived Sync
- **Full Individual 1:1 Chats & History Sync (`sync.go`, `chats.go`, `inbound.go`):** Handles `events.HistorySync`, `events.Contact`, and `whatsmeow`'s local contact store (`Contacts.GetAllContacts`) + LID-to-PN JID canonicalization so every individual 1:1 chat and contact appears with its real name and recent history (not only groups).
- **WhatsApp Lists, Pinned, Muted & Archived State (`meta_store.go`, `chats.go`):** Syncs and persists `chat_lists`, `chat_list_members`, `archived`, `pinned`, `pinned_at`, `mute_end_time`, and `marked_unread` via AppState patches (`WAPatchCriticalUnblockLow`, `WAPatchRegularHigh`, `WAPatchRegular`, `WAPatchRegularLow`).
- **Bi-Directional Sync Endpoints (`POST /api/chats/sync`, `POST /api/chats/{jid}/archive`, `POST /api/chats/{jid}/pin`):** Triggers on-demand sync and mirrors Archive/Pin/Mark-Read actions back to your phone via WhatsApp AppState.
- **Lovelace Card & App Ingress UI Parity (`whatsapp-studio-chat-card.js`, `ui/index.html`):** Added horizontally scrollable WhatsApp list filter chips (`All`, `Unread`, `Chats`, `Groups`, custom WhatsApp lists & `⭐ Favorites`), collapsible **📥 Archived (`N`)** view (excluding archived chats from main views), `📌` pinned sorting & indicators, `🔇` mute indicator, and **🔄 Sync WhatsApp** button.

## 2.2.2 — Native Ingress WhatsApp Web Chats, App Auto-Discovery & Multi-Account Triggers
- **Built-in `💬 Chats` Tab Inside App Ingress UI (`ui/index.html`):** Full split-pane WhatsApp Web chat client embedded directly in the Add-on/App sidebar UI — send/receive messages, view inline images/videos/voice notes, attach files, record microphone voice notes, launch polls, react with emojis, toggle full-screen (`⛶`), and start new chats with zero Marketplace/HACS setup required.
- **1-Click App URL Auto-Discovery (`config_flow.py`, `const.py`):** Automatically probes installed Supervisor `*_whatsapp_bridge` add-ons (defaulting to `http://53921abc-whatsapp-bridge:8765`, `local-whatsapp-bridge`, and `127.0.0.1`) during integration setup.
- **Multi-Account Device Trigger Scoping (`device_trigger.py`):** Scopes triggers by the selected device's `config_entry_id` when running multiple WhatsApp accounts, and adds `equals_text` + `from_group_id` filters.

## 2.2.1 — Dashboard Card Hardening & Commercial Documentation Polish
- **Frontend Card Hardening (`whatsapp-studio-chat-card.js`, `__init__.py`):** added idempotent `_async_register_frontend` called in both `async_setup` and `async_setup_entry`, added `getGridOptions()` for Sections view compatibility, and added post-transition viewport re-measurement on sidebar toggle.
- **Commercial Documentation Overhaul:** added full-screen Home Assistant WhatsApp Web card showcase screenshot, clear `type: panel` View YAML guide (`Configuration error` fix), 1-click My Home Assistant Blueprint/HACS buttons, and 3-way Go vs Node.js vs Chromium comparison.

## 2.2.0 — Full-Screen WhatsApp Web Dashboard Card & Chat History Engine
- **Full-Screen Lovelace Card (`custom:whatsapp-studio-chat-card`):** auto-registered by the HACS integration (`StaticPathConfig` + `add_extra_js_url`) with an authentic WhatsApp Web dark/light UI that fills 100% of the viewport below Home Assistant's top header and to the right of the left sidebar (adapting live to sidebar collapse, mobile drawers, and Lovelace Edit Mode).
- **SQLite Chat & Message Persistence (`meta_store.go`, `chats.go`):** stores up to 5,000 messages per account alongside unread counters, reaction tracking, `GET /api/chats`, `GET /api/chats/{jid}/messages`, `POST /api/chats/{jid}/read`, and authenticated `GET /api/media/{message_id}` streaming.
- **Browser Attachments & Voice Note Recording:** added `media_base64` support in `messaging.go` + secure Home Assistant WebSocket proxy commands (`whatsapp_studio/*`) so remote browsers and Nabu Casa work without exposing bridge API keys.

## 2.1.1 — Local Brand Assets & HACS Default Store Compliance
- **Local Brand Assets (`custom_components/whatsapp_studio/brand/`):** added native `icon.png`, `icon@2x.png`, `logo.png`, and `logo@2x.png` served by Home Assistant 2026.3+ Brands Proxy API.
- **Zero-Warning Hassfest & HACS Validation:** added `CONFIG_SCHEMA = cv.config_entry_only_config_schema(DOMAIN)` in `__init__.py`, added `"categories"` (`messaging_notifications.chat_apps`, `messaging_notifications.push_notifications`) in `manifest.json`, and removed `ignore: brands` from CI.

## 2.1.0 — Docker Standalone, Disappearing Messages, Switches, Admin Tools & German i18n
- **Docker Standalone + `WA_*` Env Overrides (`config.go`, `main.go`, `docker-compose.yml`):** ejecución directa sin HA Supervisor (HA Container / Core) con detección automática de entorno y soporte de 21 variables de entorno `WA_*`.
- **Mensajes temporales (`expiration`) y API de presencia (`POST /api/presence`):** soporte de `expiration` (segundos) en `send_message`, `send_broadcast`, `/api/ha-send` y `/api/send`, además de estado `recording` automático mientras Assist sintetiza notas de voz TTS Opus.
- **Multi-destinatario directo en `whatsapp_studio.send_message`:** acepta un número único, texto separado por comas o lista YAML (despachando automáticamente vía cola anti-ban cuando hay >1 destinatario).
- **Nuevas entidades y controles HACS:** plataforma `switch` (`Home Assistant Assist Bridge` y `Admin Proactive Alerts` sin reiniciar WebSocket), botón **Delete Session / New QR** (`POST /api/logout`), atributos de último mensaje/evento en el sensor de estado, y `name_filter` + `create_notification` (tabla Markdown en notificaciones) en `whatsapp_studio.get_groups`.
- **Alertas Proactivas y Comandos de Admin (`admin_tools.py`):** avisos opcionales al iniciar HA o reconectar tras caída (con duración) y comandos autorizados por WhatsApp (`!wa-status`, `!wa-diagnose`, `!wa-logs`, `!wa-reconnect`, `!wa-help`).
- **Traducción Alemana (`de.json`) y CI Automático (`.github/workflows/validate.yaml`):** soporte completo EN/ES/DE + validación automática con Hassfest, HACS Action, `go test` y `unittest`.

## 2.0.0 — Suite Premium (Multi-Cuenta + HA Assist Voz/Texto + Blueprints + OpenAPI)
- **Multi-Cuenta Nativa en 1 solo contenedor (`accounts.go`):** ejecuta múltiples números de WhatsApp simultáneos (~35 MB RAM totales) con perfiles separados bajo `/data/store/accounts/<id>`, migración transparente de `"default"`, endpoints `/api/accounts`, cabecera `X-Account-ID` / `?account_id=`, selector de cuentas en el panel Studio e instancias múltiples en la integración HACS (`account_id`).
- **Puente 1-Clic con Home Assistant Assist (`assist_bridge.py`):** respondé consultas de texto y **notas de voz** desde números autorizados usando HA **STT** (`stt.*`) → `conversation.process` → respuesta en texto o nota de voz **Opus TTS** (`tts.*`), configurable directo desde la UI de opciones en HACS.
- **Pack de 3 Blueprints Oficiales (`blueprints/automation/whatsapp_studio/`):** Alerta de cámara con encuesta accionable (`camera_motion_poll.yaml`), Resumen diario (`daily_home_digest.yaml`) y Comando por palabra clave con reacción emoji (`whatsapp_keyword_action.yaml`).
- **OpenAPI 3.0 embebido (`openapi.go`):** especificación en vivo en `GET /api/openapi.json` y explorador interactivo con botón *Copiar cURL* en la pestaña *Configuración & API*.

## 1.2.0 (HACS Native Integration) + 1.1.2 (Bridge)
- **Integración nativa HACS (`custom_components/whatsapp_studio`):** instalación cero-YAML con Config Flow, Reauth Flow, cliente WebSocket en tiempo real (`/api/ws`), entidades `notify` configurables por contacto/grupo, 13 acciones `whatsapp_studio.*` con selectores UI (`send_message`, `send_poll`, `send_event`, `send_location`, `send_contact`, `send_broadcast`, `react`, `edit_message`, `revoke_message`, `get_groups`, `set_group_subject`, `set_group_picture`, `pair_phone`), sensores de estado/contadores, botones de reconexión/diagnóstico, Device Triggers y alertas automáticas en *HA Repairs*.
- **Bridge `1.1.2`:** ignora Estados/Historias (`status@broadcast`) en `inbound.go`, limpia el ruido `[Database WARN]` cuando `log_level` no está en `debug`, y pasa el build `aarch64` de GitHub Actions a runner ARM nativo (`ubuntu-24.04-arm`).

## 1.1.1
- **Fix esquema Home Assistant Supervisor:** cambiado `webhook_url` de `"url?"` a `"str?"` en `config.yaml` (con validación HTTP/HTTPS en Go) para evitar el error `expected a URL` cuando `webhook_url` queda vacío `""`.

## 1.1.0
- **Seguridad reforzada:** autenticación `api_key` aplicada a todos los endpoints `/api/*` (con comparación en tiempo constante y `require_api_key` opcional ≥ 16 caracteres), validación de Ingress por IP de Supervisor (`172.30.32.2`) y protección anti-path-traversal en `media_path` (rechazando guardar entrantes bajo `/config/www`).
- **Vinculación dual:** código QR clásico + emparejamiento por **código numérico de 8 dígitos** (`POST /api/pair-phone`) desde el panel web.
- **Bidireccionalidad y WebSocket `/api/ws`:** captura de mensajes entrantes con resolución LID → teléfono, filtros (`incoming_messages_mode`, `allowed_groups`, `allowed_numbers`, `detect_own_messages`), descarga segura a `/media/whatsapp` con retención automática y webhook HMAC opcional.
- **Grupos, Canales y Mensajería Rica:** `GET /api/groups`, envío por `group`/`group_id`/`mentions`/`reply_to`/`gif_playback`/`view_once`, cambio de asunto/foto de grupo, encuestas (`POST /api/poll` con resolución SHA-256 de votos en `bridge_meta.db`), reacciones, edición, revocación, eventos de calendario, ubicación GPS, vCards y difusión en cola anti-ban (`POST /api/broadcast`).
- **Panel Web Studio renovado:** interfaz por pestañas para Sesión, Explorador de Grupos, Consola Multi-Tipo, Eventos en Vivo (WebSocket) y Configuración.
- **Retrocompatibilidad 100 %:** `GET /health`, `POST /api/ha-send` y `POST /api/send` preservan sus contratos v1.0.

## 1.0.0
- Lanzamiento inicial multi-arquitectura (`aarch64`, `amd64`, `armv7`) para Home Assistant OS y Marketplace.
- Core Go ultraligero basado en `whatsmeow` con UI web embebida compatible con Ingress.
- Vinculación QR visual, desvinculación/reconexión desde UI, envío directo de PDFs/imágenes desde URL (`POST /api/ha-send`), logs en vivo y configuración nativa en Home Assistant.
