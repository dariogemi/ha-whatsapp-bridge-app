"""Binary sensor entities for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass

from homeassistant.components.binary_sensor import (
    BinarySensorDeviceClass,
    BinarySensorEntity,
    BinarySensorEntityDescription,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator
from .entity import WhatsAppStudioEntity


@dataclass(frozen=True, kw_only=True)
class WhatsAppBinarySensorDescription(BinarySensorEntityDescription):
    """Describes a WhatsApp Bridge binary sensor."""

    value_fn: Callable[[WhatsAppStudioCoordinator], bool]


BINARY_SENSORS: tuple[WhatsAppBinarySensorDescription, ...] = (
    WhatsAppBinarySensorDescription(
        key="connected",
        translation_key="whatsapp_connected",
        device_class=BinarySensorDeviceClass.CONNECTIVITY,
        value_fn=lambda c: bool(c.bridge_online and c.status.get("connected")),
    ),
    WhatsAppBinarySensorDescription(
        key="bridge_reachable",
        translation_key="bridge_reachable",
        device_class=BinarySensorDeviceClass.CONNECTIVITY,
        entity_category=EntityCategory.DIAGNOSTIC,
        value_fn=lambda c: bool(c.bridge_online),
    ),
    WhatsAppBinarySensorDescription(
        key="qr_pending",
        translation_key="qr_pending",
        entity_category=EntityCategory.DIAGNOSTIC,
        value_fn=lambda c: bool(c.bridge_online and c.status.get("qr_pending")),
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up binary sensors for a config entry."""
    coordinator: WhatsAppStudioCoordinator = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(
        WhatsAppStudioBinarySensor(coordinator, desc) for desc in BINARY_SENSORS
    )


class WhatsAppStudioBinarySensor(WhatsAppStudioEntity, BinarySensorEntity):
    """Binary sensor reflecting WhatsApp/bridge state."""

    entity_description: WhatsAppBinarySensorDescription

    def __init__(
        self,
        coordinator: WhatsAppStudioCoordinator,
        description: WhatsAppBinarySensorDescription,
    ) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def available(self) -> bool:
        """Bridge Reachable stays available so users see True/False."""
        if self.entity_description.key == "bridge_reachable":
            return True
        return super().available

    @property
    def is_on(self) -> bool:
        return self.entity_description.value_fn(self.coordinator)
