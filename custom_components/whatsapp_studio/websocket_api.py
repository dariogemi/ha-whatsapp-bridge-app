"""Home Assistant WebSocket API proxy for the WhatsApp Web Dashboard Card."""

from __future__ import annotations

from typing import Any

import voluptuous as vol

from homeassistant.components import websocket_api
from homeassistant.core import HomeAssistant, callback

from .api import BridgeAPIError
from .assist_bridge import async_transcribe_whatsapp_audio
from .const import DOMAIN
from .coordinator import WhatsAppStudioCoordinator


def _resolve_coord(
    hass: HomeAssistant, entry_id: str | None
) -> WhatsAppStudioCoordinator | None:
    entries: dict[str, WhatsAppStudioCoordinator] = {
        k: v
        for k, v in (hass.data.get(DOMAIN) or {}).items()
        if isinstance(v, WhatsAppStudioCoordinator)
    }
    if not entries:
        return None
    if entry_id:
        return entries.get(entry_id)
    return next(iter(entries.values()))


@callback
def async_register_websocket_api(hass: HomeAssistant) -> None:
    """Register whatsapp_studio/* WebSocket commands once."""
    if hass.data.setdefault(DOMAIN, {}).get("_ws_registered"):
        return
    hass.data[DOMAIN]["_ws_registered"] = True

    websocket_api.async_register_command(hass, ws_list_instances)
    websocket_api.async_register_command(hass, ws_list_chats)
    websocket_api.async_register_command(hass, ws_sync_chats)
    websocket_api.async_register_command(hass, ws_archive_chat)
    websocket_api.async_register_command(hass, ws_pin_chat)
    websocket_api.async_register_command(hass, ws_ai_exclude_chat)
    websocket_api.async_register_command(hass, ws_list_messages)
    websocket_api.async_register_command(hass, ws_send_message)
    websocket_api.async_register_command(hass, ws_react_message)
    websocket_api.async_register_command(hass, ws_send_poll)
    websocket_api.async_register_command(hass, ws_mark_read)
    websocket_api.async_register_command(hass, ws_get_media)
    websocket_api.async_register_command(hass, ws_get_avatar)
    websocket_api.async_register_command(hass, ws_bulk_chats)
    websocket_api.async_register_command(hass, ws_transcribe_audio)


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/instances",
    }
)
@callback
def ws_list_instances(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    """Return configured WhatsApp Studio instances and connection state."""
    out: list[dict[str, Any]] = []
    for entry_id, coord in (hass.data.get(DOMAIN) or {}).items():
        if not isinstance(coord, WhatsAppStudioCoordinator):
            continue
        out.append(
            {
                "entry_id": entry_id,
                "title": coord.entry.title,
                "account_id": coord.client.account_id,
                "connected": bool(coord.bridge_online and coord.status.get("connected")),
                "bridge_online": coord.bridge_online,
                "state": coord.status.get("state", "unknown"),
                "jid": coord.status.get("jid", ""),
                "version": coord.status.get("version", "2.2.0"),
            }
        )
    connection.send_result(msg["id"], {"instances": out})


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/chats",
        vol.Optional("entry_id"): str,
        vol.Optional("limit", default=500): int,
    }
)
@websocket_api.async_response
async def ws_list_chats(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_get_chats(limit=int(msg.get("limit", 500)))
        connection.send_result(
            msg["id"],
            {
                "entry_id": coord.entry.entry_id,
                "account_id": coord.client.account_id,
                "chats": res.get("chats", []),
                "lists": res.get("lists", []),
                "archived_count": res.get("archived_count", 0),
                "contacts": res.get("contacts", []),
            },
        )
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/sync_chats",
        vol.Optional("entry_id"): str,
        vol.Optional("full_sync", default=True): bool,
    }
)
@websocket_api.async_response
async def ws_sync_chats(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_sync_chats(full_sync=bool(msg.get("full_sync", True)))
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/archive_chat",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
        vol.Required("archived"): bool,
    }
)
@websocket_api.async_response
async def ws_archive_chat(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_archive_chat(msg["chat_jid"], bool(msg["archived"]))
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/pin_chat",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
        vol.Required("pinned"): bool,
    }
)
@websocket_api.async_response
async def ws_pin_chat(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_pin_chat(msg["chat_jid"], bool(msg["pinned"]))
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/messages",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
        vol.Optional("limit", default=50): int,
        vol.Optional("before", default=0): int,
    }
)
@websocket_api.async_response
async def ws_list_messages(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_get_chat_messages(
            chat_jid=msg["chat_jid"],
            limit=int(msg.get("limit", 50)),
            before=int(msg.get("before", 0)),
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/send",
        vol.Optional("entry_id"): str,
        vol.Required("recipient"): str,
        vol.Optional("message", default=""): str,
        vol.Optional("reply_to", default=""): str,
        vol.Optional("media_base64", default=""): str,
        vol.Optional("filename", default=""): str,
        vol.Optional("expiration", default=0): int,
    }
)
@websocket_api.async_response
async def ws_send_message(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    payload: dict[str, Any] = {
        "recipient": msg["recipient"],
        "message": msg.get("message", ""),
    }
    if msg.get("reply_to"):
        payload["reply_to"] = msg["reply_to"]
    if msg.get("media_base64"):
        payload["media_base64"] = msg["media_base64"]
    if msg.get("filename"):
        payload["filename"] = msg["filename"]
    if msg.get("expiration"):
        payload["expiration"] = int(msg["expiration"])
    try:
        res = await coord.client.async_send_message(payload)
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/react",
        vol.Optional("entry_id"): str,
        vol.Required("recipient"): str,
        vol.Required("message_id"): str,
        vol.Optional("emoji", default=""): str,
    }
)
@websocket_api.async_response
async def ws_react_message(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_react(
            {
                "recipient": msg["recipient"],
                "message_id": msg["message_id"],
                "emoji": msg.get("emoji", ""),
            }
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/poll",
        vol.Optional("entry_id"): str,
        vol.Required("recipient"): str,
        vol.Required("question"): str,
        vol.Required("options"): [str],
        vol.Optional("allow_multiple_answers", default=False): bool,
    }
)
@websocket_api.async_response
async def ws_send_poll(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_send_poll(
            {
                "recipient": msg["recipient"],
                "question": msg["question"],
                "options": msg["options"],
                "allow_multiple_answers": bool(msg.get("allow_multiple_answers", False)),
            }
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/mark_read",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
    }
)
@websocket_api.async_response
async def ws_mark_read(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_mark_chat_read(msg["chat_jid"])
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/media",
        vol.Optional("entry_id"): str,
        vol.Required("message_id"): str,
        vol.Optional("format", default=""): str,
    }
)
@websocket_api.async_response
async def ws_get_media(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_get_media_data_url(
            msg["message_id"],
            fmt=str(msg.get("format", "") or ""),
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/avatar",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
    }
)
@websocket_api.async_response
async def ws_get_avatar(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_get_chat_avatar_data_url(msg["chat_jid"])
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/ai_exclude_chat",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jid"): str,
        vol.Required("excluded"): bool,
    }
)
@websocket_api.async_response
async def ws_ai_exclude_chat(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_set_chat_ai_excluded(
            msg["chat_jid"], bool(msg["excluded"])
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/bulk_chats",
        vol.Optional("entry_id"): str,
        vol.Required("chat_jids"): [str],
        vol.Required("action"): vol.In(
            ["archive", "unarchive", "mark_read", "mark_unread", "delete", "ai_exclude", "ai_include"]
        ),
    }
)
@websocket_api.async_response
async def ws_bulk_chats(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await coord.client.async_bulk_chats_action(
            list(msg.get("chat_jids") or []),
            str(msg["action"]),
        )
        connection.send_result(msg["id"], res)
    except BridgeAPIError as err:
        connection.send_error(msg["id"], "bridge_error", str(err))


@websocket_api.websocket_command(
    {
        vol.Required("type"): "whatsapp_studio/transcribe_audio",
        vol.Optional("entry_id"): str,
        vol.Required("message_id"): str,
        vol.Optional("stt_entity", default=""): str,
        vol.Optional("language", default=""): str,
        vol.Optional("force", default=False): bool,
    }
)
@websocket_api.async_response
async def ws_transcribe_audio(
    hass: HomeAssistant,
    connection: websocket_api.ActiveConnection,
    msg: dict[str, Any],
) -> None:
    coord = _resolve_coord(hass, msg.get("entry_id"))
    if coord is None:
        connection.send_error(msg["id"], "not_found", "No WhatsApp Bridge Studio instance configured.")
        return
    try:
        res = await async_transcribe_whatsapp_audio(
            hass,
            coord,
            stt_entity=str(msg.get("stt_entity") or ""),
            message_id=str(msg["message_id"]),
            language=str(msg.get("language") or ""),
            use_cache=not bool(msg.get("force", False)),
            save_transcript=True,
            force=bool(msg.get("force", False)),
        )
        connection.send_result(msg["id"], res)
    except Exception as err:
        connection.send_error(msg["id"], "transcribe_error", str(err))
