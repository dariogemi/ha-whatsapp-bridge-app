"""Async HTTP & WebSocket client for WhatsApp Bridge Studio (decoupled from HA)."""

from __future__ import annotations

import asyncio
import base64
from collections.abc import Awaitable, Callable
import logging
from typing import Any
from urllib.parse import quote, urlparse, urlunparse

import aiohttp

_LOGGER = logging.getLogger(__name__)


class BridgeAPIError(Exception):
    """Base error returned by the WhatsApp Bridge Studio HTTP API."""


class BridgeAuthError(BridgeAPIError):
    """Raised when the bridge rejects the API key (HTTP 401/403)."""


class BridgeConnectionError(BridgeAPIError):
    """Raised when the bridge cannot be reached or times out."""


def normalize_urls(raw_url: str) -> tuple[str, str]:
    """Normalize a user-provided bridge URL into (http_base_url, ws_url)."""
    val = (raw_url or "").strip().rstrip("/")
    if not val:
        val = "http://local-whatsapp-bridge:8765"

    if val.startswith("ws://"):
        val = "http://" + val[5:]
    elif val.startswith("wss://"):
        val = "https://" + val[6:]
    elif "://" not in val:
        val = "http://" + val

    parsed = urlparse(val)
    path = parsed.path.rstrip("/")
    for suffix in ("/api/ws", "/health", "/api/status"):
        if path.endswith(suffix):
            path = path[: -len(suffix)]
            break

    http_base = urlunparse((parsed.scheme, parsed.netloc, path, "", "", "")).rstrip("/")
    ws_scheme = "wss" if parsed.scheme == "https" else "ws"
    ws_path = f"{path}/api/ws" if path else "/api/ws"
    ws_url = urlunparse((ws_scheme, parsed.netloc, ws_path, "", "", ""))
    return http_base, ws_url


