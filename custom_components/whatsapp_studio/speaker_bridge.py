"""Hybrid speaker announcement bridge (Google Cast/Nest + Alexa notify) for WhatsApp Studio."""

from __future__ import annotations

import asyncio
import logging
import math
import re
import secrets
import time
from typing import TYPE_CHECKING, Any

from homeassistant.exceptions import HomeAssistantError, ServiceValidationError

from .assist_bridge import async_transcribe_whatsapp_audio, strip_tts_markup
from .const import DOMAIN

if TYPE_CHECKING:
    from .coordinator import WhatsAppStudioCoordinator

_LOGGER = logging.getLogger(__name__)

AUDIO_VIEW_PATH = "/api/whatsapp_studio/audio/{token}"
VALID_AUDIO_MODES = frozenset({"auto", "tts", "original_voice", "intro_plus_voice"})
_AUDIO_SUFFIXES = (".mp3", ".ogg", ".wav", ".m4a")
_MAX_ALEXA_CHUNK_CHARS = 220

try:
    from aiohttp import web
    from homeassistant.components.http import HomeAssistantView
except ImportError:  # pragma: no cover - allows standalone unit tests without HA HTTP stack
    web = None  # type: ignore[assignment]
    HomeAssistantView = object  # type: ignore[assignment,misc]


def chunk_announcement_text(text: str, max_chars: int = _MAX_ALEXA_CHUNK_CHARS) -> list[str]:
    """Clean markup/emojis and split long speech text cleanly for Alexa notify limits."""
    cleaned = strip_tts_markup(text)
    cleaned = re.sub(r"\s+", " ", cleaned).strip()
    if not cleaned:
        return []
    limit = max(20, int(max_chars))
    sentence_flush_at = int(limit * 0.59)  # ~130 chars for 220-char limit

    chunks: list[str] = []
    buf = ""
    for word in cleaned.split(" "):
        if not word:
            continue
        candidate = f"{buf} {word}".strip() if buf else word
        if len(candidate) <= limit:
            buf = candidate
            if len(buf) >= sentence_flush_at and buf[-1] in (".", "!", "?"):
                chunks.append(buf)
                buf = ""
        else:
            if buf:
                chunks.append(buf)
            while len(word) > limit:
                chunks.append(word[:limit])
                word = word[limit:]
            buf = word
    if buf:
        chunks.append(buf)
    return chunks


class EphemeralAudioStore:
    """In-memory, TTL-expiring token store for serving private WhatsApp voice notes to speakers."""

    def __init__(
        self,
        *,
        ttl_seconds: int = 300,
        max_items: int = 32,
        max_bytes: int = 15 * 1024 * 1024,
        clock: Any = None,
    ) -> None:
        self._ttl = max(1, int(ttl_seconds))
        self._max_items = max(1, int(max_items))
        self._max_bytes = max(1, int(max_bytes))
        self._clock = clock or time.monotonic
        self._items: dict[str, tuple[bytes, str, float]] = {}

    def _prune(self, now: float) -> None:
        expired = [k for k, (_, _, exp) in self._items.items() if exp <= now]
        for k in expired:
            self._items.pop(k, None)

    def put(self, data: bytes, mimetype: str = "audio/mpeg") -> str:
        """Store audio bytes under a random 256-bit token and return the token."""
        raw = bytes(data or b"")
        if not raw:
            raise ValueError("Cannot store empty audio payload")
        if len(raw) > self._max_bytes:
            raise ValueError(
                f"Audio payload exceeds {self._max_bytes // (1024 * 1024)}MB limit"
            )
        now = float(self._clock())
        self._prune(now)
        while len(self._items) >= self._max_items:
            oldest = min(self._items.items(), key=lambda item: item[1][2])[0]
            self._items.pop(oldest, None)
        token = secrets.token_urlsafe(32)
        clean_mime = str(mimetype or "audio/mpeg").split(";")[0].strip() or "audio/mpeg"
        self._items[token] = (raw, clean_mime, now + self._ttl)
        return token

    def get(self, raw_token: str) -> tuple[bytes, str] | None:
        """Retrieve non-expired (bytes, mimetype) for a token (allowing .mp3/.ogg/.wav suffix)."""
        token = str(raw_token or "").strip()
        if not token:
            return None
        lower = token.lower()
        for suffix in _AUDIO_SUFFIXES:
            if lower.endswith(suffix):
                token = token[: -len(suffix)]
                break
        now = float(self._clock())
        self._prune(now)
        entry = self._items.get(token)
        if entry is None:
            return None
        data, mimetype, _ = entry
        return data, mimetype


