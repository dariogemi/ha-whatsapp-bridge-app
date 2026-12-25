<div align="center">
  <img src="docs/hero-banner.png" alt="WhatsApp Bridge Studio" width="100%" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>La Suite Nativa en Go de WhatsApp para Home Assistant (~30 MB RAM)</strong><br />
    Tarjeta WhatsApp Web Full-Screen · Multi-Cuenta en 1 Contenedor · Puente 1-Clic con Assist (Voz y Texto) · Sin Costos Cloud
  </p>
  <p>
    <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app/releases/latest">
      <img src="https://img.shields.io/github/v/release/dariogemi/ha-whatsapp-bridge-app?style=for-the-badge&color=d4af37&label=Versi%C3%B3n" alt="Última Versión" />
    </a>
    <a href="https://github.com/dariogemi/ha-whatsapp-bridge-app/actions/workflows/validate.yaml">
      <img src="https://img.shields.io/github/actions/workflow/status/dariogemi/ha-whatsapp-bridge-app/validate.yaml?style=for-the-badge&label=Hassfest%20%26%20HACS" alt="Estado CI" />
    </a>
    <img src="https://img.shields.io/badge/RAM-~30%20MB-34d399?style=for-the-badge" alt="~30 MB RAM" />
    <img src="https://img.shields.io/badge/Arch-aarch64%20%7C%20amd64%20%7C%20armv7-38bdf8?style=for-the-badge" alt="Arquitecturas" />
    <img src="https://img.shields.io/badge/i18n-EN%20%7C%20ES%20%7C%20DE-a78bfa?style=for-the-badge" alt="Idiomas EN ES DE" />
    <img src="https://img.shields.io/badge/License-MIT-gold?style=for-the-badge" alt="Licencia MIT" />
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Añadir repositorio de Add-ons a Home Assistant" />
    </a>
    &nbsp;
    <a href="https://my.home-assistant.io/redirect/hacs_repository/?owner=dariogemi&repository=ha-whatsapp-bridge-app&category=integration">
      <img src="https://my.home-assistant.io/badges/hacs_repository.svg" alt="Abrir repositorio en HACS" />
    </a>
  </p>
  <p>
    <a href="README.md">English</a> · <strong>Español</strong> · <a href="docs/WHATSAPP_DASHBOARD.md">Tarjeta Full-Screen</a> · <a href="docs/EXAMPLES.md">Ejemplos</a> · <a href="docs/DOCKER_STANDALONE.md">Docker</a> · <a href="whatsapp_bridge/CHANGELOG.md">Changelog</a>
  </p>
</div>

---

## Dos Piezas Complementarias en 1 Solo Repositorio: App (Add-on) + Integración Marketplace / HACS

El repositorio `dariogemi/ha-whatsapp-bridge-app` incluye **ambas** partes integradas para que puedas usarlo standalone o con automatización total en Home Assistant:

1. **App de Home Assistant (Add-on) / Docker Gateway** *(Ajustes → Apps → App Store)*: Motor ultraligero en Go (~30 MB RAM) con QR + código de 8 dígitos, multi-cuenta, API REST/WebSocket/OpenAPI y pestaña **💬 Chats (WhatsApp Web)** integrada directo en la barra lateral vía Ingress (funciona por sí sola).
2. **Integración Nativa en Marketplace / HACS (`whatsapp_studio`)** *(Ajustes → Marketplace / HACS → categoría Integración, mismo enlace del repo)*: Autodetecta la App instalada en 1 clic y habilita la **tarjeta Lovelace Full-Screen** (`custom:whatsapp-studio-chat-card`), entidades nativas (`sensor`, `switch`, `button`, `notify`), **20 acciones `whatsapp_studio.*`**, **Snapshots directos de cámara (`camera_entity_id`)**, **Intercomunicador Google Nest / Alexa con volumen automático y restauración**, **AI Inbox con Scope Control 1-clic**, **HA Assist 1-Clic (Voz y Texto)**, Device Triggers multi-cuenta y **4 Blueprints oficiales**.

---

## WhatsApp Web a Pantalla Completa dentro de Home Assistant (`v2.10.1`)

Convertí cualquier vista de Home Assistant — o usá directamente la pestaña **💬 Chats** incluida en el panel Ingress de la propia App — en una interfaz **WhatsApp Web** en vivo (`custom:whatsapp-studio-chat-card` incluida automáticamente en la integración Marketplace/HACS, o standalone dentro de la App):

<div align="center">
  <img src="docs/screenshot-ha-whatsapp-card.png" alt="Tarjeta WhatsApp Web Full-Screen dentro de Home Assistant" width="100%" />
</div>

