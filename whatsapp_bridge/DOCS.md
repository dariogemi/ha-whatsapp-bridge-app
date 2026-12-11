# WhatsApp Bridge Studio — Documentación

Puente ultraligero para vincular tu WhatsApp mediante código QR y enviar mensajes, Dossiers PDF e imágenes (`Story 9:16`) directamente desde automatizaciones de Home Assistant o portales web.

## Puesta en marcha rápida
1. Configura tus preferencias en la pestaña **Configuración** (puerto, código de país, API Key opcional).
2. Inicia la App y abre **Abrir interfaz web** (panel Ingress en la barra lateral).
3. Escanea el código QR desde tu teléfono (**WhatsApp → Dispositivos vinculados → Vincular dispositivo**).
4. La sesión queda guardada de forma persistente en `/data/store/whatsapp.db`.

## Uso desde Home Assistant (`rest_command`)
```yaml
rest_command:
  whatsapp_send_astrology:
    url: "http://local-whatsapp-bridge:8765/api/ha-send"
    method: POST
    headers:
      Content-Type: "application/json"
    payload: >
      {{ {
        "recipient": recipient | default(""),
        "message": message | default(""),
        "media_url": media_url | default(""),
        "filename": filename | default("")
      } | tojson }}
    timeout: 60
```

## Endpoints disponibles
- `GET /health`: devuelve `{ok, bridge, connected, qr_pending, state, jid, uptime_sec}`.
- `POST /api/ha-send`: envía texto o archivo descargado desde `media_url` (`recipient`, `message`, `media_url`, `filename`).
- `POST /api/send`: envío compatible con rutas locales.
- `GET /api/qr.png`, `POST /api/reconnect`, `POST /api/logout`, `GET /api/logs`.


## Disclaimer

This project is not affiliated with, authorized, or endorsed by WhatsApp or any of its subsidiaries. WhatsApp and related names and marks are trademarks of their respective owners. It relies on an unofficial client, and WhatsApp does not allow bots or unofficial clients, so there is no guarantee your account will not be blocked. For critical business use, prefer the [official WhatsApp Business API](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) or providers such as Twilio.
