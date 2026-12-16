"""Button entities for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from dataclasses import dataclass

from homeassistant.components.button import (
    ButtonDeviceClass,
    ButtonEntity,
    ButtonEntityDescription,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant
from homeassistant.exceptions import HomeAssistantError
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .api import BridgeAPIError
from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator
from .entity import WhatsAppStudioEntity


@dataclass(frozen=True, kw_only=True)
class WhatsAppButtonDescription(ButtonEntityDescription):
    """Describes an action button on the bridge device."""

    press_fn: Callable[[WhatsAppStudioCoordinator], Awaitable[None]]


async def _run_reconnect(coordinator: WhatsAppStudioCoordinator) -> None:
    await coordinator.client.async_reconnect()
    await coordinator.async_refresh_status()


async def _run_refresh_groups(coordinator: WhatsAppStudioCoordinator) -> None:
    await coordinator.async_refresh_groups(force=True)


async def _run_self_test(coordinator: WhatsAppStudioCoordinator) -> None:
    await coordinator.client.async_test_connection()
    await coordinator.async_refresh_status()


async def _run_logout(coordinator: WhatsAppStudioCoordinator) -> None:
    await coordinator.client.async_logout()
    await coordinator.async_refresh_status()


BUTTONS: tuple[WhatsAppButtonDescription, ...] = (
    WhatsAppButtonDescription(
        key="reconnect",
        translation_key="reconnect",
        device_class=ButtonDeviceClass.RESTART,
        entity_category=EntityCategory.CONFIG,
        press_fn=_run_reconnect,
    ),
    WhatsAppButtonDescription(
        key="refresh_groups",
        translation_key="refresh_groups",
        icon="mdi:account-group",
        entity_category=EntityCategory.CONFIG,
        press_fn=_run_refresh_groups,
    ),
    WhatsAppButtonDescription(
        key="diagnostic_test",
        translation_key="diagnostic_test",
        icon="mdi:stethoscope",
        entity_category=EntityCategory.DIAGNOSTIC,
        press_fn=_run_self_test,
    ),
    WhatsAppButtonDescription(
        key="logout",
        translation_key="logout",
        icon="mdi:logout",
        entity_category=EntityCategory.CONFIG,
        press_fn=_run_logout,
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up button entities for a config entry."""
    coordinator: WhatsAppStudioCoordinator = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(WhatsAppStudioButton(coordinator, desc) for desc in BUTTONS)


class WhatsAppStudioButton(WhatsAppStudioEntity, ButtonEntity):
    """Button executing an operation on the WhatsApp bridge."""

    entity_description: WhatsAppButtonDescription

    def __init__(
        self,
        coordinator: WhatsAppStudioCoordinator,
        description: WhatsAppButtonDescription,
    ) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def available(self) -> bool:
        return True

    async def async_press(self) -> None:
        try:
            await self.entity_description.press_fn(self.coordinator)
        except BridgeAPIError as err:
            raise HomeAssistantError(str(err)) from err