- **Ajuste exacto al viewport:** Se expande por debajo de la barra superior y a la derecha del menú lateral de Home Assistant (adaptándose en tiempo real al colapsar la barra lateral, abrir desde móvil o entrar en modo Edición).
- **Chats 1 a 1, Fotos de Perfil, Selección Masiva y Listas Deslizables:** Muestra fotos de perfil circulares, orden cronológico estricto sin contactos fantasma, barra horizontal deslizable (`‹` / `›` + rueda del mouse + touch) con tus **Listas de WhatsApp y ⭐ Favoritos**, modo selección múltiple `☑️` (**Todos, Archivar, Desarchivar, Leído, No leído, Eliminar**) y botones de Fijar/Archivar + `🔄`.
- **Multi-Cuenta, Notas de Voz PTT y Caché Multimedia Automática:** Cambiá de número desde la cabecera, escuchá audios recibidos y enviados con selector `1x / 1.5x / 2x` (con caché privada automática y conversión MP3 para Safari/iPhone), grabá notas de voz con escucha previa y transcodificación automática a Ogg Opus PTT, mirá fotos/videos inline, reaccioná con emojis y enviá encuestas — todo por proxy seguro WebSocket de HA (funciona remoto vía Nabu Casa sin exponer tu `api_key`).

---

## ¿Por qué elegir WhatsApp Bridge Studio?

La mayoría de los puentes autoalojados dependen de **Chromium headless** o motores pesados en **Node.js/Baileys**. **WhatsApp Bridge Studio** corre en un único binario nativo en Go (`whatsmeow`) acompañado por una integración HACS completa en el mismo repositorio:

| Característica | WhatsApp Bridge Studio | Puentes Node.js / Baileys | Puentes Chromium / Puppeteer |
| :--- | :---: | :---: | :---: |
| **Consumo de Memoria** | **~30–35 MB RAM** | ~150–300+ MB RAM | 500 MB – 1,5 GB RAM |
| **Multi-Cuenta en 1 Contenedor** | **Nativa (`+ Nueva Cuenta` UI)** | Contenedores separados | Contenedores separados |
| **Tarjeta WhatsApp Web Full-Screen** | **Incluida (`whatsapp-studio-chat-card`)** | No incluida | Sin tarjeta HA |
| **HA Assist 1-Clic (Texto y Voz)** | **Nativo (`STT` → `Assist` → `TTS Opus`)** | Requiere YAML manual | No incluido |
| **Compatibilidad de HA** | **HA `>= 2024.6.0`** | Suele exigir versiones muy recientes | Variable |
| **Vinculación del Teléfono** | **QR + Código de 8 Dígitos** | QR / Pairing | Solo QR |
| **Encuestas, Calendario, vCard, `expiration`** | **Todo incluido + OpenAPI 3.0** | Parcial | Scripts externos |
| **HA OS + Docker Standalone** | **Ambos (con variables `WA_*`)** | Ambos | Pesado en Pi |

<div align="center">
  <img src="docs/architecture-flow.png" alt="Arquitectura WhatsApp Bridge Studio" width="100%" />
</div>

---

## Todo Incluido de Fábrica

- **Integración HACS Cero-YAML (`custom_components/whatsapp_studio`):** 20 acciones `whatsapp_studio.*` guiadas en la UI — incluyendo **Snapshots directos de cámara (`camera_entity_id`)**, **Anuncios en Parlantes (`announce` para Google Nest/Cast y Alexa con subida y restauración automática de volumen)**, **AI Inbox (`get_recent_messages`, `get_chats`, `get_chat_messages`, `mark_chat_read` con exclusión 1-clic `🚫🤖` y defensa contra prompt-injection)**, `transcribe_audio` STT, `send_tts` notas de voz Opus PTT, envío multi-destinatario en `send_message` y mensajes temporales `expiration` — más entidades `notify` por chat/grupo, `switch`, botones de reconexión/cierre de sesión, **Device Triggers** y **HA Repairs**.
- **Puente 1-Clic con HA Assist (Texto y Notas de Voz):** Autorizá números en Opciones para hablar con Assist mediante `stt` → `conversation.process` → respuesta en texto o **nota de voz Opus** (mostrando presencia *grabando audio...*).
- **Alertas Proactivas y Comandos de Admin:** Avisos opcionales al iniciar HA o reconectar tras caída + comandos autorizados (`!wa-status`, `!wa-diagnose`, `!wa-logs`, `!wa-reconnect`, `!wa-help`).
- **Descubrimiento de Grupos y Canales:** Copiá IDs en 1 clic desde el panel Studio o ejecutá `whatsapp_studio.get_groups` con `create_notification: true` para ver una tabla Markdown en tus notificaciones de HA.
- **Idiomas Nativos EN / ES / DE:** Traducción completa en inglés, español y alemán.

---

## Centro de Guías

