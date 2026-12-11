<div align="center">
  <img src="whatsapp_bridge/logo.png" alt="WhatsApp Bridge Studio" width="420" />
  <h1>WhatsApp Bridge Studio</h1>
  <p>
    <strong>Puente ultraligero de WhatsApp en Go (<code>whatsmeow</code>, ~30 MB de RAM)</strong><br />
    Diseñado para <strong>Home Assistant Apps / Add-ons</strong> (Raspberry Pi ARM64 / ARMv7 y x86_64) y <strong>Windows System Tray</strong>
  </p>
  <p>
    <a href="https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app">
      <img src="https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg" alt="Abrir tu instancia de Home Assistant y añadir el repositorio automáticamente." />
    </a>
  </p>
  <p>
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
- **Interfaz Web por Ingress** — escanea el código QR de WhatsApp, revisa el estado de conexión, envía pruebas rápidas y consulta logs en vivo sin salir de Home Assistant.
- **Esquema nativo de Home Assistant** — configura puerto API, API Key opcional, código de país por defecto, cabeceras CORS/PNA, reconexión automática y nivel de logs desde **Ajustes → Apps → WhatsApp Bridge Studio → Configuración**.
- **Envío de texto, capturas de cámaras, PDFs e imágenes por URL** — `POST /api/ha-send` descarga `media_url` en memoria, detecta el MIME y lo envía al instante sin llenar el disco.
- **Sesión persistente** — la vinculación queda guardada en `/data/store/whatsapp.db` entre reinicios y actualizaciones.

---

## Vista del Panel Web / Ingress

![WhatsApp Bridge Studio Panel Web](docs/screenshot-dashboard.png)

---

## Instalación en Home Assistant

### Opción 1 — Instalación en 1 clic (Recomendada)

Haz clic en el botón y confirma agregar `https://github.com/dariogemi/ha-whatsapp-bridge-app` en tu Home Assistant:

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

### Opción 2 — Repositorio manual

1. En Home Assistant ve a **Ajustes → Apps → App Store**.
2. Pulsa **⋮** (arriba a la derecha) → **Repositorios**.
3. Pega:
   ```text
   https://github.com/dariogemi/ha-whatsapp-bridge-app
   ```
4. Pulsa **Añadir**, cierra la ventana y elige **⋮ → Buscar actualizaciones**.
5. Abre **WhatsApp Bridge Studio** → **Instalar** → ajusta tus parámetros en **Configuración** → **Iniciar**.
6. Pulsa **Abrir interfaz web** (o activa **Mostrar en la barra lateral**) y escanea el código QR desde WhatsApp (**Dispositivos vinculados → Vincular dispositivo**).

---

## Opciones de Configuración

| Opción | Por defecto | Descripción |
| :--- | :--- | :--- |
| `api_port` | `8765` | Puerto HTTP de la API y del panel web (`8765/tcp`). |
| `api_key` | `""` | Clave opcional exigida en `X-API-Key` o `Authorization: Bearer` para `/api/ha-send`, `/api/send` y `/api/config`. |
| `allow_cors` | `true` | Habilita CORS + `Access-Control-Allow-Private-Network: true` para portales web dentro de HA. |
| `default_country_code` | `"598"` | Prefijo telefónico agregado automáticamente si el destinatario no incluye código de país (ej. `598`, `54`, `34`, `52`, `1`). |
| `log_level` | `"info"` | Nivel de detalle de logs (`debug`, `info`, `warn`, `error`). |
| `auto_reconnect` | `true` | Reintenta reconectar el WebSocket de WhatsApp ante caídas temporales. |

---

## Uso desde Home Assistant (`rest_command` y Automatizaciones)

En tu `configuration.yaml`:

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

> **Nota:** Si instalas desde repositorio GitHub y Supervisor asigna un slug con hash en lugar de `local-whatsapp-bridge`, revisa el **Nombre de host / Hostname** en la pestaña **Información** del complemento (ej. `http://<slug>-whatsapp-bridge:8765/api/ha-send`) o usa la IP local de tu Home Assistant (`http://192.168.1.50:8765/api/ha-send`).

### Automatización de ejemplo — Enviar captura de cámara ante movimiento

```yaml
alias: "Alerta: Persona en la puerta por WhatsApp"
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
      message: "Se detectó una persona en la entrada."
      media_url: "http://192.168.1.50:8123/local/snapshots/front_door_latest.jpg"
      filename: "puerta.jpg"
```

---

## Endpoints HTTP

| Método | Ruta | Función |
| :--- | :--- | :--- |
| `GET` | `/health` | Estado resumido `{ok, bridge, connected, qr_pending, state, jid, uptime_sec}`. |
| `GET` | `/api/status` | Estado completo, IPs locales, contador de mensajes y último error. |
| `GET` | `/api/qr.png` | Imagen PNG del QR durante el emparejamiento (`204` si ya está conectado). |
| `POST` | `/api/ha-send` | Envía texto y/o archivo descargado desde `media_url` (`recipient`, `message`, `media_url`, `filename`). |
| `POST` | `/api/send` | Envío usando ruta local dentro del contenedor (`media_path`). |
| `POST` | `/api/reconnect` | Reinicia la sesión WebSocket sin borrar el dispositivo vinculado. |
| `POST` | `/api/logout` | Desvincula el dispositivo y genera un QR nuevo. |
| `GET` | `/api/logs` | Últimas líneas del log interno. |
| `GET`/`POST` | `/api/config` | Consulta o actualiza parámetros activos. |

---

## Licencia

- Proyecto de uso personal para domótica y notificaciones autoalojadas. Úsalo de forma responsable respetando los Términos de Servicio de WhatsApp.
- Distribuido bajo [Licencia MIT](LICENSE).


## Aviso legal

Este proyecto no está afiliado, autorizado ni respaldado por WhatsApp ni por sus filiales. WhatsApp y las marcas relacionadas pertenecen a sus respectivos dueños. Usa un cliente no oficial y WhatsApp no permite bots ni clientes no oficiales, por lo que no hay garantía de que tu cuenta no sea bloqueada. Para uso empresarial crítico, usá la [API oficial de WhatsApp Business](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview) o proveedores como Twilio.