class WhatsAppStudioAudioView(HomeAssistantView):
    """Serves short-lived signed WhatsApp voice notes to local Cast/Google Nest speakers."""

    url = AUDIO_VIEW_PATH
    name = "api:whatsapp_studio:audio"
    requires_auth = False

    def __init__(self, store: EphemeralAudioStore) -> None:
        self._store = store

    async def get(self, request: Any, token: str) -> Any:
        entry = self._store.get(token)
        if entry is None:
            return web.Response(status=404, text="Audio token not found or expired")
        data, mimetype = entry
        return web.Response(
            body=data,
            content_type=mimetype,
            headers={"Cache-Control": "no-store"},
        )


def get_audio_store(hass: Any) -> EphemeralAudioStore:
    """Return the singleton EphemeralAudioStore attached to hass.data."""
    domain_data = hass.data.setdefault(DOMAIN, {})
    store = domain_data.get("_audio_store")
    if not isinstance(store, EphemeralAudioStore):
        store = EphemeralAudioStore()
        domain_data["_audio_store"] = store
    return store


def async_register_audio_view(hass: Any) -> None:
    """Register the ephemeral audio proxy view once on Home Assistant's HTTP server."""
    if web is None or HomeAssistantView is object:
        return
    domain_data = hass.data.setdefault(DOMAIN, {})
    if domain_data.get("_audio_view_registered"):
        return
    http_obj = getattr(hass, "http", None)
    if http_obj is None or not hasattr(http_obj, "register_view"):
        return
    http_obj.register_view(WhatsAppStudioAudioView(get_audio_store(hass)))
    domain_data["_audio_view_registered"] = True


def _normalize_entity_list(raw: str | list[str] | None) -> list[str]:
    if not raw:
        return []
    items = [raw] if isinstance(raw, str) else list(raw)
    out: list[str] = []
    for item in items:
        for part in str(item).split(","):
            clean = part.strip()
            if clean and clean not in out:
                out.append(clean)
    return out


def _resolve_ha_base_url(hass: Any) -> str:
    try:
        from homeassistant.helpers.network import get_url

        for kwargs in (
            {"allow_internal": True, "prefer_external": False},
            {},
        ):
            try:
                url = str(get_url(hass, **kwargs) or "").strip().rstrip("/")
                if url:
                    return url
            except Exception:
                continue
    except ImportError:
        pass

    cfg = getattr(hass, "config", None)
    for attr in ("internal_url", "external_url"):
        val = str(getattr(cfg, attr, "") or "").strip().rstrip("/")
        if val:
            return val

    raise HomeAssistantError(
        "Unable to determine Home Assistant URL for speaker audio streaming. "
        "Set internal_url or external_url in Home Assistant network settings."
    )


def _resolve_default_entity(hass: Any, coordinator: Any, option_key: str, domain: str) -> str:
    entry = getattr(coordinator, "entry", None)
    if entry is not None:
        opts = getattr(entry, "options", {}) or {}
        data = getattr(entry, "data", {}) or {}
        configured = str(opts.get(option_key) or data.get(option_key) or "").strip()
        if configured:
            return configured
    states = getattr(hass, "states", None)
    if states is not None and hasattr(states, "async_entity_ids"):
        ids = list(states.async_entity_ids(domain))
        if ids:
            return str(ids[0])
    return ""


async def _restore_volumes_later(
    hass: Any, previous: dict[str, float], delay_seconds: float = 8.0
) -> None:
    await asyncio.sleep(delay_seconds)
    for entity_id, prev_vol in previous.items():
        try:
            await hass.services.async_call(
                "media_player",
                "volume_set",
                {"entity_id": entity_id, "volume_level": prev_vol},
                blocking=False,
            )
        except Exception as err:  # pragma: no cover
            _LOGGER.debug("Failed restoring volume on %s: %s", entity_id, err)


