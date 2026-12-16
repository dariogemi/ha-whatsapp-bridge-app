<div align="center">
  <img src="docs/hero-banner.png" alt="WhatsApp Bridge Studio" width="100%" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Puente bidireccional privado y ultraligero de WhatsApp para Home Assistant (~30 MB RAM)</strong><br />
    Compilado nativamente en Go (<code>whatsmeow</code>) para <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi <code>aarch64</code> / <code>armv7</code> y <code>amd64</code>) y <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Abrir tu instancia de Home Assistant y añadir el repositorio automáticamente." />
    </a>
  </p>
  <p>
    <img src="https://img.shields.io/badge/Versión-2.2.0-gold.svg" alt="Versión 2.2.0" />
    <img src="https://img.shields.io/badge/RAM-~30%20MB-34d399.svg" alt="~30 MB RAM" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-blue.svg" alt="Arquitecturas" />
    <img src="https://img.shields.io/badge/Go-whatsmeow-00ADD8.svg" alt="Go whatsmeow" />
    <img src="https://img.shields.io/badge/Home%20Assistant-Ingress%20Ready-41BDF5.svg" alt="Home Assistant Ingress" />
    <img src="https://img.shields.io/badge/License-MIT-gold.svg" alt="MIT License" />
  </p>
  <p>
    <a href="README.md">English</a> · <strong>Español</strong> · <a href="whatsapp_bridge/CHANGELOG.md">Changelog</a>
  </p>
</div>

---

## ¿Qué podés automatizar?

Convertí WhatsApp en un canal de doble vía privado y sin costos por mensaje para tu hogar inteligente:

- **Alertas con Foto y Video de Cámaras** — Enviá capturas instantáneas de timbre o detección de personas directo desde tus automatizaciones.
- **Encuestas Interactivas de Seguridad** — Preguntá *"Movimiento en la entrada — ¿qué hacemos?"* (`POST /api/poll`) y dispará acciones en HA según lo que vote la familia (`action_ids`).
- **Grupos Familiares, Canales y `@Menciones`** — Copiá el ID de cualquier grupo o canal en 1 clic desde el explorador integrado, mencioná personas o actualizá el nombre y foto del grupo.
- **Eventos de Calendario, GPS, Temporales y PDFs** — Enviá recordatorios agendables en WhatsApp, ubicaciones, vCards, informes PDF, fotos *ver una vez* (`view_once`), mensajes temporales (`expiration`), presencia (`recording`/`composing`) y notas de voz Ogg Opus.
- **Multi-Cuenta Nativa (~35 MB RAM totales)** — Ejecutá múltiples números de WhatsApp dentro del mismo add-on (`+ Nueva Cuenta` en la UI, cabecera `X-Account-ID`, sesiones separadas) sin contenedores extra ni licencias pagas.
- **Puente 1-Clic con HA Assist (Texto y Notas de Voz)** — Habilitá números autorizados desde Opciones en HACS (o desde la entidad `switch`) para hablar con Assist usando `stt` → `conversation.process` → respuesta por texto o nota de voz Opus (mostrando *grabando audio...*) vía `tts`.
- **Docker Standalone y Control Admin** — Ejecutá fuera de HA OS con [`docker-compose.yml`](docker-compose.yml) y variables `WA_*` ([Guía Standalone](docs/DOCKER_STANDALONE.md)), recibí alertas proactivas de arranque/reconexión y usá `!wa-status` / `!wa-diagnose` / `!wa-logs` desde números admin autorizados.
- **Tarjeta WhatsApp Web Full-Screen en Home Assistant (`v2.2.0`)** — Agregá `custom:whatsapp-studio-chat-card` a cualquier dashboard para tener una interfaz fiel a WhatsApp Web (multi-cuenta, fotos y audios inline, grabación de notas de voz desde el navegador, reacciones y encuestas) adaptada al 100% debajo del menú superior y a la derecha de la barra lateral ([Guía del Dashboard](docs/WHATSAPP_DASHBOARD.md)).
- **Blueprints Oficiales, OpenAPI 3.0 e i18n EN/ES/DE** — Importá 3 automatizaciones listas desde `blueprints/automation/whatsapp_studio/`, consultá [`docs/EXAMPLES.md`](docs/EXAMPLES.md) y explorá `GET /api/openapi.json` directo en el panel.
- **Automatizaciones en Tiempo Real** — Escuchá mensajes entrantes, votos de encuestas y reacciones por WebSocket (`/api/ws`) o webhook firmado con HMAC, con resolución LID → teléfono y listas blancas.

