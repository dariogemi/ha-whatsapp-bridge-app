"""Switch entities for toggling Assist Bridge and Admin Alerts from Home Assistant."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any

from homeassistant.components.switch import SwitchEntity, SwitchEntityDescription
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .assist_bridge import parse_allowed_numbers
from .const import (
    CONF_ADMIN_ALERTS_ENABLED,
    CONF_ADMIN_NUMBERS,
    CONF_ASSIST_ALLOWED_NUMBERS,
    CONF_ASSIST_ENABLED,
    DOMAIN,
)
from .coordinator import WhatsAppStudioCoordinator
from .entity import WhatsAppStudioEntity


@dataclass(frozen=True, kw_only=True)
class WhatsAppSwitchDescription(SwitchEntityDescription):
    """Describes a feature toggle switch backed by entry options."""

    option_key: str
    required_numbers_key: str
    error_message: str


SWITCHES: tuple[WhatsAppSwitchDescription, ...] = (
    WhatsAppSwitchDescription(
        key="assist_enabled",
        translation_key="assist_enabled",
        icon="mdi:assistant",
        entity_category=EntityCategory.CONFIG,
        option_key=CONF_ASSIST_ENABLED,
        required_numbers_key=CONF_ASSIST_ALLOWED_NUMBERS,
        error_message=(
            "Configure authorized phone numbers in Options -> Home Assistant Assist "
            "before enabling Assist."
        ),
    ),
    WhatsAppSwitchDescription(
        key="admin_alerts_enabled",
        translation_key="admin_alerts_enabled",
        icon="mdi:shield-alert-outline",
        entity_category=EntityCategory.CONFIG,
        option_key=CONF_ADMIN_ALERTS_ENABLED,
        required_numbers_key=CONF_ADMIN_NUMBERS,
        error_message=(
            "Configure admin phone numbers in Options -> Admin Alerts & Commands "
            "before enabling Admin Alerts."
        ),
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up switch entities for a config entry."""
    coordinator: WhatsAppStudioCoordinator = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(WhatsAppStudioSwitch(coordinator, desc) for desc in SWITCHES)


class WhatsAppStudioSwitch(WhatsAppStudioEntity, SwitchEntity):
    """Switch toggling an integration option without restarting the WebSocket."""

    entity_description: WhatsAppSwitchDescription

    def __init__(
        self,
        coordinator: WhatsAppStudioCoordinator,
        description: WhatsAppSwitchDescription,
    ) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def available(self) -> bool:
        return True

    @property
    def is_on(self) -> bool:
        entry = self.coordinator.entry
        return bool(
            entry.options.get(
                self.entity_description.option_key,
                entry.data.get(self.entity_description.option_key, False),
            )
        )

    async def _async_set_state(self, enabled: bool) -> None:
        entry = self.coordinator.entry
        if enabled:
            raw_nums = entry.options.get(
                self.entity_description.required_numbers_key,
                entry.data.get(self.entity_description.required_numbers_key, ""),
            )
            if not parse_allowed_numbers(raw_nums):
                raise HomeAssistantError(self.entity_description.error_message)

        new_options = {**entry.options, self.entity_description.option_key: enabled}
        self.coordinator.mark_skip_next_reload()
        self.hass.config_entries.async_update_entry(entry, options=new_options)
        self.async_write_ha_state()

    async def async_turn_on(self, **kwargs: Any) -> None:
        await self._async_set_state(True)

    async def async_turn_off(self, **kwargs: Any) -> None:
        await self._async_set_state(False)
