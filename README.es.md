<div align="center">
  <img src="whatsapp_bridge/logo.png" alt="WhatsApp Bridge Studio" width="420" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Puente bidireccional ultraligero de WhatsApp en Go (<code>whatsmeow</code>, ~30 MB de RAM)</strong><br />
    Diseñado para <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi ARM64 / ARMv7 y x86_64) y <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Abrir tu instancia de Home Assistant y añadir el repositorio automáticamente." />
    </a>
  </p>
  <p>
    <img src="https://img.shields.io/badge/Version-1.1.0-gold.svg" alt="Versión 1.1.0" />
    <img src="https://img.shields.io/badge/License-MIT-gold.svg" alt="MIT License" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-blue.svg" alt="Arquitecturas" />
    <img src="https://img.shields.io/badge/Go-whatsmeow-00ADD8.svg" alt="Go whatsmeow" />
    <img src="https://img.shields.io/badge/Home%20Assistant-Ingress%20Ready-41BDF5.svg" alt="Home Assistant Ingress" />
  </p>
  <p>
    <a href="README.md">English</a> · <strong>Español</strong>
  </p>
</div>

---

## ¿Por qué WhatsApp Bridge Studio?

La mayoría de los puentes de WhatsApp autoalojados ejecutan **WhatsApp Web dentro de Chromium / Puppeteer**, consumiendo entre 500 MB y 1,5 GB de RAM y exigiendo demasiado a una Raspberry Pi.

