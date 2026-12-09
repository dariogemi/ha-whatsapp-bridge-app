# WhatsApp Bridge Studio — Home Assistant App & Desktop Gateway

[![Open your Home Assistant instance and show the add add-on repository dialog with a specific repository URL pre-filled.](https://my.home-assistant.io/badges/supervisor_add_addon_repository.svg)](https://my.home-assistant.io/redirect/supervisor_add_addon_repository/?repository_url=https%3A%2F%2Fgithub.com%2Fdariogemi%2Fha-whatsapp-bridge-app)

Puente ultraligero de WhatsApp en Go (`whatsmeow`, ~30 MB de RAM) diseñado para **Raspberry Pi (ARM64 / ARMv7)**, **x86_64**, **Home Assistant Apps / Marketplace** y **Windows System Tray**.

## Características principales
- **Vinculación visual por código QR** directamente desde Home Assistant (vía Ingress en la barra lateral) o en `http://<IP>:8765/`.
- **Envío de texto, PDFs, imágenes (Story 9:16), audio y video** por HTTP JSON (`POST /api/ha-send` y `POST /api/send`).
- **Configurable desde Home Assistant (`Ajustes -> Apps -> WhatsApp Bridge Studio -> Configuración`)**: puerto API, API Key opcional, código de país por defecto, CORS, reconexión automática y nivel de logs.
- **Compatible out-of-the-box con Astrology Studio Comercial** (`rest_command.whatsapp_send_astrology` y modal directo del portal).

## Instalación en Home Assistant (App local o repositorio GitHub)
1. Para instalar como **App local** en tu Raspberry Pi: copia la carpeta `whatsapp_bridge/` dentro de `/addons/whatsapp_bridge/`.
2. Para publicar como **repositorio instalable / Marketplace**: sube este directorio completo (`repository.yaml` + `whatsapp_bridge/`) a GitHub y agrégalo en Home Assistant en **Ajustes → Apps → App Store → ⋮ → Repositorios**.
3. Pulsa **Buscar actualizaciones** en la App Store, selecciona **WhatsApp Bridge Studio**, pulsa **Instalar**, configúralo a tu gusto e inicia la app.
4. Abre **Abrir interfaz web** (Ingress), escanea el código QR con tu WhatsApp (*Dispositivos vinculados*) y listo.
