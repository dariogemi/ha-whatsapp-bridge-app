"""WhatsApp Bridge Studio integration for Home Assistant."""

from __future__ import annotations

from pathlib import Path

from homeassistant.components import frontend
from homeassistant.components.http import StaticPathConfig
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers import config_validation as cv, device_registry as dr
from homeassistant.helpers.typing import ConfigType

from .const import CARD_VERSION, DOMAIN, FRONTEND_STATIC_URL, PLATFORMS
from .coordinator import WhatsAppStudioCoordinator
from .services import async_register_services
from .speaker_bridge import async_register_audio_view
from .websocket_api import async_register_websocket_api

CONFIG_SCHEMA = cv.config_entry_only_config_schema(DOMAIN)


async def _async_register_frontend(hass: HomeAssistant) -> None:
    """Register static path and frontend JS card URL once (idempotent)."""
    domain_data = hass.data.setdefault(DOMAIN, {})
    if domain_data.get("_frontend_registered"):
        return
    frontend_dir = Path(__file__).parent / "frontend"
    if frontend_dir.is_dir():
        await hass.http.async_register_static_paths(
            [StaticPathConfig(FRONTEND_STATIC_URL, str(frontend_dir), cache_headers=True)]
        )
        frontend.add_extra_js_url(
            hass,
            f"{FRONTEND_STATIC_URL}/whatsapp-studio-chat-card.js?v={CARD_VERSION}",
        )
        domain_data["_frontend_registered"] = True


async def async_setup(hass: HomeAssistant, _config: ConfigType) -> bool:
    """Set up domain-level services, WebSocket API, and Lovelace card static assets."""
    hass.data.setdefault(DOMAIN, {})
    await async_register_services(hass)
    async_register_websocket_api(hass)
    await _async_register_frontend(hass)
    async_register_audio_view(hass)
    return True


async def async_setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    """Set up WhatsApp Bridge Studio from a config entry."""
    await async_register_services(hass)
    async_register_websocket_api(hass)
    await _async_register_frontend(hass)
    async_register_audio_view(hass)
    coordinator = WhatsAppStudioCoordinator(hass, entry)
    hass.data.setdefault(DOMAIN, {})[entry.entry_id] = coordinator

    await coordinator.async_start()

    device_registry = dr.async_get(hass)
    device_registry.async_get_or_create(
        config_entry_id=entry.entry_id,
        identifiers={(DOMAIN, entry.entry_id)},
        name=entry.title,
        manufacturer="WhatsApp Bridge Studio",
        model="Go whatsmeow Gateway",
        sw_version=str(coordinator.status.get("version", "2.10.1")),
        configuration_url=coordinator.client.http_base,
    )

    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)
    entry.async_on_unload(entry.add_update_listener(_async_update_listener))
    return True


async def _async_update_listener(hass: HomeAssistant, entry: ConfigEntry) -> None:
    """Reload entry when options (e.g. notify targets) change."""
    coordinator: WhatsAppStudioCoordinator | None = hass.data.get(DOMAIN, {}).get(
        entry.entry_id
    )
    if coordinator is not None and coordinator.consume_skip_reload():
        return
    await hass.config_entries.async_reload(entry.entry_id)


async def async_unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    """Unload a config entry and stop its WebSocket task."""
    unload_ok = await hass.config_entries.async_unload_platforms(entry, PLATFORMS)
    coordinator: WhatsAppStudioCoordinator | None = hass.data.get(DOMAIN, {}).pop(
        entry.entry_id, None
    )
    if coordinator is not None:
        await coordinator.async_stop()
    return unload_ok