**WhatsApp Bridge Studio** compila en un único binario nativo en **Go** usando [`whatsmeow`](https://github.com/tulir/whatsmeow):

- **~30 MB de RAM reales** — sin Chromium ni Node.js; corre fluido en Raspberry Pi 3/4/5 (`aarch64`, `armv7`) y mini PCs (`amd64`).
- **Vinculación Dual (QR + Código de 8 Dígitos)** — escaneá el QR o vinculá desde el mismo teléfono con código numérico (`POST /api/pair-phone`) dentro de HA Ingress.
- **Mensajería Rica, Grupos y Canales** — envío por número, nombre de grupo o `group_id` (`@g.us` / `@newsletter`), menciones, respuestas citadas, encuestas interactivas (`action_ids`), eventos de calendario, ubicación GPS, vCards, reacciones, editar/revocar y difusiones en cola con *jitter* anti-ban.
- **Bidireccionalidad por WebSocket (`/api/ws`) y Webhook** — eventos en tiempo real (`message_received`, `poll_vote_received`, `reaction_received`), resolución LID → teléfono, filtros de entrada y descarga segura a `/media/whatsapp`.
- **Seguridad Reforzada** — validación de `api_key` en todos los endpoints `/api/*`, Ingress autenticado únicamente desde el proxy del Supervisor (`172.30.32.2`), allowlist en `media_path` y bloqueo explícito de `/config/www`.

---

## Vista del Panel Web / Ingress

![WhatsApp Bridge Studio Panel Web](docs/screenshot-dashboard.png)

---

## Instalación en Home Assistant

### Opción 1 — Instalación en 1 clic (Recomendada)

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

### Opción 2 — Repositorio manual

1. En Home Assistant ve a **Ajustes → Apps → App Store**.
2. Pulsa **⋮** (arriba a la derecha) → **Repositorios** y pegá:
   ```text
   https://github.com/dariogemi/ha-whatsapp-bridge-app
   ```
3. Pulsa **Añadir**, busca actualizaciones, instalá **WhatsApp Bridge Studio**, ajustá tus parámetros e iniciá la App.
4. Abre la interfaz web por Ingress y vinculá con QR o con el código de 8 dígitos.

---

## Opciones de Configuración

| Opción | Por defecto | Descripción |
| :--- | :--- | :--- |
| `api_port` | `8765` | Puerto HTTP/WebSocket de la API y panel Studio (`8765/tcp`). |
| `api_key` | `""` | Clave secreta recomendada (≥ 16 caracteres) exigida en `X-API-Key` o `Authorization: Bearer` en `/api/*`. |
| `require_api_key` | `false` | Si está activo, exige que `api_key` tenga al menos 16 caracteres para iniciar. |
| `allow_cors` | `true` | Habilita CORS + `Access-Control-Allow-Private-Network: true` para portales locales. |
| `default_country_code` | `"598"` | Prefijo telefónico por defecto si el destinatario no incluye código de país. |
| `incoming_messages_mode` | `"all"` | Controla recepción: `all`, `disabled`, `groups_only`, `numbers_only`. |
| `incoming_log_level` | `"COMPACT"` | Nivel de detalle en logs de entrada: `FULL`, `COMPACT` o `NONE`. |
| `detect_own_messages` | `false` | Reenvía mensajes enviados por tu cuenta dentro de grupos. |
| `allowed_groups` / `allowed_numbers` | `[]` | Listas blancas opcionales para filtrar eventos entrantes. |
| `media_download_path` | `""` | Carpeta para guardar adjuntos recibidos (ej. `/media/whatsapp`; rechaza `/config/www`). |
| `media_max_mb` / `media_retention_days` | `25` / `14` | Límite por adjunto (MB) y limpieza automática por antigüedad (días). |
| `webhook_url` / `webhook_secret` | `""` | Webhook HTTP opcional con firma HMAC `X-WA-Signature: sha256=...`. |
| `typing_simulation` / `broadcast_delay_ms` | `false` / `1500` | Simulación breve de "escribiendo..." y espera base (±40% jitter) en difusiones. |

---

## Uso desde Home Assistant (`rest_command` y Automatizaciones)

```yaml
rest_command:
  whatsapp_send:
    url: "http://local-whatsapp-bridge:8765/api/ha-send"
    method: POST
    headers:
      Content-Type: "application/json"
      # Descomenta si configuras api_key:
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

> **Nota:** Revisá el **Nombre de host / Hostname** en la pestaña **Información** del add-on si Supervisor asigna un prefijo al slug (ej. `http://<slug>-whatsapp-bridge:8765/api/ha-send`) o usá la IP local de tu Home Assistant.

---

## Endpoints HTTP y WebSocket

| Método | Ruta | Función |
| :--- | :--- | :--- |
| `GET` | `/health` | Estado resumido `{ok, bridge, connected, state, jid, version, account_id}`. |
| `GET` | `/api/ws` | WebSocket autenticado en vivo (`status`, `qr`, `pairing_code`, `message_received`, `poll_vote_received`, `reaction_received`, `broadcast_done`) + RPC. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | Imagen QR PNG o código de vinculación de 8 dígitos (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | Lista grupos/canales con IDs y rol admin; actualiza asunto o foto. |
| `POST` | `/api/ha-send` / `/api/send` | Envío rico (`recipient`, `number`, `group`, `group_id`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`). |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Encuestas (con `action_ids`), eventos de calendario, GPS y tarjetas de contacto. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` | Reacciones, edición, borrado para todos y confirmación de lectura usando `message_id`. |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Difusión en cola con jitter anti-ban (`202 Accepted` + seguimiento por `job_id`). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout` | Historial de eventos, logs, configuración y control de sesión. |

---

## Licencia

- Proyecto de uso personal para domótica y notificaciones autoalojadas. Distribuido bajo [Licencia MIT](LICENSE).

## Aviso legal

Este proyecto no está afiliado, autorizado ni respaldado por WhatsApp ni por sus filiales. WhatsApp y las marcas relacionadas pertenecen a sus respectivos dueños. Usa un cliente no oficial y WhatsApp no permite bots ni clientes no oficiales, por lo que no hay garantía de que tu cuenta no sea bloqueada. Para uso empresarial crítico, usá la [API oficial de WhatsApp Business](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) o proveedores como Twilio.