| Guía | Contenido |
| :--- | :--- |
| [**Tarjeta WhatsApp Full-Screen**](docs/WHATSAPP_DASHBOARD.md) | YAML completo de vista `type: panel`, opciones de la tarjeta, temas y solución de errores |
| [**Ejemplos de Automatización**](docs/EXAMPLES.md) | Alertas temporales de cámaras, envío multi-destinatario, encuestas accionables, Assist y comandos `!wa-*` |
| [**Guía Docker Standalone**](docs/DOCKER_STANDALONE.md) | [`docker-compose.yml`](docker-compose.yml) y referencia completa de variables `WA_*` para HA Container/Core |
| [**Changelog y Novedades**](whatsapp_bridge/CHANGELOG.md) | Historial de versiones (`v2.10.1`) y detalles técnicos del add-on |

---

## Inicio Rápido (Cero YAML)

### Paso 1 — Instalá el Puente (Add-on o Docker)
- **Home Assistant OS / Supervised:** Pulsá **Add Add-on Repository** arriba (o agregá `https://github.com/dariogemi/ha-whatsapp-bridge-app` en **Ajustes → Apps → App Store → Repositorios**), instalá **WhatsApp Bridge Studio** e **Iniciá**.
- **Docker Standalone (HA Container / Core):** Usá [`docker-compose.yml`](docker-compose.yml) y seguí [`docs/DOCKER_STANDALONE.md`](docs/DOCKER_STANDALONE.md).

Abrí la interfaz web Studio y vinculá tu WhatsApp por **código QR** o **código numérico de 8 dígitos** (sin necesitar otra cámara).

### Paso 2 — Instalá la Integración Nativa en HACS
1. Pulsá **Open HACS Repository** arriba (o agregá `https://github.com/dariogemi/ha-whatsapp-bridge-app` como repositorio personalizado categoría **Integración** en HACS) y descargá **WhatsApp Bridge Studio**.
2. **Reiniciá Home Assistant** una vez y luego entrá a **Ajustes → Dispositivos y servicios → Añadir integración → WhatsApp Bridge Studio** — el asistente auto-detecta la App instalada (`http://53921abc-whatsapp-bridge:8765` / `http://local-whatsapp-bridge:8765`).
3. *(Opcional)* Agregá más instancias con distintos `account_id` (`work`, `alertas`, etc.) para usar múltiples cuentas.

### Paso 3 — Creá tu Dashboard WhatsApp Full-Screen
Creá un dashboard nuevo, editá la vista en modo YAML y pegá la configuración completa de la vista (`type: panel`):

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

## 3 Blueprints Oficiales en 1 Clic

Importá cualquiera de estas automatizaciones directo en tu Home Assistant:

