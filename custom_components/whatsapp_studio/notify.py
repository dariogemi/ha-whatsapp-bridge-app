"""Modern NotifyEntity platform for saved WhatsApp chats and groups."""

from __future__ import annotations

from typing import Any

from homeassistant.components.notify import NotifyEntity, NotifyEntityFeature
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.util import slugify

from .api import BridgeAPIError
from .const import (
    CONF_TARGETS,
    DOMAIN,
    TARGET_TYPE_GROUP,
    TARGET_TYPE_GROUP_ID,
)
from .coordinator import WhatsAppStudioCoordinator
from .entity import WhatsAppStudioEntity


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Create a notify entity for each saved destination in entry options."""
    coordinator: WhatsAppStudioCoordinator = hass.data[DOMAIN][entry.entry_id]
    targets: list[dict[str, Any]] = entry.options.get(CONF_TARGETS, [])
    entities = [
        WhatsAppStudioNotifyEntity(coordinator, idx, target)
        for idx, target in enumerate(targets)
        if target.get("name") and target.get("destination")
    ]
    if entities:
        async_add_entities(entities)


class WhatsAppStudioNotifyEntity(WhatsAppStudioEntity, NotifyEntity):
    """Notify entity targeting a saved WhatsApp phone number or group."""

    _attr_supported_features = NotifyEntityFeature.TITLE
    _attr_icon = "mdi:whatsapp"

    def __init__(
        self,
        coordinator: WhatsAppStudioCoordinator,
        index: int,
        target: dict[str, Any],
    ) -> None:
        slug = slugify(target["name"]) or str(index)
        super().__init__(coordinator, f"notify_{slug}_{index}")
        self._attr_name = target["name"]
        self._target_type = target.get("type", "number")
        self._destination = target["destination"]

    async def async_send_message(self, message: str, title: str | None = None) -> None:
        """Send a WhatsApp message to the configured destination."""
        body = f"*{title.strip()}*\n{message}" if title and title.strip() else message
        payload: dict[str, Any] = {"message": body}
        if self._target_type == TARGET_TYPE_GROUP:
            payload["group"] = self._destination
        elif self._target_type == TARGET_TYPE_GROUP_ID:
            payload["group_id"] = self._destination
        else:
            payload["recipient"] = self._destination

        try:
            await self.coordinator.client.async_send_message(payload)
        except BridgeAPIError as err:
            raise HomeAssistantError(str(err)) from err