class WhatsAppStudioClient:
    """Client wrapping all HTTP REST and WebSocket endpoints of WhatsApp Bridge Studio."""

    def __init__(
        self,
        session: aiohttp.ClientSession,
        bridge_url: str,
        api_key: str = "",
        account_id: str = "default",
    ) -> None:
        self._session = session
        self.http_base, base_ws = normalize_urls(bridge_url)
        self.api_key = (api_key or "").strip()
        self.account_id = (account_id or "default").strip() or "default"
        self.ws_url = f"{base_ws}?account_id={self.account_id}"

    def build_headers(self) -> dict[str, str]:
        """Build authentication and account headers."""
        headers: dict[str, str] = {
            "Content-Type": "application/json",
            "X-Account-ID": self.account_id,
        }
        if self.api_key:
            headers["X-API-Key"] = self.api_key
            headers["Authorization"] = f"Bearer {self.api_key}"
        return headers

    async def _request(
        self,
        method: str,
        path: str,
        payload: dict[str, Any] | None = None,
        params: dict[str, str] | None = None,
        timeout_sec: int = 30,
    ) -> dict[str, Any]:
        url = f"{self.http_base}{path}"
        timeout = aiohttp.ClientTimeout(total=timeout_sec)
        try:
            async with self._session.request(
                method,
                url,
                json=payload,
                params=params,
                headers=self.build_headers(),
                timeout=timeout,
            ) as resp:
                if resp.status in (401, 403):
                    raise BridgeAuthError(f"Unauthorized (HTTP {resp.status}) at {path}")

                if resp.status == 204:
                    return {"ok": True}

                try:
                    data: dict[str, Any] = await resp.json(content_type=None)
                except Exception:
                    text = await resp.text()
                    data = {"ok": resp.status < 400, "details": text}

                if resp.status >= 400:
                    detail = data.get("details") or data.get("message") or f"HTTP {resp.status}"
                    raise BridgeAPIError(str(detail))
                return data
        except (BridgeAuthError, BridgeAPIError):
            raise
        except (aiohttp.ClientError, asyncio.TimeoutError) as err:
            raise BridgeConnectionError(f"Failed connecting to {url}: {err}") from err

    async def async_get_health(self) -> dict[str, Any]:
        return await self._request("GET", "/health", timeout_sec=10)

    async def async_get_status(self) -> dict[str, Any]:
        return await self._request("GET", "/api/status", timeout_sec=10)

    async def async_test_connection(self) -> dict[str, Any]:
        """Verify reachability and authentication against /health and /api/status."""
        await self.async_get_health()
        return await self.async_get_status()

    async def async_send_message(self, payload: dict[str, Any]) -> dict[str, Any]:
        if payload.get("media_path") or payload.get("media_base64"):
            return await self._request("POST", "/api/send", payload=payload, timeout_sec=60)
        return await self._request("POST", "/api/ha-send", payload=payload, timeout_sec=60)

    async def async_send_poll(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/poll", payload=payload, timeout_sec=30)

    async def async_send_event(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/event", payload=payload, timeout_sec=30)

    async def async_send_location(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/location", payload=payload, timeout_sec=30)

    async def async_send_contact(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/contact", payload=payload, timeout_sec=30)

    async def async_send_broadcast(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/broadcast", payload=payload, timeout_sec=60)

    async def async_react(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/react", payload=payload, timeout_sec=20)

    async def async_edit_message(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/edit", payload=payload, timeout_sec=20)

    async def async_revoke_message(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/revoke", payload=payload, timeout_sec=20)

    async def async_get_groups(self, refresh: bool = False) -> dict[str, Any]:
        params = {"refresh": "true"} if refresh else None
        return await self._request("GET", "/api/groups", params=params, timeout_sec=30)

    async def async_set_group_subject(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/group/subject", payload=payload, timeout_sec=20)

    async def async_set_group_picture(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/group/picture", payload=payload, timeout_sec=30)

    async def async_pair_phone(self, phone: str) -> dict[str, Any]:
        return await self._request("POST", "/api/pair-phone", payload={"phone": phone}, timeout_sec=30)

    async def async_reconnect(self) -> dict[str, Any]:
        return await self._request("POST", "/api/reconnect", payload={}, timeout_sec=15)

    async def async_logout(self) -> dict[str, Any]:
        return await self._request("POST", "/api/logout", payload={}, timeout_sec=15)

    async def async_get_logs(self) -> dict[str, Any]:
        return await self._request("GET", "/api/logs", timeout_sec=15)

    async def async_send_presence(self, payload: dict[str, Any]) -> dict[str, Any]:
        return await self._request("POST", "/api/presence", payload=payload, timeout_sec=10)

    async def async_get_chats(self, limit: int = 500) -> dict[str, Any]:
        return await self._request("GET", "/api/chats", params={"limit": str(limit)}, timeout_sec=20)

    async def async_sync_chats(self, full_sync: bool = True) -> dict[str, Any]:
        return await self._request(
            "POST", "/api/chats/sync", payload={"full_sync": bool(full_sync)}, timeout_sec=35
        )

    async def async_archive_chat(self, chat_jid: str, archived: bool) -> dict[str, Any]:
        encoded = quote(chat_jid, safe="")
        return await self._request(
            "POST",
            f"/api/chats/{encoded}/archive",
            payload={"archived": bool(archived)},
            timeout_sec=15,
        )

    async def async_pin_chat(self, chat_jid: str, pinned: bool) -> dict[str, Any]:
        encoded = quote(chat_jid, safe="")
        return await self._request(
            "POST",
            f"/api/chats/{encoded}/pin",
            payload={"pinned": bool(pinned)},
            timeout_sec=15,
        )

    async def async_set_chat_ai_excluded(self, chat_jid: str, excluded: bool) -> dict[str, Any]:
        encoded = quote(chat_jid, safe="")
        return await self._request(
            "POST",
            f"/api/chats/{encoded}/ai-exclude",
            payload={"excluded": bool(excluded)},
            timeout_sec=15,
        )

    async def async_get_recent_messages(
        self,
        *,
        since_hours: float = 24,
        unread_only: bool = False,
        list_name: str = "",
        exclude_archived: bool = True,
        exclude_muted: bool = False,
        exclude_ai_excluded: bool = True,
        excluded_chats: list[str] | None = None,
        query: str = "",
        limit: int = 50,
        include_own: bool = False,
    ) -> dict[str, Any]:
        params: dict[str, str] = {
            "since_hours": str(since_hours),
            "unread_only": "true" if unread_only else "false",
            "exclude_archived": "true" if exclude_archived else "false",
            "exclude_muted": "true" if exclude_muted else "false",
            "exclude_ai_excluded": "true" if exclude_ai_excluded else "false",
            "include_own": "true" if include_own else "false",
            "limit": str(limit),
        }
        if str(list_name or "").strip():
            params["list_name"] = str(list_name).strip()
        if str(query or "").strip():
            params["query"] = str(query).strip()
        if excluded_chats:
            cleaned = [str(c).strip() for c in excluded_chats if str(c).strip()]
            if cleaned:
                params["excluded_chats"] = ",".join(cleaned)
        return await self._request("GET", "/api/messages/recent", params=params, timeout_sec=20)

    async def async_bulk_chats_action(
        self, chat_jids: list[str], action: str
    ) -> dict[str, Any]:
        return await self._request(
            "POST",
            "/api/chats/bulk",
            payload={"chat_jids": list(chat_jids), "action": str(action)},
            timeout_sec=25,
        )

    async def async_get_chat_messages(
        self, chat_jid: str, limit: int = 50, before: int = 0
    ) -> dict[str, Any]:
        params: dict[str, str] = {"limit": str(limit)}
        if before > 0:
            params["before"] = str(before)
        encoded = quote(chat_jid, safe="")
        return await self._request("GET", f"/api/chats/{encoded}/messages", params=params, timeout_sec=20)

    async def async_mark_chat_read(self, chat_jid: str) -> dict[str, Any]:
        encoded = quote(chat_jid, safe="")
        return await self._request("POST", f"/api/chats/{encoded}/read", payload={}, timeout_sec=15)

    async def async_get_message_transcript(self, message_id: str) -> dict[str, Any]:
        encoded = quote(str(message_id or "").strip(), safe="")
        return await self._request("GET", f"/api/messages/{encoded}/transcript", timeout_sec=10)

    async def async_set_message_transcript(
        self, message_id: str, transcript: str
    ) -> dict[str, Any]:
        encoded = quote(str(message_id or "").strip(), safe="")
        return await self._request(
            "POST",
            f"/api/messages/{encoded}/transcript",
            payload={"transcript": str(transcript or "").strip()},
            timeout_sec=10,
        )

    async def async_get_status_privacy(self, list_name: str = "") -> dict[str, Any]:
        params: dict[str, str] = {}
        if str(list_name or "").strip():
            params["list_name"] = str(list_name).strip()
        return await self._request(
            "GET", "/api/status-privacy", params=params or None, timeout_sec=15
        )

    async def async_get_media_bytes(
        self, message_id: str, fmt: str = "", max_bytes: int = 25 * 1024 * 1024
    ) -> tuple[bytes, str]:
        """Download raw inbound/cached media bytes and mimetype via /api/media/{id}."""
        encoded = quote(message_id, safe="")
        url = f"{self.http_base}/api/media/{encoded}"
        params = {"format": fmt} if fmt else None
        timeout = aiohttp.ClientTimeout(total=30)
        try:
            async with self._session.get(
                url, headers=self.build_headers(), params=params, timeout=timeout
            ) as resp:
                if resp.status in (401, 403):
                    raise BridgeAuthError(f"Unauthorized (HTTP {resp.status}) fetching media")
                if resp.status >= 400:
                    raise BridgeAPIError(f"Media unavailable (HTTP {resp.status})")
                raw = await resp.read()
                if max_bytes > 0 and len(raw) > max_bytes:
                    raise BridgeAPIError(f"Media exceeds {max_bytes // (1024 * 1024)}MB limit")
                mime = (resp.headers.get("Content-Type") or "application/octet-stream").split(";")[0].strip()
                return raw, mime
        except (BridgeAuthError, BridgeAPIError):
            raise
        except (aiohttp.ClientError, asyncio.TimeoutError) as err:
            raise BridgeConnectionError(f"Failed fetching media {url}: {err}") from err

    async def async_get_media_data_url(
        self, message_id: str, fmt: str = ""
    ) -> dict[str, Any]:
        raw, mime = await self.async_get_media_bytes(
            message_id, fmt=fmt, max_bytes=15 * 1024 * 1024
        )
        b64 = base64.b64encode(raw).decode("ascii")
        return {
            "ok": True,
            "mimetype": mime,
            "data_url": f"data:{mime};base64,{b64}",
        }

    async def async_get_chat_avatar_data_url(self, chat_jid: str) -> dict[str, Any]:
        encoded = quote(chat_jid, safe="")
        url = f"{self.http_base}/api/chats/{encoded}/avatar"
        timeout = aiohttp.ClientTimeout(total=15)
        try:
            async with self._session.get(
                url, headers=self.build_headers(), timeout=timeout
            ) as resp:
                if resp.status == 404:
                    return {"ok": False, "not_found": True}
                if resp.status in (401, 403):
                    raise BridgeAuthError(f"Unauthorized (HTTP {resp.status}) fetching avatar")
                if resp.status >= 400:
                    raise BridgeAPIError(f"Avatar unavailable (HTTP {resp.status})")
                raw = await resp.read()
                if not raw or len(raw) > 2 * 1024 * 1024:
                    return {"ok": False, "not_found": True}
                mime = (resp.headers.get("Content-Type") or "image/jpeg").split(";")[0].strip()
                b64 = base64.b64encode(raw).decode("ascii")
                return {
                    "ok": True,
                    "mimetype": mime,
                    "data_url": f"data:{mime};base64,{b64}",
                }
        except (BridgeAuthError, BridgeAPIError):
            raise
        except (aiohttp.ClientError, asyncio.TimeoutError) as err:
            raise BridgeConnectionError(f"Failed fetching avatar {url}: {err}") from err

    async def async_list_accounts(self) -> dict[str, Any]:
        return await self._request("GET", "/api/accounts", timeout_sec=10)

    async def async_create_account(self, account_id: str, label: str = "") -> dict[str, Any]:
        return await self._request(
            "POST",
            "/api/accounts",
            payload={"id": account_id, "label": label},
            timeout_sec=15,
        )

    async def async_delete_account(self, account_id: str) -> dict[str, Any]:
        return await self._request("DELETE", f"/api/accounts/{account_id}", timeout_sec=15)

    async def async_ws_loop(
        self,
        on_event: Callable[[dict[str, Any]], Awaitable[None]],
        on_connected: Callable[[], Awaitable[None]] | None = None,
        on_disconnected: Callable[[str], Awaitable[None]] | None = None,
        on_auth_error: Callable[[], Awaitable[None]] | None = None,
        stop_event: asyncio.Event | None = None,
    ) -> None:
        """Maintain a persistent WebSocket connection with exponential backoff."""
        backoff = 3
        headers = self.build_headers()

        while stop_event is None or not stop_event.is_set():
            try:
                async with self._session.ws_connect(
                    self.ws_url,
                    headers=headers,
                    heartbeat=30,
                ) as ws:
                    backoff = 3
                    if on_connected:
                        await on_connected()

                    async for msg in ws:
                        if stop_event and stop_event.is_set():
                            break
                        if msg.type == aiohttp.WSMsgType.TEXT:
                            try:
                                payload = msg.json()
                            except ValueError:
                                continue
                            await on_event(payload)
                        elif msg.type in (aiohttp.WSMsgType.CLOSED, aiohttp.WSMsgType.ERROR):
                            break

                if on_disconnected:
                    await on_disconnected("WebSocket closed")
            except aiohttp.WSServerHandshakeError as err:
                if err.status in (401, 403):
                    _LOGGER.warning("WebSocket auth rejected (%s)", err.status)
                    if on_auth_error:
                        await on_auth_error()
                    backoff = 60
                else:
                    if on_disconnected:
                        await on_disconnected(str(err))
            except asyncio.CancelledError:
                raise
            except Exception as err:
                if on_disconnected:
                    await on_disconnected(str(err))

            if stop_event and stop_event.is_set():
                break
            try:
                if stop_event:
                    await asyncio.wait_for(stop_event.wait(), timeout=backoff)
                else:
                    await asyncio.sleep(backoff)
            except asyncio.TimeoutError:
                pass
            backoff = min(backoff * 2, 60)
