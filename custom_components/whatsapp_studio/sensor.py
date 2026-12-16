"""Diagnostic and counter sensors for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass
from typing import Any

from homeassistant.components.sensor import (
    SensorEntity,
    SensorEntityDescription,
    SensorStateClass,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import EntityCategory
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback

from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator
from .entity import WhatsAppStudioEntity


@dataclass(frozen=True, kw_only=True)
class WhatsAppSensorDescription(SensorEntityDescription):
    """Describes a WhatsApp Bridge sensor."""

    value_fn: Callable[[WhatsAppStudioCoordinator], Any]
    attrs_fn: Callable[[WhatsAppStudioCoordinator], dict[str, Any]] | None = None


SENSORS: tuple[WhatsAppSensorDescription, ...] = (
    WhatsAppSensorDescription(
        key="state",
        translation_key="connection_state",
        icon="mdi:whatsapp",
        value_fn=lambda c: c.status.get("state", "unknown") if c.bridge_online else "unreachable",
        attrs_fn=lambda c: {
            "account_id": c.client.account_id,
            "ws_connected": c.ws_connected,
            "last_event_type": c.last_event_type or None,
            "last_event_ts": c.last_event_ts or None,
            "last_message_sender": c.last_message_sender or None,
            "last_message_chat": c.last_message_chat or None,
            "last_message_content": c.last_message_content or None,
        },
    ),
    WhatsAppSensorDescription(
        key="jid",
        translation_key="linked_account",
        icon="mdi:account-check",
        entity_category=EntityCategory.DIAGNOSTIC,
        value_fn=lambda c: c.status.get("jid") or "unlinked",
    ),
    WhatsAppSensorDescription(
        key="messages_sent",
        translation_key="messages_sent",
        icon="mdi:send-check",
        state_class=SensorStateClass.TOTAL_INCREASING,
        value_fn=lambda c: int(c.status.get("messages_sent", 0)),
    ),
    WhatsAppSensorDescription(
        key="messages_received",
        translation_key="messages_received",
        icon="mdi:inbox-arrow-down",
        state_class=SensorStateClass.TOTAL_INCREASING,
        value_fn=lambda c: int(c.status.get("messages_received", 0)),
    ),
    WhatsAppSensorDescription(
        key="messages_failed",
        translation_key="messages_failed",
        icon="mdi:alert-circle-outline",
        entity_category=EntityCategory.DIAGNOSTIC,
        state_class=SensorStateClass.TOTAL_INCREASING,
        value_fn=lambda c: int(c.status.get("messages_failed", 0)),
    ),
)


async def async_setup_entry(
    hass: HomeAssistant,
    entry: ConfigEntry,
    async_add_entities: AddEntitiesCallback,
) -> None:
    """Set up sensors for a config entry."""
    coordinator: WhatsAppStudioCoordinator = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(WhatsAppStudioSensor(coordinator, desc) for desc in SENSORS)


class WhatsAppStudioSensor(WhatsAppStudioEntity, SensorEntity):
    """Sensor exposing bridge state or message counters."""

    entity_description: WhatsAppSensorDescription

    def __init__(
        self,
        coordinator: WhatsAppStudioCoordinator,
        description: WhatsAppSensorDescription,
    ) -> None:
        super().__init__(coordinator, description.key)
        self.entity_description = description

    @property
    def native_value(self) -> Any:
        return self.entity_description.value_fn(self.coordinator)

    @property
    def extra_state_attributes(self) -> dict[str, Any] | None:
        if self.entity_description.attrs_fn is None:
            return None
        return self.entity_description.attrs_fn(self.coordinator)
