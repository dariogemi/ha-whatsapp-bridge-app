"""Coordinator managing WebSocket state, HA events, QR notifications, and Repairs."""

from __future__ import annotations

import asyncio
from collections.abc import Callable
from datetime import timedelta
import logging
from typing import Any

from homeassistant.components import persistent_notification
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant, callback
from homeassistant.helpers import aiohttp_client, issue_registry as ir
from homeassistant.helpers.event import async_track_time_interval

from .api import BridgeAuthError, BridgeConnectionError, WhatsAppStudioClient
from .assist_bridge import WhatsAppAssistBridge
from .const import (
    CONF_ACCOUNT_ID,
    CONF_API_KEY,
    CONF_BRIDGE_URL,
    CONF_MAP_POLL_ACTIONS,
    DEFAULT_ACCOUNT_ID,
    DOMAIN,
    EVENT_GROUPS_RECEIVED,
    EVENT_MESSAGE_RECEIVED,
    EVENT_POLL_VOTE_RECEIVED,
    EVENT_REACTION_RECEIVED,
    ISSUE_AUTH_FAILED,
    ISSUE_BRIDGE_UNREACHABLE,
    ISSUE_SESSION_UNLINKED,
)

_LOGGER = logging.getLogger(__name__)


class WhatsAppStudioCoordinator:
    """Manages connection, WebSocket events, entities, and Repairs for a bridge entry."""

    def __init__(self, hass: HomeAssistant, entry: ConfigEntry) -> None:
        self.hass = hass
        self.entry = entry
        session = aiohttp_client.async_get_clientsession(hass)
        self.client = WhatsAppStudioClient(
            session=session,
            bridge_url=entry.data[CONF_BRIDGE_URL],
            api_key=entry.data.get(CONF_API_KEY, ""),
            account_id=entry.data.get(CONF_ACCOUNT_ID, DEFAULT_ACCOUNT_ID),
        )
        self.assist = WhatsAppAssistBridge(hass, self)
        self.status: dict[str, Any] = {}
        self.groups: list[dict[str, Any]] = []
        self.bridge_online: bool = False
        self.ws_connected: bool = False
        self._listeners: list[Callable[[], None]] = []
        self._stop_event = asyncio.Event()
        self._ws_task: asyncio.Task[None] | None = None
        self._unsub_fallback: Callable[[], None] | None = None
        self._qr_notif_id = f"whatsapp_studio_qr_{entry.entry_id}"
        self._reauth_triggered = False

    @callback
    def async_add_listener(self, listener: Callable[[], None]) -> Callable[[], None]:
        """Register an entity update listener."""
        self._listeners.append(listener)

        @callback
        def _remove() -> None:
            if listener in self._listeners:
                self._listeners.remove(listener)

        return _remove

    @callback
    def _notify_listeners(self) -> None:
        for listener in list(self._listeners):
            listener()

    async def async_start(self) -> None:
        """Perform initial status check and start persistent WebSocket listener."""
        await self.async_refresh_status()
        self._stop_event.clear()
        self._ws_task = self.hass.async_create_background_task(
            self.client.async_ws_loop(
                on_event=self._handle_ws_event,
                on_connected=self._handle_ws_connected,
                on_disconnected=self._handle_ws_disconnected,
                on_auth_error=self._handle_auth_error,
                stop_event=self._stop_event,
            ),
            name=f"whatsapp_studio_ws_{self.entry.entry_id}",
        )
        self._unsub_fallback = async_track_time_interval(
            self.hass,
            self._async_fallback_poll,
            timedelta(seconds=60),
        )

    async def async_stop(self) -> None:
        """Stop background tasks cleanly."""
        self._stop_event.set()
        if self._unsub_fallback:
            self._unsub_fallback()
            self._unsub_fallback = None
        if self._ws_task:
            self._ws_task.cancel()
            try:
                await self._ws_task
            except asyncio.CancelledError:
                pass
            self._ws_task = None

    async def _async_fallback_poll(self, _now: Any = None) -> None:
        if not self.ws_connected:
            await self.async_refresh_status()

    async def async_refresh_status(self) -> dict[str, Any]:
        """Fetch current status from the bridge via HTTP."""
        try:
            st = await self.client.async_get_status()
            self.status = st
            self.bridge_online = True
            self._reauth_triggered = False
            ir.async_delete_issue(self.hass, DOMAIN, f"{ISSUE_AUTH_FAILED}_{self.entry.entry_id}")
            ir.async_delete_issue(self.hass, DOMAIN, f"{ISSUE_BRIDGE_UNREACHABLE}_{self.entry.entry_id}")
            await self._sync_session_state(st)
            self._notify_listeners()
            return st
        except BridgeAuthError:
            await self._handle_auth_error()
            return {}
        except BridgeConnectionError:
            self.bridge_online = False
            self.ws_connected = False
            ir.async_create_issue(
                self.hass,
                DOMAIN,
                f"{ISSUE_BRIDGE_UNREACHABLE}_{self.entry.entry_id}",
                is_fixable=False,
                severity=ir.IssueSeverity.WARNING,
                translation_key=ISSUE_BRIDGE_UNREACHABLE,
                translation_placeholders={"name": self.entry.title, "url": self.client.http_base},
            )
            self._notify_listeners()
            return {}

    async def async_refresh_groups(self, force: bool = True) -> list[dict[str, Any]]:
        """Refresh joined groups and fire whatsapp_studio_groups_received."""
        resp = await self.client.async_get_groups(refresh=force)
        groups = resp.get("groups", [])
        self.groups = groups
        self.hass.bus.async_fire(
            EVENT_GROUPS_RECEIVED,
            {
                "config_entry_id": self.entry.entry_id,
                "instance": self.entry.title,
                "count": len(groups),
                "groups": groups,
            },
        )
        self._notify_listeners()
        return groups

    async def _handle_ws_connected(self) -> None:
        self.ws_connected = True
        self.bridge_online = True
        self._reauth_triggered = False
        ir.async_delete_issue(self.hass, DOMAIN, f"{ISSUE_AUTH_FAILED}_{self.entry.entry_id}")
        ir.async_delete_issue(self.hass, DOMAIN, f"{ISSUE_BRIDGE_UNREACHABLE}_{self.entry.entry_id}")
        self._notify_listeners()

    async def _handle_ws_disconnected(self, reason: str) -> None:
        _LOGGER.debug("WebSocket disconnected (%s): %s", self.entry.title, reason)
        self.ws_connected = False
        self._notify_listeners()

    async def _handle_auth_error(self) -> None:
        self.ws_connected = False
        self.bridge_online = False
        ir.async_create_issue(
            self.hass,
            DOMAIN,
            f"{ISSUE_AUTH_FAILED}_{self.entry.entry_id}",
            is_fixable=False,
            severity=ir.IssueSeverity.ERROR,
            translation_key=ISSUE_AUTH_FAILED,
            translation_placeholders={"name": self.entry.title},
        )
        if not self._reauth_triggered:
            self._reauth_triggered = True
            self.entry.async_start_reauth(self.hass)
        self._notify_listeners()

    async def _sync_session_state(self, st: dict[str, Any]) -> None:
        connected = bool(st.get("connected"))
        state = str(st.get("state", ""))
        if connected:
            persistent_notification.async_dismiss(self.hass, self._qr_notif_id)
            ir.async_delete_issue(self.hass, DOMAIN, f"{ISSUE_SESSION_UNLINKED}_{self.entry.entry_id}")
        elif state == "logged_out":
            ir.async_create_issue(
                self.hass,
                DOMAIN,
                f"{ISSUE_SESSION_UNLINKED}_{self.entry.entry_id}",
                is_fixable=False,
                severity=ir.IssueSeverity.WARNING,
                translation_key=ISSUE_SESSION_UNLINKED,
                translation_placeholders={"name": self.entry.title},
            )

    async def _handle_ws_event(self, envelope: dict[str, Any]) -> None:
        ev_type = envelope.get("type")
        data = envelope.get("data") or {}
        if not isinstance(data, dict):
            return

        if ev_type == "status":
            self.status = data
            self.bridge_online = True
            await self._sync_session_state(data)
            self._notify_listeners()
        elif ev_type == "qr":
            qr_data_url = data.get("qr_data_url", "")
            msg = (
                f"Scan this QR code in WhatsApp (**Linked Devices → Link a Device**) "
                f"or open the **WhatsApp Bridge** Ingress panel for 8-digit phone pairing.\n\n"
                f"![WhatsApp QR Code]({qr_data_url})"
                if qr_data_url
                else "Open **WhatsApp Bridge Studio** in your sidebar to scan the QR code."
            )
            persistent_notification.async_create(
                self.hass,
                message=msg,
                title=f"{self.entry.title} — Link WhatsApp",
                notification_id=self._qr_notif_id,
            )
            self.status["qr_pending"] = True
            self._notify_listeners()
        elif ev_type == "message_received":
            self.status["messages_received"] = int(self.status.get("messages_received", 0)) + 1
            payload = {
                **data,
                "config_entry_id": self.entry.entry_id,
                "instance": self.entry.title,
            }
            self.hass.bus.async_fire(EVENT_MESSAGE_RECEIVED, payload)
            self.hass.async_create_task(self.assist.async_handle_message(data))
            self._notify_listeners()
        elif ev_type == "poll_vote_received":
            payload = {
                **data,
                "config_entry_id": self.entry.entry_id,
                "instance": self.entry.title,
            }
            self.hass.bus.async_fire(EVENT_POLL_VOTE_RECEIVED, payload)

            map_actions = self.entry.options.get(
                CONF_MAP_POLL_ACTIONS,
                self.entry.data.get(CONF_MAP_POLL_ACTIONS, True),
            )
            if map_actions:
                for act_id in data.get("selected_action_ids") or []:
                    if act_id:
                        self.hass.bus.async_fire(
                            "mobile_app_notification_action",
                            {
                                "action": act_id,
                                "source": DOMAIN,
                                "config_entry_id": self.entry.entry_id,
                                "voter": data.get("voter"),
                                "poll_id": data.get("poll_id"),
                            },
                        )
            self._notify_listeners()
        elif ev_type == "reaction_received":
            payload = {
                **data,
                "config_entry_id": self.entry.entry_id,
                "instance": self.entry.title,
            }
            self.hass.bus.async_fire(EVENT_REACTION_RECEIVED, payload)
            self._notify_listeners()