---

## ¿Por qué Go (~30 MB RAM) en vez de Chromium?

La mayoría de los puentes autoalojados ejecutan **WhatsApp Web dentro de Chromium / Puppeteer**, consumiendo entre 500 MB y 1,5 GB de RAM en una Raspberry Pi. **WhatsApp Bridge Studio** corre en un único binario nativo en Go (~30 MB de RAM):

| Característica | WhatsApp Bridge Studio | Puentes con Chromium / Puppeteer |
| :--- | :---: | :---: |
| **Consumo de Memoria** | **~30 MB RAM** | 500 MB – 1,5 GB RAM |
| **Raspberry Pi 3/4/5 (`aarch64`/`armv7`)** | Arranque instantáneo, CPU mínima | Uso intenso de swap / cierres |
| **Vinculación del Teléfono** | **Código QR + Código de 8 Dígitos** | Solo código QR |
| **Panel Studio por Ingress** | Panel completo de 5 pestañas | Logs básicos o sin UI |
| **Encuestas, Eventos, Reacciones, Editar** | Incluido de fábrica | Requiere scripts externos |

<div align="center">
  <img src="docs/architecture-flow.png" alt="Arquitectura WhatsApp Bridge Studio" width="100%" />
</div>

---

## Instalación en Home Assistant

### Opción 1 — Instalación en 1 clic (Recomendada)

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

### Opción 2 — Repositorio manual

1. En Home Assistant ve a **Ajustes → Apps → App Store** (o **Complementos → Tienda**).
2. Pulsa **⋮** (arriba a la derecha) → **Repositorios** y pegá:
   ```text
   https://github.com/dariogemi/ha-whatsapp-bridge-app
   ```
3. Pulsa **Añadir**, buscá actualizaciones, instalá **WhatsApp Bridge Studio**, ajustá las opciones e **Iniciá**.

### Paso 2 — Integración Nativa HACS (Cero YAML, Recomendado)

1. Abrí **HACS → Integraciones → ⋮ → Repositorios personalizados**.
2. Pegá `https://github.com/dariogemi/ha-whatsapp-bridge-app` con categoría **Integración**, descargá **WhatsApp Bridge Studio** y reiniciá Home Assistant.
3. Ve a **Ajustes → Dispositivos y servicios → Añadir integración → WhatsApp Bridge Studio** y conectá a `http://local-whatsapp-bridge:8765` (o el Hostname/IP de tu add-on + `api_key` opcional).
4. Usá directamente desde la interfaz las acciones `whatsapp_studio.*` (incluyendo envío multi-destinatario, temporizador `expiration` y tabla de grupos en notificaciones), entidades `notify` por contacto/grupo, switches para Assist y Alertas Admin, sensores con atributos del último evento, botones de sesión/diagnóstico y triggers nativos (`message_received`, `poll_vote_received`, `reaction_received`).

### Opción 3 — Docker Standalone (HA Container / Core)

Consultá [`docs/DOCKER_STANDALONE.md`](docs/DOCKER_STANDALONE.md) y [`docker-compose.yml`](docker-compose.yml) para correr el puente Go en cualquier servidor Docker usando variables `WA_*`. Más recetas en [`docs/EXAMPLES.md`](docs/EXAMPLES.md).

---

## Recorrido rápido por el Panel Studio (Ingress)

1. **Vinculá sin necesitar otra cámara:** Abrí la interfaz web desde la barra lateral y escaneá el QR o generá un **código numérico de 8 dígitos** directo desde el celular.

<div align="center">
  <img src="docs/screenshot-dashboard.png" alt="Panel de Sesión y Vinculación Dual" width="100%" />
</div>

2. **Probá envíos avanzados sin tocar YAML:** Enviá mensajes, URLs/PDFs, encuestas interactivas con `action_ids` de HA, eventos de calendario, ubicación GPS o reacciones desde **Consola de Pruebas**.

<div align="center">
  <img src="docs/screenshot-console.png" alt="Consola de Pruebas Multi-Tipo" width="100%" />
</div>

3. **Seguí todo en vivo:** Visualizá mensajes recibidos, votos descifrados y logs del servidor en tiempo real en **Eventos & Logs**.

<div align="center">
  <img src="docs/screenshot-events.png" alt="Eventos en Tiempo Real y Logs" width="100%" />
</div>

---

## Recetas listas para Home Assistant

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

