"""Service handlers for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
from typing import Any

import voluptuous as vol

from homeassistant.core import HomeAssistant, ServiceCall, ServiceResponse, SupportsResponse
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError
from homeassistant.helpers import config_validation as cv

from .api import BridgeAPIError, WhatsAppStudioClient
from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator

ATTR_CONFIG_ENTRY_ID = "config_entry_id"

TARGET_FIELDS = {
    vol.Optional("config_entry_id"): cv.string,
    vol.Optional("recipient"): cv.string,
    vol.Optional("number"): cv.string,
    vol.Optional("group"): cv.string,
    vol.Optional("group_id"): cv.string,
}

GROUP_ONLY_FIELDS = {
    vol.Optional("config_entry_id"): cv.string,
    vol.Optional("group"): cv.string,
    vol.Optional("group_id"): cv.string,
}

SEND_MESSAGE_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Optional("message", default=""): cv.string,
        vol.Optional("media_url", default=""): cv.string,
        vol.Optional("media_path", default=""): cv.string,
        vol.Optional("filename", default=""): cv.string,
        vol.Optional("mentions"): vol.All(cv.ensure_list, [cv.string]),
        vol.Optional("reply_to"): cv.string,
        vol.Optional("reply_to_sender"): cv.string,
        vol.Optional("gif_playback", default=False): cv.boolean,
        vol.Optional("view_once", default=False): cv.boolean,
        vol.Optional("typing"): cv.boolean,
    }
)

SEND_POLL_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("question"): cv.string,
        vol.Required("options"): vol.All(cv.ensure_list, [cv.string]),
        vol.Optional("allow_multiple_answers", default=False): cv.boolean,
        vol.Optional("selectable_count"): vol.Coerce(int),
        vol.Optional("action_ids"): vol.All(cv.ensure_list, [cv.string]),
    }
)

SEND_EVENT_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("name"): cv.string,
        vol.Required("start_time"): cv.string,
        vol.Optional("end_time"): cv.string,
        vol.Optional("description"): cv.string,
        vol.Optional("location"): cv.string,
        vol.Optional("join_link"): cv.string,
        vol.Optional("call_type"): vol.In(["video", "voice", "none"]),
    }
)

SEND_LOCATION_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("latitude"): vol.Coerce(float),
        vol.Required("longitude"): vol.Coerce(float),
        vol.Optional("name"): cv.string,
        vol.Optional("address"): cv.string,
    }
)

SEND_CONTACT_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("display_name"): cv.string,
        vol.Optional("phone"): cv.string,
        vol.Optional("vcard"): cv.string,
    }
)

SEND_BROADCAST_SCHEMA = vol.Schema(
    {
        vol.Optional("config_entry_id"): cv.string,
        vol.Required("targets"): vol.All(cv.ensure_list, [cv.string]),
        vol.Optional("message", default=""): cv.string,
        vol.Optional("media_url", default=""): cv.string,
        vol.Optional("media_path", default=""): cv.string,
        vol.Optional("filename", default=""): cv.string,
        vol.Optional("mentions"): vol.All(cv.ensure_list, [cv.string]),
        vol.Optional("gif_playback", default=False): cv.boolean,
        vol.Optional("view_once", default=False): cv.boolean,
        vol.Optional("typing"): cv.boolean,
        vol.Optional("broadcast_delay_ms"): vol.Coerce(int),
        vol.Optional("sync", default=False): cv.boolean,
    }
)

REACT_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("message_id"): cv.string,
        vol.Optional("emoji", default=""): cv.string,
        vol.Optional("sender"): cv.string,
    }
)

EDIT_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("message_id"): cv.string,
        vol.Required("message"): cv.string,
    }
)

REVOKE_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("message_id"): cv.string,
        vol.Optional("sender"): cv.string,
    }
)

GET_GROUPS_SCHEMA = vol.Schema(
    {
        vol.Optional("config_entry_id"): cv.string,
        vol.Optional("refresh", default=False): cv.boolean,
    }
)

SET_GROUP_SUBJECT_SCHEMA = vol.Schema(
    {
        **GROUP_ONLY_FIELDS,
        vol.Required("subject"): cv.string,
    }
)

SET_GROUP_PICTURE_SCHEMA = vol.Schema(
    {
        **GROUP_ONLY_FIELDS,
        vol.Optional("media_url"): cv.string,
        vol.Optional("media_path"): cv.string,
    }
)

PAIR_PHONE_SCHEMA = vol.Schema(
    {
        vol.Optional("config_entry_id"): cv.string,
        vol.Required("phone"): cv.string,
    }
)


def _resolve_coordinator(hass: HomeAssistant, entry_id: str | None) -> WhatsAppStudioCoordinator:
    entries: dict[str, WhatsAppStudioCoordinator] = hass.data.get(DOMAIN, {})
    if not entries:
        raise ServiceValidationError("No WhatsApp Bridge Studio integration is configured.")
    if entry_id:
        coord = entries.get(entry_id)
        if coord is None:
            raise ServiceValidationError(f"Unknown config_entry_id: {entry_id}")
        return coord
    return next(iter(entries.values()))


async def _call_get_groups(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    groups = await coord.async_refresh_groups(force=bool(data.get("refresh", False)))
    return {"ok": True, "count": len(groups), "groups": groups}


async def _call_pair_phone(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    return await coord.client.async_pair_phone(data["phone"])


def _client_forwarder(
    method_getter: Callable[[WhatsAppStudioClient], Callable[[dict[str, Any]], Awaitable[dict[str, Any]]]]
) -> Callable[[WhatsAppStudioCoordinator, dict[str, Any]], Awaitable[dict[str, Any]]]:
    async def _runner(coord: WhatsAppStudioCoordinator, payload: dict[str, Any]) -> dict[str, Any]:
        return await method_getter(coord.client)(payload)

    return _runner


async def async_register_services(hass: HomeAssistant) -> None:
    """Register all whatsapp_studio.* domain services once."""
    if hass.services.has_service(DOMAIN, "send_message"):
        return

    registry: dict[
        str,
        tuple[
            vol.Schema,
            Callable[[WhatsAppStudioCoordinator, dict[str, Any]], Awaitable[dict[str, Any]]],
        ],
    ] = {
        "send_message": (SEND_MESSAGE_SCHEMA, _client_forwarder(lambda c: c.async_send_message)),
        "send_poll": (SEND_POLL_SCHEMA, _client_forwarder(lambda c: c.async_send_poll)),
        "send_event": (SEND_EVENT_SCHEMA, _client_forwarder(lambda c: c.async_send_event)),
        "send_location": (SEND_LOCATION_SCHEMA, _client_forwarder(lambda c: c.async_send_location)),
        "send_contact": (SEND_CONTACT_SCHEMA, _client_forwarder(lambda c: c.async_send_contact)),
        "send_broadcast": (SEND_BROADCAST_SCHEMA, _client_forwarder(lambda c: c.async_send_broadcast)),
        "react": (REACT_SCHEMA, _client_forwarder(lambda c: c.async_react)),
        "edit_message": (EDIT_SCHEMA, _client_forwarder(lambda c: c.async_edit_message)),
        "revoke_message": (REVOKE_SCHEMA, _client_forwarder(lambda c: c.async_revoke_message)),
        "get_groups": (GET_GROUPS_SCHEMA, _call_get_groups),
        "set_group_subject": (SET_GROUP_SUBJECT_SCHEMA, _client_forwarder(lambda c: c.async_set_group_subject)),
        "set_group_picture": (SET_GROUP_PICTURE_SCHEMA, _client_forwarder(lambda c: c.async_set_group_picture)),
        "pair_phone": (PAIR_PHONE_SCHEMA, _call_pair_phone),
    }

    for service_name, (schema, handler) in registry.items():
        async def _service_handler(
            call: ServiceCall,
            _handler: Callable[[WhatsAppStudioCoordinator, dict[str, Any]], Awaitable[dict[str, Any]]] = handler,
            _name: str = service_name,
        ) -> ServiceResponse:
            payload = dict(call.data)
            entry_id = payload.pop(ATTR_CONFIG_ENTRY_ID, None)
            coord = _resolve_coordinator(hass, entry_id)

            if _name == "send_message" and not (
                payload.get("message") or payload.get("media_url") or payload.get("media_path")
            ):
                raise ServiceValidationError("Provide at least one of message, media_url, or media_path.")
            if _name == "set_group_picture" and not (
                payload.get("media_url") or payload.get("media_path")
            ):
                raise ServiceValidationError("Provide either media_url or media_path.")

            try:
                result = await _handler(coord, payload)
            except BridgeAPIError as err:
                raise HomeAssistantError(str(err)) from err

            if call.return_response:
                return result
            return None

        hass.services.async_register(
            DOMAIN,
            service_name,
            _service_handler,
            schema=schema,
            supports_response=SupportsResponse.OPTIONAL,
        )
