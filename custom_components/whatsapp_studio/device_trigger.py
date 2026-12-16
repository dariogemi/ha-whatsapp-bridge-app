"""Device triggers for WhatsApp Bridge Studio automations."""

from __future__ import annotations

from typing import Any

import voluptuous as vol

from homeassistant.components.device_automation import DEVICE_TRIGGER_BASE_SCHEMA
from homeassistant.const import CONF_DEVICE_ID, CONF_DOMAIN, CONF_PLATFORM, CONF_TYPE
from homeassistant.core import CALLBACK_TYPE, Event, HomeAssistant, callback
from homeassistant.helpers import config_validation as cv, device_registry as dr
from homeassistant.helpers.trigger import TriggerActionType, TriggerInfo
from homeassistant.helpers.typing import ConfigType

from .const import (
    DOMAIN,
    EVENT_MESSAGE_RECEIVED,
    EVENT_POLL_VOTE_RECEIVED,
    EVENT_REACTION_RECEIVED,
)

TRIGGER_TYPES = {"message_received", "poll_vote_received", "reaction_received"}

TRIGGER_SCHEMA = DEVICE_TRIGGER_BASE_SCHEMA.extend(
    {
        vol.Required(CONF_TYPE): vol.In(TRIGGER_TYPES),
        vol.Optional("from_number"): cv.string,
        vol.Optional("from_group"): cv.string,
        vol.Optional("from_group_id"): cv.string,
        vol.Optional("contains_text"): cv.string,
        vol.Optional("equals_text"): cv.string,
        vol.Optional("action_id"): cv.string,
        vol.Optional("voter"): cv.string,
        vol.Optional("emoji"): cv.string,
    }
)


async def async_get_triggers(
    _hass: HomeAssistant, device_id: str
) -> list[dict[str, Any]]:
    """Return available WhatsApp Bridge Studio device triggers."""
    return [
        {
            CONF_PLATFORM: "device",
            CONF_DEVICE_ID: device_id,
            CONF_DOMAIN: DOMAIN,
            CONF_TYPE: trigger_type,
        }
        for trigger_type in ("message_received", "poll_vote_received", "reaction_received")
    ]


async def async_get_trigger_capabilities(
    _hass: HomeAssistant, config: ConfigType
) -> dict[str, vol.Schema]:
    """Return UI capability schemas per trigger type."""
    t_type = config.get(CONF_TYPE)
    if t_type == "poll_vote_received":
        return {
            "extra_fields": vol.Schema(
                {
                    vol.Optional("action_id"): str,
                    vol.Optional("voter"): str,
                }
            )
        }
    if t_type == "reaction_received":
        return {"extra_fields": vol.Schema({vol.Optional("emoji"): str})}
    return {
        "extra_fields": vol.Schema(
            {
                vol.Optional("from_number"): str,
                vol.Optional("from_group"): str,
                vol.Optional("from_group_id"): str,
                vol.Optional("contains_text"): str,
                vol.Optional("equals_text"): str,
            }
        )
    }


def _normalize_group_id(val: str) -> str:
    clean = (val or "").strip().lower()
    for suffix in ("@g.us", "@newsletter"):
        if clean.endswith(suffix):
            return clean[: -len(suffix)]
    return clean


def matches_config_entry(
    event_data: dict[str, Any], expected_entry_ids: set[str] | None
) -> bool:
    """Scope events to the selected bridge device in multi-account setups."""
    if not expected_entry_ids:
        return True
    ev_entry = str(event_data.get("config_entry_id") or "").strip()
    if not ev_entry:
        return True
    return ev_entry in expected_entry_ids


def _matches_message(data: dict[str, Any], cfg: ConfigType) -> bool:
    if f_num := (cfg.get("from_number") or "").strip():
        sender = str(data.get("sender") or "")
        if f_num.lstrip("+") not in sender:
            return False
    if f_grp := (cfg.get("from_group") or "").strip():
        g_name = str(data.get("chat_name") or "").lower()
        g_id = str(data.get("group_id") or "")
        if f_grp.lower() != g_name and f_grp != g_id:
            return False
    if f_gid := (cfg.get("from_group_id") or "").strip():
        norm_target = _normalize_group_id(f_gid)
        norm_gid = _normalize_group_id(str(data.get("group_id") or ""))
        norm_from = _normalize_group_id(str(data.get("from") or ""))
        if not norm_target or (norm_target != norm_gid and norm_target != norm_from):
            return False
    if needle := (cfg.get("contains_text") or "").strip():
        if needle.lower() not in str(data.get("body") or "").lower():
            return False
    if exact := (cfg.get("equals_text") or "").strip():
        if exact.lower() != str(data.get("body") or "").strip().lower():
            return False
    return True


def _matches_poll_vote(data: dict[str, Any], cfg: ConfigType) -> bool:
    if act := (cfg.get("action_id") or "").strip():
        if act not in (data.get("selected_action_ids") or []):
            return False
    if voter := (cfg.get("voter") or "").strip():
        if voter.lstrip("+") not in str(data.get("voter") or ""):
            return False
    return True


def _matches_reaction(data: dict[str, Any], cfg: ConfigType) -> bool:
    if emoji := (cfg.get("emoji") or "").strip():
        return str(data.get("emoji") or "") == emoji
    return True


async def async_attach_trigger(
    hass: HomeAssistant,
    config: ConfigType,
    action: TriggerActionType,
    trigger_info: TriggerInfo,
) -> CALLBACK_TYPE:
    """Attach an event listener matching a WhatsApp device trigger."""
    t_type = config[CONF_TYPE]
    event_map = {
        "message_received": (EVENT_MESSAGE_RECEIVED, _matches_message),
        "poll_vote_received": (EVENT_POLL_VOTE_RECEIVED, _matches_poll_vote),
        "reaction_received": (EVENT_REACTION_RECEIVED, _matches_reaction),
    }
    event_name, matcher = event_map[t_type]
    trigger_data = trigger_info.get("trigger_data") or {}

    expected_entry_ids: set[str] = set()
    if device_id := config.get(CONF_DEVICE_ID):
        dev_reg = dr.async_get(hass)
        device = dev_reg.async_get(device_id)
        if device is not None:
            expected_entry_ids.update(
                ident_val for ident_dom, ident_val in device.identifiers if ident_dom == DOMAIN
            )
            expected_entry_ids.update(device.config_entries)

    @callback
    def _handle_event(event: Event) -> None:
        if not matches_config_entry(event.data, expected_entry_ids):
            return
        if not matcher(event.data, config):
            return
        hass.async_create_task(
            action({"trigger": {**trigger_data, "platform": "device", "event": event}})
        )

    return hass.bus.async_listen(event_name, _handle_event)
