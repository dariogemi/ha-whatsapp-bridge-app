# WhatsApp Bridge Studio — Documentación (v1.1.0)

Puente ultraligero en Go (`whatsmeow`) para vincular tu WhatsApp mediante código QR o código de 8 dígitos y automatizar envíos, grupos, encuestas y eventos en tiempo real desde Home Assistant.

## Puesta en marcha rápida
1. Configura tus preferencias en la pestaña **Configuración** (puerto, código de país, API Key recomendada ≥ 16 caracteres, filtros entrantes).
2. Inicia la App y abre **Abrir interfaz web** (panel Ingress en la barra lateral).
3. Escanea el código QR desde **WhatsApp → Dispositivos vinculados → Vincular dispositivo**, o genera un **código de 8 dígitos** desde la pestaña *Sesión*.
4. La sesión persiste en `/data/store/whatsapp.db` y los metadatos de encuestas/eventos en `/data/store/bridge_meta.db`.

## Seguridad
- Cuando `api_key` está configurada (y si `require_api_key: true`, debe tener al menos 16 caracteres), **todos los endpoints `/api/*`** exigen `X-API-Key` o `Authorization: Bearer <token>`.
- El panel **Ingress** dentro de Home Assistant funciona automáticamente validando la IP del proxy de Supervisor (`172.30.32.2`).
- Nunca configures `media_download_path` dentro de `/config/www`: Home Assistant sirve esa carpeta sin autenticación en `/local/`. Usa `/media/whatsapp`.

## Uso desde Home Assistant (`rest_command`)
```yaml
rest_command:
  whatsapp_send_astrology:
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

## Endpoints principales (v1.1.0)
- `GET /health`: estado resumido `{ok, bridge, connected, qr_pending, state, jid, uptime_sec, version, account_id}`.
- `GET /api/ws`: WebSocket autenticado en tiempo real (`status`, `qr`, `pairing_code`, `message_received`, `poll_vote_received`, `reaction_received`, `broadcast_done`) + RPC.
- `POST /api/pair-phone`: vinculación por código de 8 dígitos sin cámara (`phone`).
- `GET /api/groups`, `POST /api/group/subject`, `POST /api/group/picture`: gestión y consulta de grupos y canales.
- `POST /api/ha-send` y `POST /api/send`: admiten `recipient`, `number`, `group`, `group_id`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing` (devuelven `message_id` y `chat_jid`).
- `POST /api/poll`, `POST /api/event`, `POST /api/location`, `POST /api/contact`, `POST /api/react`, `POST /api/edit`, `POST /api/revoke`, `POST /api/mark-read`.
- `POST /api/broadcast`, `GET /api/jobs`: difusión secuencial en cola con jitter anti-ban.
- `GET /api/events`, `GET /api/logs`, `GET/POST /api/config`, `GET /api/qr.png`, `POST /api/reconnect`, `POST /api/logout`.

## Disclaimer

This project is not affiliated, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
