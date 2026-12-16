"""Proactive admin alerts and authorized WhatsApp diagnostic commands."""

from __future__ import annotations

import logging
import time
from typing import TYPE_CHECKING, Any

if TYPE_CHECKING:
    from .coordinator import WhatsAppStudioCoordinator

try:
    from .assist_bridge import is_sender_authorized, normalize_phone_digits, parse_allowed_numbers
    from .const import (
        CONF_ADMIN_ALERTS_ENABLED,
        CONF_ADMIN_COMMANDS_ENABLED,
        CONF_ADMIN_NUMBERS,
        CONF_ASSIST_ENABLED,
    )
except ImportError:  # pragma: no cover - direct module loading in standalone unit tests
    from assist_bridge import is_sender_authorized, normalize_phone_digits, parse_allowed_numbers  # type: ignore[no-redef]
    from const import (  # type: ignore[no-redef]
        CONF_ADMIN_ALERTS_ENABLED,
        CONF_ADMIN_COMMANDS_ENABLED,
        CONF_ADMIN_NUMBERS,
        CONF_ASSIST_ENABLED,
    )

_LOGGER = logging.getLogger(__name__)

ADMIN_COMMANDS = {
    "!wa-help",
    "!wa-status",
    "!wa-logs",
    "!wa-reconnect",
    "!wa-diagnose",
}


def format_duration(seconds: float) -> str:
    """Format a duration in seconds into a concise human-readable string."""
    total = max(0, int(seconds))
    hours, rem = divmod(total, 3600)
    minutes, secs = divmod(rem, 60)
    if hours > 0:
        return f"{hours}h {minutes:02d}m {secs:02d}s"
    if minutes > 0:
        return f"{minutes}m {secs:02d}s"
    return f"{secs}s"


def parse_admin_command(body: str) -> str | None:
    """Return the normalized admin command if body matches a known !wa-* command."""
    cmd = (body or "").strip().lower()
    if not cmd:
        return None
    token = cmd.split(None, 1)[0]
    if token in ADMIN_COMMANDS:
        return token
    return None