> **Nota:** Revisá el **Nombre de host / Hostname** en la pestaña **Información** del add-on si Supervisor asigna un prefijo al slug (ej. `http://<slug>-whatsapp-bridge:8765/api/ha-send`) o usá `http://homeassistant.local:8765/api/ha-send`.

<details>
<summary><strong>4 Automatizaciones listas para copiar (Alerta Cámara, Encuesta Alarma, Grupo con @Mención, Evento Calendario)</strong></summary>

### 1. Captura de cámara ante movimiento
```yaml
alias: "Alerta: Persona en la entrada por WhatsApp"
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
      message: "Se detectó una persona en la entrada."
      media_url: "http://homeassistant.local:8123/local/snapshots/front_door.jpg"
      filename: "front_door.jpg"
```

### 2. Encuesta interactiva de alarma nocturna
```yaml
alias: "Seguridad: Encuesta de alarma nocturna"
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
      question: "La alarma sigue desactivada. ¿Activamos modo noche?"
      options:
        - "Activar modo noche"
        - "Recordar en 30 min"
        - "Dejar desactivada"
      action_ids:
        - "ALARM_NIGHT"
        - "SNOOZE_30"
        - "IGNORE"
```

### 3. Aviso al grupo familiar con `@mención`
```yaml
alias: "Familia: Portón abierto hace 15 min"
trigger:
  - platform: state
    entity_id: cover.garage_door
    to: "open"
    for: "00:15:00"
action:
  - service: rest_command.whatsapp_send
    data:
      group: "Family Group"
      message: "¡El portón del garaje lleva 15 minutos abierto!"
      mentions:
        - "15550199999"
```

### 4. Recordatorio como evento de calendario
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

## Seguridad y Privacidad (Resumen)

| Bloque | Opciones clave | Detalles |
| :--- | :--- | :--- |
| **Seguridad** | `api_key`, `require_api_key` (`false`) | Validación en tiempo constante en todos los `/api/*`. Ingress (`172.30.32.2`) autorizado automáticamente. Generá claves fuertes con `openssl rand -hex 32`. |
| **Filtros y Medios** | `incoming_messages_mode`, `allowed_groups`, `allowed_numbers`, `detect_own_messages`, `incoming_log_level`, `media_download_path`, `media_max_mb` (`25`), `media_retention_days` (`14`) | Guardá medios entrantes en `/media/whatsapp` (se rechaza `/config/www` para no exponer archivos privados en `/local/`). |
| **Webhooks y Anti-Ban** | `webhook_url`, `webhook_secret`, `typing_simulation`, `broadcast_delay_ms` (`1500`) | Firma HMAC `X-WA-Signature: sha256=...`, simulación opcional de *"escribiendo..."* y cola con *jitter* ±40% en difusiones. |

---

<details>
<summary><strong>Referencia Técnica Completa — Endpoints HTTP y WebSocket (v1.1.1)</strong></summary>

| Método | Ruta | Función |
| :--- | :--- | :--- |
| `GET` | `/health` | Estado resumido `{ok, bridge, connected, state, jid, version, account_id}`. |
| `GET` | `/api/ws` | WebSocket autenticado en vivo (`status`, `qr`, `pairing_code`, `message_received`, `poll_vote_received`, `reaction_received`, `broadcast_done`) + RPC. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | Imagen QR PNG o código de vinculación de 8 dígitos (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | Lista grupos/canales con IDs y rol admin; actualiza asunto o foto. |
| `POST` | `/api/ha-send` / `/api/send` | Envío rico (`recipient`, `number`, `group`, `group_id`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`). Devuelve `message_id` y `chat_jid`. |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Encuestas (con `action_ids`), eventos de calendario, GPS y tarjetas vCard. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` | Reacciones, edición, borrado para todos y confirmación de lectura usando `message_id`. |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Difusión en cola con jitter anti-ban (`202 Accepted` + seguimiento por `job_id`). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout` | Historial de eventos, logs, configuración y control de sesión. |

</details>

---

## Licencia

- Proyecto de uso personal para domótica y notificaciones autoalojadas. Distribuido bajo [Licencia MIT](LICENSE).

## Aviso legal

Este proyecto no está afiliado, autorizado ni respaldado por WhatsApp ni por sus filiales. WhatsApp y las marcas relacionadas pertenecen a sus respectivos dueños. Usa un cliente no oficial y WhatsApp no permite bots ni clientes no oficiales, por lo que no hay garantía de que tu cuenta no sea bloqueada. Para uso empresarial crítico, usá la [API oficial de WhatsApp Business](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) o proveedores como Twilio.
