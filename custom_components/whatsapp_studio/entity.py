"""Shared base entity for WhatsApp Bridge Studio."""

from __future__ import annotations

from homeassistant.core import callback
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.entity import Entity

from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator


class WhatsAppStudioEntity(Entity):
    """Base entity attached to a WhatsApp Bridge Studio config entry."""

    _attr_has_entity_name = True
    _attr_should_poll = False

    def __init__(self, coordinator: WhatsAppStudioCoordinator, unique_suffix: str) -> None:
        self.coordinator = coordinator
        self._attr_unique_id = f"{coordinator.entry.entry_id}_{unique_suffix}"
        self._attr_device_info = DeviceInfo(
            identifiers={(DOMAIN, coordinator.entry.entry_id)},
            name=coordinator.entry.title,
            manufacturer="WhatsApp Bridge Studio",
            model="Go whatsmeow Gateway",
            sw_version=str(coordinator.status.get("version", "2.10.1")),
            configuration_url=coordinator.client.http_base,
        )

    @property
    def available(self) -> bool:
        """Entity availability reflects bridge reachability."""
        return self.coordinator.bridge_online or bool(self.coordinator.status)

    async def async_added_to_hass(self) -> None:
        """Subscribe to coordinator updates."""
        self.async_on_remove(
            self.coordinator.async_add_listener(self._handle_coordinator_update)
        )

    @callback
    def _handle_coordinator_update(self) -> None:
        self.async_write_ha_state()
