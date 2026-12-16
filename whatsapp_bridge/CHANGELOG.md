# Changelog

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