class WhatsAppAdminTools:
    """Handles proactive admin alerts and authorized !wa-* control commands."""

    def __init__(self, hass: Any, coordinator: WhatsAppStudioCoordinator) -> None:
        self.hass = hass
        self.coordinator = coordinator
        self._was_connected_once = False
        self._disconnected_since: float | None = None

    def _opt(self, key: str, default: Any = None) -> Any:
        entry = self.coordinator.entry
        return entry.options.get(key, entry.data.get(key, default))

    def admin_numbers(self) -> list[str]:
        """Return clean list of authorized admin international phone numbers."""
        return parse_allowed_numbers(self._opt(CONF_ADMIN_NUMBERS, ""))

    async def async_notify_admins(self, message: str) -> None:
        """Send a notification message to every configured admin number."""
        numbers = self.admin_numbers()
        if not numbers:
            return
        for num in numbers:
            try:
                await self.coordinator.client.async_send_message(
                    {"recipient": num, "message": message}
                )
            except Exception as err:
                _LOGGER.debug("Failed notifying admin %s: %s", num, err)

    async def async_handle_connection_state(self, connected: bool) -> None:
        """Track connection transitions and alert admins when recovering from downtime."""
        if connected:
            if self._was_connected_once and self._disconnected_since is not None:
                downtime = time.monotonic() - self._disconnected_since
                self._disconnected_since = None
                if downtime >= 10 and self._opt(CONF_ADMIN_ALERTS_ENABLED, False):
                    await self.async_notify_admins(
                        f"WhatsApp Bridge Studio ({self.coordinator.entry.title}) "
                        f"reconnected after {format_duration(downtime)} offline."
                    )
            self._was_connected_once = True
            return

        if self._was_connected_once and self._disconnected_since is None:
            self._disconnected_since = time.monotonic()

    async def async_notify_ha_started(self) -> None:
        """Send an optional startup alert once Home Assistant finishes booting."""
        if not self._opt(CONF_ADMIN_ALERTS_ENABLED, False):
            return
        if not self.coordinator.status.get("connected"):
            return
        version = self.coordinator.status.get("version", "2.1.0")
        account_id = self.coordinator.client.account_id
        await self.async_notify_admins(
            f"Home Assistant is online. {self.coordinator.entry.title} "
            f"(v{version}, account={account_id}) connected."
        )

    async def async_handle_message(self, data: dict[str, Any]) -> bool:
        """Execute authorized !wa-* admin commands; returns True if handled."""
        if not self._opt(CONF_ADMIN_COMMANDS_ENABLED, False):
            return False
        if data.get("from_me"):
            return False

        sender = str(data.get("sender") or "")
        admins = self.admin_numbers()
        if not is_sender_authorized(sender, admins):
            return False

        cmd = parse_admin_command(str(data.get("body") or ""))
        if not cmd:
            return False

        target_jid = str(data.get("from") or normalize_phone_digits(sender))
        msg_id = str(data.get("message_id") or "")
        reply = await self._execute_command(cmd)
        if reply:
            try:
                await self.coordinator.client.async_send_message(
                    {
                        "recipient": target_jid,
                        "message": reply,
                        "reply_to": msg_id,
                    }
                )
            except Exception as err:
                _LOGGER.warning("Failed sending admin command reply (%s): %s", cmd, err)
        return True

    async def _execute_command(self, cmd: str) -> str:
        if cmd == "!wa-help":
            return (
                "*WhatsApp Bridge Studio — Admin Commands*\n"
                "- `!wa-status`: Connection state, uptime, and counters\n"
                "- `!wa-diagnose`: Live HTTP health + WebSocket check\n"
                "- `!wa-logs`: Last 15 gateway log lines\n"
                "- `!wa-reconnect`: Trigger WhatsApp WebSocket reconnect\n"
                "- `!wa-help`: Show this help"
            )

        if cmd == "!wa-status":
            st = self.coordinator.status or {}
            assist_on = "ON" if self._opt(CONF_ASSIST_ENABLED, False) else "OFF"
            uptime = format_duration(float(st.get("uptime_sec", 0)))
            return (
                f"*{self.coordinator.entry.title} Status*\n"
                f"Version: v{st.get('version', '2.1.0')} | Account: `{self.coordinator.client.account_id}`\n"
                f"State: `{st.get('state', 'unknown')}` (connected={bool(st.get('connected'))})\n"
                f"Uptime: {uptime} | Assist: {assist_on}\n"
                f"Sent: {st.get('messages_sent', 0)} | "
                f"Received: {st.get('messages_received', 0)} | "
                f"Failed: {st.get('messages_failed', 0)}"
            )

        if cmd == "!wa-logs":
            try:
                resp = await self.coordinator.client.async_get_logs()
                lines = resp.get("lines") or []
                tail = "\n".join(str(line) for line in lines[-15:])
                if len(tail) > 2800:
                    tail = tail[-2800:]
                return f"*Gateway Logs (last {min(15, len(lines))} lines)*\n```\n{tail or '(empty)'}\n```"
            except Exception as err:
                return f"Failed fetching logs: {err}"

        if cmd == "!wa-reconnect":
            try:
                await self.coordinator.client.async_reconnect()
                return "Reconnect requested for WhatsApp session."
            except Exception as err:
                return f"Reconnect failed: {err}"

        if cmd == "!wa-diagnose":
            try:
                health = await self.coordinator.client.async_get_health()
                status = await self.coordinator.client.async_get_status()
                return (
                    f"*Diagnostics ({self.coordinator.entry.title})*\n"
                    f"HTTP /health: ok={bool(health.get('ok'))}, bridge={bool(health.get('bridge'))}\n"
                    f"HA WebSocket: {'connected' if self.coordinator.ws_connected else 'disconnected'}\n"
                    f"Account: `{status.get('account_id', 'default')}` | JID: `{status.get('jid', 'unlinked')}`\n"
                    f"WS Clients: {status.get('ws_clients', 0)} | "
                    f"Sent/Recv/Fail: {status.get('messages_sent', 0)}/{status.get('messages_received', 0)}/{status.get('messages_failed', 0)}"
                )
            except Exception as err:
                return f"Diagnostic probe failed: {err}"

        return ""
