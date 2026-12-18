"""Service handlers for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Awaitable, Callable
import re
from typing import Any

import voluptuous as vol

from homeassistant.components import persistent_notification
from homeassistant.core import HomeAssistant, ServiceCall, ServiceResponse, SupportsResponse
from homeassistant.exceptions import HomeAssistantError, ServiceValidationError
from homeassistant.helpers import config_validation as cv

from .api import BridgeAPIError, WhatsAppStudioClient
from .assist_bridge import async_send_tts_voice_note, async_transcribe_whatsapp_audio
from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator

ATTR_CONFIG_ENTRY_ID = "config_entry_id"


def parse_recipient_targets(raw: str | list[str] | None) -> list[str]:
    """Parse single recipient, CSV string, or list of targets into clean target strings."""
    if not raw:
        return []
    if isinstance(raw, list):
        items = [str(item) for item in raw]
    else:
        items = re.split(r"[,;\n\r]+", str(raw))
    cleaned: list[str] = []
    for item in items:
        t = item.strip()
        if t and t not in cleaned:
            cleaned.append(t)
    return cleaned


TARGET_FIELDS = {
    vol.Optional("config_entry_id"): cv.string,
    vol.Optional("recipient"): vol.Any(cv.string, [cv.string]),
    vol.Optional("number"): vol.Any(cv.string, [cv.string]),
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
        vol.Optional("expiration"): vol.All(vol.Coerce(int), vol.Range(min=0)),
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
        vol.Optional("expiration"): vol.All(vol.Coerce(int), vol.Range(min=0)),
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
        vol.Optional("name_filter", default=""): cv.string,
        vol.Optional("create_notification", default=False): cv.boolean,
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

TRANSCRIBE_AUDIO_SCHEMA = vol.Schema(
    {
        vol.Optional("config_entry_id"): cv.string,
        vol.Optional("message_id", default=""): cv.string,
        vol.Optional("media_path", default=""): cv.string,
        vol.Required("stt_entity"): cv.string,
        vol.Optional("language", default=""): cv.string,
    }
)

SEND_TTS_SCHEMA = vol.Schema(
    {
        **TARGET_FIELDS,
        vol.Required("message"): cv.string,
        vol.Required("tts_entity"): cv.string,
        vol.Optional("language", default=""): cv.string,
        vol.Optional("voice", default=""): cv.string,
        vol.Optional("reply_to", default=""): cv.string,
        vol.Optional("typing", default=True): cv.boolean,
    }
)


def _resolve_coordinator(hass: HomeAssistant, entry_id: str | None) -> WhatsAppStudioCoordinator:
    raw = hass.data.get(DOMAIN, {})
    entries: dict[str, WhatsAppStudioCoordinator] = {
        k: v for k, v in raw.items() if isinstance(v, WhatsAppStudioCoordinator)
    }
    if not entries:
        raise ServiceValidationError("No WhatsApp Bridge Studio integration is configured.")
    if entry_id:
        coord = entries.get(entry_id)
        if coord is None:
            raise ServiceValidationError(f"Unknown config_entry_id: {entry_id}")
        return coord
    return next(iter(entries.values()))


async def _call_send_message(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    payload = dict(data)
    has_group = bool(str(payload.get("group") or "").strip() or str(payload.get("group_id") or "").strip())
    targets: list[str] = []
    if not has_group:
        if payload.get("recipient"):
            targets = parse_recipient_targets(payload.get("recipient"))
        elif payload.get("number"):
            targets = parse_recipient_targets(payload.get("number"))

    if len(targets) > 1:
        bcast_payload: dict[str, Any] = {
            "targets": targets,
            "message": payload.get("message", ""),
            "media_url": payload.get("media_url", ""),
            "media_path": payload.get("media_path", ""),
            "filename": payload.get("filename", ""),
            "gif_playback": bool(payload.get("gif_playback", False)),
            "view_once": bool(payload.get("view_once", False)),
            "sync": len(targets) <= 5,
        }
        if payload.get("mentions"):
            bcast_payload["mentions"] = payload["mentions"]
        if "typing" in payload:
            bcast_payload["typing"] = payload["typing"]
        if "expiration" in payload:
            bcast_payload["expiration"] = payload["expiration"]
        res = await coord.client.async_send_broadcast(bcast_payload)
        coord.record_last_event(
            "message_sent",
            chat=", ".join(targets[:3]),
            content=str(payload.get("message") or "[media]"),
        )
        return res

    if len(targets) == 1:
        if payload.get("recipient"):
            payload["recipient"] = targets[0]
        elif payload.get("number"):
            payload["number"] = targets[0]

    res = await coord.client.async_send_message(payload)
    target_label = (
        targets[0]
        if targets
        else str(payload.get("group_id") or payload.get("group") or "")
    )
    coord.record_last_event(
        "message_sent",
        chat=target_label,
        content=str(payload.get("message") or "[media]"),
    )
    return res


async def _call_get_groups(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    groups = await coord.async_refresh_groups(force=bool(data.get("refresh", False)))
    name_filter = str(data.get("name_filter") or "").strip().lower()
    if name_filter:
        groups = [
            g
            for g in groups
            if name_filter in str(g.get("name") or "").lower()
            or name_filter in str(g.get("jid") or "").lower()
        ]
    if data.get("create_notification"):
        lines = ["| Name | Type | ID |", "| :--- | :--- | :--- |"]
        for g in groups[:50]:
            g_name = str(g.get("name") or "(unnamed)").replace("|", "\\|")
            g_type = str(g.get("type") or "group")
            g_jid = str(g.get("jid") or "")
            lines.append(f"| {g_name} | {g_type} | `{g_jid}` |")
        if len(groups) > 50:
            lines.append(f"\n_Showing first 50 of {len(groups)} matching chats._")
        if not groups:
            lines.append("| _(none)_ | - | - |")
        persistent_notification.async_create(
            coord.hass,
            message="\n".join(lines),
            title=f"{coord.entry.title} — Groups & Channels ({len(groups)})",
            notification_id=f"whatsapp_studio_groups_{coord.entry.entry_id}",
        )
    return {"ok": True, "count": len(groups), "groups": groups}


async def _call_pair_phone(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    return await coord.client.async_pair_phone(data["phone"])


async def _call_transcribe_audio(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    res = await async_transcribe_whatsapp_audio(
        coord.hass,
        coord,
        stt_entity=str(data["stt_entity"]),
        message_id=str(data.get("message_id") or ""),
        media_path=str(data.get("media_path") or ""),
        language=str(data.get("language") or ""),
    )
    if not res.get("ok"):
        raise HomeAssistantError(str(res.get("error") or "Audio transcription failed"))
    return res


async def _call_send_tts(
    coord: WhatsAppStudioCoordinator, data: dict[str, Any]
) -> dict[str, Any]:
    target_payload: dict[str, Any] = {}
    for key in ("recipient", "number", "group", "group_id"):
        val = data.get(key)
        if isinstance(val, list):
            targets = parse_recipient_targets(val)
            if targets:
                target_payload[key] = targets[0]
        elif str(val or "").strip():
            if key in ("recipient", "number"):
                targets = parse_recipient_targets(str(val))
                if targets:
                    target_payload[key] = targets[0]
            else:
                target_payload[key] = str(val).strip()

    if not target_payload:
        raise ServiceValidationError("Provide recipient, number, group, or group_id.")

    try:
        res = await async_send_tts_voice_note(
            coord.hass,
            coord,
            target_payload=target_payload,
            message=str(data["message"]),
            tts_entity=str(data["tts_entity"]),
            language=str(data.get("language") or ""),
            voice=str(data.get("voice") or ""),
            reply_to=str(data.get("reply_to") or ""),
            typing=bool(data.get("typing", True)),
        )
    except ValueError as err:
        raise ServiceValidationError(str(err)) from err
    except BridgeAPIError:
        raise
    except Exception as err:
        raise HomeAssistantError(f"TTS voice note send failed: {err}") from err

    target_label = str(
        target_payload.get("recipient")
        or target_payload.get("group_id")
        or target_payload.get("group")
        or target_payload.get("number")
        or ""
    )
    coord.record_last_event(
        "message_sent",
        chat=target_label,
        content=f"[TTS] {str(data.get('message') or '')[:80]}",
    )
    return res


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
        "send_message": (SEND_MESSAGE_SCHEMA, _call_send_message),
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
        "transcribe_audio": (TRANSCRIBE_AUDIO_SCHEMA, _call_transcribe_audio),
        "send_tts": (SEND_TTS_SCHEMA, _call_send_tts),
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
            if _name == "transcribe_audio" and not (
                str(payload.get("message_id") or "").strip()
                or str(payload.get("media_path") or "").strip()
            ):
                raise ServiceValidationError("Provide either message_id or media_path.")
            if _name == "send_tts" and not str(payload.get("message") or "").strip():
                raise ServiceValidationError("Provide a non-empty message for TTS.")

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