async def async_announce_on_speakers(
    hass: Any,
    coordinator: WhatsAppStudioCoordinator,
    *,
    message: str = "",
    message_id: str = "",
    media_players: str | list[str] | None = None,
    notify_entities: str | list[str] | None = None,
    tts_entity: str = "",
    stt_entity: str = "",
    audio_mode: str = "auto",
    prefix: str = "",
    language: str = "",
    announce: bool = True,
    volume_level: float | None = None,
) -> dict[str, Any]:
    """Announce text or a WhatsApp voice note across Google Cast/Nest and Alexa notify targets."""
    players = _normalize_entity_list(media_players)
    notifiers = _normalize_entity_list(notify_entities)
    if not players and not notifiers:
        raise ServiceValidationError(
            "Provide at least one media_player or notify entity target."
        )

    clean_msg_id = str(message_id or "").strip()
    clean_text = strip_tts_markup(message)
    if not clean_text and not clean_msg_id:
        raise ServiceValidationError("Provide message text or a WhatsApp message_id.")

    mode = str(audio_mode or "auto").strip().lower() or "auto"
    if mode not in VALID_AUDIO_MODES:
        raise ServiceValidationError(
            f"Invalid audio_mode '{mode}'. Expected one of: {', '.join(sorted(VALID_AUDIO_MODES))}."
        )

    if mode == "auto":
        effective_mode = "original_voice" if (clean_msg_id and not clean_text) else "tts"
    elif mode in ("original_voice", "intro_plus_voice") and not clean_msg_id:
        effective_mode = "tts"
    else:
        effective_mode = mode

    errors: list[str] = []
    skipped: list[str] = []
    media_players_sent: list[str] = []
    notify_sent: list[str] = []

    resolved_stt = str(stt_entity or "").strip() or _resolve_default_entity(
        hass, coordinator, "assist_stt_entity", "stt"
    )
    resolved_tts = str(tts_entity or "").strip() or _resolve_default_entity(
        hass, coordinator, "assist_tts_entity", "tts"
    )

    if not clean_text and clean_msg_id and (notifiers or effective_mode == "tts"):
        if resolved_stt:
            stt_res = await async_transcribe_whatsapp_audio(
                hass,
                coordinator,
                stt_entity=resolved_stt,
                message_id=clean_msg_id,
                language=str(language or "").strip(),
            )
            if stt_res.get("ok") and str(stt_res.get("text") or "").strip():
                clean_text = strip_tts_markup(str(stt_res["text"]))
            elif effective_mode == "tts" or not players:
                errors.append(
                    f"STT failed: {stt_res.get('error') or 'no speech recognized'}"
                )
        elif effective_mode == "tts" or not players:
            errors.append("No STT entity available to transcribe WhatsApp audio.")

    prefix_clean = str(prefix or "").strip()
    spoken_text = (
        f"{prefix_clean} {clean_text}".strip()
        if (prefix_clean and clean_text)
        else clean_text
    )

    states = getattr(hass, "states", None)

    async def _run_media_players() -> None:
        if not players:
            return
        available_players: list[str] = []
        for mp in players:
            if states is not None:
                st = states.get(mp)
                if st is None or str(getattr(st, "state", "")).lower() in (
                    "unavailable",
                    "unknown",
                ):
                    skipped.append(mp)
                    continue
            available_players.append(mp)
        if not available_players:
            return

        previous_volumes: dict[str, float] = {}
        if volume_level is not None:
            target_vol = max(0.0, min(1.0, float(volume_level)))
            for mp in available_players:
                if states is not None:
                    st = states.get(mp)
                    prev = (getattr(st, "attributes", None) or {}).get("volume_level")
                    if isinstance(prev, (int, float)):
                        previous_volumes[mp] = float(prev)
                try:
                    await hass.services.async_call(
                        "media_player",
                        "volume_set",
                        {"entity_id": mp, "volume_level": target_vol},
                        blocking=True,
                    )
                except Exception as err:
                    _LOGGER.debug("volume_set failed on %s: %s", mp, err)

        if effective_mode in ("original_voice", "intro_plus_voice"):
            try:
                raw_audio, mime = await coordinator.client.async_get_media_bytes(
                    clean_msg_id, fmt="mp3"
                )
                if not raw_audio:
                    raise RuntimeError("Empty audio returned by bridge")
                token = get_audio_store(hass).put(raw_audio, mime or "audio/mpeg")
                base_url = _resolve_ha_base_url(hass)
                audio_url = f"{base_url}/api/whatsapp_studio/audio/{token}.mp3"
            except Exception as err:
                errors.append(f"Failed preparing original voice audio: {err}")
                return

            if effective_mode == "intro_plus_voice" and resolved_tts:
                intro_text = prefix_clean or "Mensaje de voz de WhatsApp"
                for mp in available_players:
                    svc_data: dict[str, Any] = {
                        "media_player_entity_id": mp,
                        "message": intro_text,
                        "cache": False,
                    }
                    if str(language or "").strip():
                        svc_data["language"] = str(language).strip()
                    try:
                        await hass.services.async_call(
                            "tts",
                            "speak",
                            svc_data,
                            target={"entity_id": resolved_tts},
                            blocking=True,
                        )
                    except Exception as err:
                        _LOGGER.debug("Intro TTS failed on %s: %s", mp, err)
                await asyncio.sleep(2.5)

            for mp in available_players:
                try:
                    await hass.services.async_call(
                        "media_player",
                        "play_media",
                        {
                            "entity_id": mp,
                            "media_content_id": audio_url,
                            "media_content_type": "audio/mpeg",
                            "announce": bool(announce),
                        },
                        blocking=True,
                    )
                    media_players_sent.append(mp)
                except Exception as err:
                    errors.append(f"play_media failed on {mp}: {err}")
        else:
            if not spoken_text:
                errors.append("No text available for TTS announcement.")
                return
            if not resolved_tts:
                errors.append("No TTS entity configured or available.")
                return
            for mp in available_players:
                svc_data = {
                    "media_player_entity_id": mp,
                    "message": spoken_text,
                    "cache": False,
                }
                if str(language or "").strip():
                    svc_data["language"] = str(language).strip()
                try:
                    await hass.services.async_call(
                        "tts",
                        "speak",
                        svc_data,
                        target={"entity_id": resolved_tts},
                        blocking=True,
                    )
                    media_players_sent.append(mp)
                except Exception as err:
                    errors.append(f"tts.speak failed on {mp}: {err}")

        if previous_volumes and hasattr(hass, "async_create_task"):
            hass.async_create_task(_restore_volumes_later(hass, previous_volumes))

    async def _run_notify_entities() -> None:
        if not notifiers:
            return
        if not spoken_text:
            errors.append("No text available for Alexa/notify announcement.")
            return
        chunks = chunk_announcement_text(spoken_text, max_chars=_MAX_ALEXA_CHUNK_CHARS)
        if not chunks:
            errors.append("Announcement text is empty after cleanup.")
            return
        for ne in notifiers:
            if states is not None:
                st = states.get(ne)
                if st is not None and str(getattr(st, "state", "")).lower() == "unavailable":
                    skipped.append(ne)
                    continue
            sent_any = False
            for idx, chunk in enumerate(chunks):
                try:
                    await hass.services.async_call(
                        "notify",
                        "send_message",
                        {"entity_id": ne, "message": chunk},
                        blocking=True,
                    )
                    sent_any = True
                except Exception as err:
                    errors.append(f"notify.send_message failed on {ne}: {err}")
                    break
                if idx < len(chunks) - 1:
                    wait_sec = max(4, math.ceil(len(chunk) / 13.5))
                    await asyncio.sleep(wait_sec)
            if sent_any:
                notify_sent.append(ne)

    await asyncio.gather(_run_media_players(), _run_notify_entities())

    ok = bool(media_players_sent or notify_sent)
    if not ok and errors:
        raise HomeAssistantError("; ".join(errors))

    return {
        "ok": ok,
        "mode": effective_mode,
        "text": spoken_text,
        "media_players_sent": media_players_sent,
        "notify_sent": notify_sent,
        "skipped": skipped,
        "errors": errors,
    }