| Blueprint | Qué Hace | Importar en 1 Clic |
| :--- | :--- | :---: |
| **Alerta Cámara + Encuesta Accionable** | Envía foto de cámara + encuesta interactiva y ejecuta acciones en HA según lo que vote la familia. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fcamera_motion_poll.yaml) |
| **Resumen Diario del Hogar** | Envía un parte matutino programado con clima y plantillas personalizadas a un contacto o grupo. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fdaily_home_digest.yaml) |
| **Comando por Palabra Clave + Emoji** | Escucha palabras clave de números/grupos autorizados, reacciona con un emoji, ejecuta acciones y responde citando. | [![Import Blueprint](https://my.home-assistant.io/badges/blueprint_import.svg)](https://my.home-assistant.io/redirect/blueprint_import/?blueprint_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app%2Fblob%2Fmain%2Fblueprints%2Fautomation%2Fwhatsapp_studio%2Fwhatsapp_keyword_action.yaml) |

---

## Recorrido por el Panel Web del Add-on (Ingress)

<details>
<summary><strong>Ver capturas de Vinculación Dual, Consola Multi-Tipo y Eventos en Vivo</strong></summary>

<div align="center">
  <img src="docs/screenshot-dashboard.png" alt="Panel de Sesión y Vinculación Dual" width="100%" />
  <br /><br />
  <img src="docs/screenshot-console.png" alt="Consola de Pruebas Multi-Tipo" width="100%" />
  <br /><br />
  <img src="docs/screenshot-events.png" alt="Eventos en Tiempo Real y Logs" width="100%" />
</div>

</details>

---

## Seguridad y Privacidad (Resumen)

| Bloque | Opciones clave | Detalles |
| :--- | :--- | :--- |
| **Seguridad** | `api_key`, `require_api_key` (`false`) | Validación en tiempo constante en `/api/*`. `/health` y `/api/ha-send` siguen abiertos por defecto en LAN confiable; Ingress (`172.30.32.2`) autorizado automáticamente. |
| **Filtros y Medios** | `incoming_messages_mode`, `allowed_groups`, `allowed_numbers`, `detect_own_messages`, `incoming_log_level`, `media_download_path`, `media_max_mb` (`25`), `media_retention_days` (`14`) | Guardá medios entrantes en `/media/whatsapp` (se bloquea `/config/www` para no exponer archivos privados en `/local/`). |
| **Webhooks y Anti-Ban** | `webhook_url`, `webhook_secret`, `typing_simulation`, `broadcast_delay_ms` (`1500`) | Firma HMAC `X-WA-Signature: sha256=...`, simulación opcional de *"escribiendo..."* y cola con *jitter* ±40% en difusiones. |

---

<details>
<summary><strong>Avanzado: Referencia API REST, WebSocket y <code>rest_command</code> YAML (v2.10.1)</strong></summary>

> Especificación OpenAPI 3.0.3 interactiva disponible en `GET /api/openapi.json` y dentro de la pestaña **Configuración & API**.

### Endpoints HTTP y WebSocket
| Método | Ruta | Función |
| :--- | :--- | :--- |
| `GET` | `/health` | Estado resumido `{ok, bridge, connected, state, jid, version, account_id}`. |
| `GET` | `/api/ws` | WebSocket autenticado en vivo (`status`, `qr`, `pairing_code`, `message_received`, `message_sent`, `poll_vote_received`, `reaction_received`, `broadcast_done`) + RPC. |
| `GET` / `POST` / `DELETE` | `/api/accounts`, `/api/accounts/{id}` | Gestión multi-cuenta (`X-Account-ID` / `?account_id=`). |
| `GET` | `/api/chats`, `/api/chats/{jid}/messages` | Lista de chats e historial paginado desde SQLite para la tarjeta WhatsApp Web. |
| `POST` / `GET` | `/api/chats/{jid}/read`, `/api/media/{message_id}` | Reinicia contador de no leídos y sirve medios entrantes de forma segura. |
| `GET` / `POST` | `/api/qr.png` / `/api/pair-phone` | Imagen QR PNG o código de vinculación de 8 dígitos (`{"phone": "..."}`). |
| `GET` / `POST` | `/api/groups`, `/api/group/subject`, `/api/group/picture` | Lista grupos/canales con IDs y rol admin; actualiza asunto o foto. |
| `POST` | `/api/ha-send` / `/api/send` | Envío rico (`recipient`, `number`, `group`, `group_id`, `media_url`, `media_path`, `media_base64`, `mentions`, `reply_to`, `gif_playback`, `view_once`, `typing`, `expiration`). |
| `POST` | `/api/poll` / `/api/event` / `/api/location` / `/api/contact` | Encuestas (con `action_ids`), eventos de calendario, GPS y tarjetas vCard. |
| `POST` | `/api/react` / `/api/edit` / `/api/revoke` / `/api/mark-read` / `/api/presence` | Reacciones, edición, revocación, lectura y presencia (`composing`, `recording`, `paused`). |
| `POST` / `GET` | `/api/broadcast`, `/api/jobs` | Difusión en cola con jitter anti-ban (`202 Accepted` + seguimiento por `job_id`). |
| `GET` / `POST` | `/api/events`, `/api/logs`, `/api/config`, `/api/reconnect`, `/api/logout`, `/api/openapi.json` | Historial de eventos, logs, configuración, control de sesión y spec OpenAPI 3.0.3. |

### Snippet `rest_command` (Opcional)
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

## Más Proyectos de Home Assistant por [@dariogemi](https://github.com/dariogemi)

Combiná **WhatsApp Bridge Studio** con nuestros otros proyectos open source para armar un ecosistema completo de IA local y domótica en Home Assistant:

| Proyecto | Qué hace | Enlaces |
| :--- | :--- | :--- |
| **🤖 [FreeAI Manager](https://github.com/dariogemi/freeai-manager)** | Gateway unificado multi-proveedor de IA y gestor para Home Assistant (**App + HACS**) con importación masiva de API keys, enrutamiento inteligente de modelos y filtros de privacidad — el cerebro ideal detrás de WhatsApp Assist y AI Inbox. | [GitHub](https://github.com/dariogemi/freeai-manager) · [Agregar App](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Ffreeai-manager) |
| **🖥️ [HA Companion para Windows (x86)](https://github.com/dariogemi/home-assistant-companion-windows-x86)** | App nativa y liviana de Home Assistant Companion para Windows 8 / 8.1 / 10 / 11 (32 y 64 bits) con instalador oficial y documentación. | [GitHub](https://github.com/dariogemi/home-assistant-companion-windows-x86) |

---

## Licencia y Aviso Legal

- Distribuido bajo [Licencia MIT](LICENSE).
- Este proyecto no está afiliado, autorizado ni respaldado por WhatsApp ni por sus filiales. Usa un cliente no oficial (`whatsmeow`) y WhatsApp no permite bots ni clientes no oficiales, por lo que no hay garantía de que tu cuenta no sea bloqueada. Para uso empresarial crítico, usá la [API oficial de WhatsApp Business](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview).
