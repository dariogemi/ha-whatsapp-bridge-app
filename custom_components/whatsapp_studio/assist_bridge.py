"""One-click Home Assistant Assist (Text & Voice Note) bridge for WhatsApp."""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator
import logging
import os
import re
import time
from typing import TYPE_CHECKING, Any
from urllib.parse import quote

if TYPE_CHECKING:
    from .coordinator import WhatsAppStudioCoordinator

_LOGGER = logging.getLogger(__name__)
_NON_DIGIT_RE = re.compile(r"[^\d]+")


def normalize_phone_digits(raw: str) -> str:
    """Extract normalized international digits from a phone string or JID."""
    head = (raw or "").split("@", 1)[0]
    return _NON_DIGIT_RE.sub("", head)


def parse_allowed_numbers(raw: str | list[str] | None) -> list[str]:
    """Parse comma/newline-separated phone numbers or a list into clean digits."""
    if not raw:
        return []
    if isinstance(raw, str):
        parts = re.split(r"[,;\n\r]+", raw)
    else:
        parts = [str(item) for item in raw]
    cleaned: list[str] = []
    for part in parts:
        digits = normalize_phone_digits(part.strip())
        if digits and digits not in cleaned:
            cleaned.append(digits)
    return cleaned


def is_sender_authorized(sender: str, allowed_numbers: list[str]) -> bool:
    """Verify whether the sender phone matches the authorized Assist whitelist."""
    if not allowed_numbers:
        return False
    s_digits = normalize_phone_digits(sender)
    if not s_digits:
        return False
    return s_digits in set(allowed_numbers)


def extract_assist_prompt(body: str, prefix: str, is_group: bool) -> str | None:
    """Extract the Assist prompt, requiring an explicit prefix in group chats."""
    text = (body or "").strip()
    if not text:
        return None
    pref = (prefix or "").strip()

    if pref:
        if text.lower().startswith(pref.lower()):
            rest = text[len(pref) :].lstrip(" \t:,;-")
            return rest if rest else None
        if is_group:
            return None
        return text

    if is_group:
        return None
    return text


async def _bytes_chunks(data: bytes, chunk_size: int = 4096) -> AsyncIterator[bytes]:
    for idx in range(0, len(data), chunk_size):
        yield data[idx : idx + chunk_size]


class WhatsAppAssistBridge:
    """Handles incoming text and voice notes routed to Home Assistant Assist."""

    def __init__(self, hass: Any, coordinator: WhatsAppStudioCoordinator) -> None:
        self.hass = hass
        self.coordinator = coordinator

    def _opt(self, key: str, default: Any = None) -> Any:
        entry = self.coordinator.entry
        return entry.options.get(key, entry.data.get(key, default))

    async def async_handle_message(self, data: dict[str, Any]) -> None:
        """Process an incoming WhatsApp message event through HA Assist if enabled."""
        if not self._opt("assist_enabled", False):
            return
        if data.get("from_me"):
            return

        allowed = parse_allowed_numbers(self._opt("assist_allowed_numbers", ""))
        sender = str(data.get("sender") or "")
        if not is_sender_authorized(sender, allowed):
            return

        is_group = bool(data.get("is_group") or data.get("is_channel"))
        prefix = str(self._opt("assist_prefix", "!ha") or "")
        prompt: str | None = None
        was_voice = False

        mime = str(data.get("media_mimetype") or "").lower()
        media_path = str(data.get("media_path") or "").strip()
        stt_entity = str(self._opt("assist_stt_entity", "") or "").strip()

        if data.get("has_media") and mime.startswith("audio/") and media_path:
            if not stt_entity:
                return
            prompt = await self._transcribe_voice_note(media_path, stt_entity)
            if not prompt:
                return
            was_voice = True
        else:
            prompt = extract_assist_prompt(str(data.get("body") or ""), prefix, is_group)
            if not prompt:
                return

        reply_text = await self._run_conversation(prompt, sender)
        if not reply_text:
            return

        target_jid = str(data.get("from") or sender)
        msg_id = str(data.get("message_id") or "")
        tts_entity = str(self._opt("assist_tts_entity", "") or "").strip()
        voice_mode = str(self._opt("assist_reply_voice", "on_voice") or "on_voice")

        wants_voice = bool(
            tts_entity
            and (voice_mode == "always" or (voice_mode == "on_voice" and was_voice))
        )

        if wants_voice:
            try:
                await self.coordinator.client.async_send_presence(
                    {"recipient": target_jid, "state": "recording"}
                )
            except Exception:
                pass
            ogg_path = await self._synthesize_ogg_voice(reply_text, tts_entity)
            if ogg_path:
                try:
                    await self.coordinator.client.async_send_message(
                        {
                            "recipient": target_jid,
                            "media_path": ogg_path,
                            "filename": os.path.basename(ogg_path),
                            "reply_to": msg_id,
                            "typing": True,
                        }
                    )
                    return
                except Exception as err:
                    _LOGGER.warning("Assist voice reply failed, falling back to text: %s", err)
                finally:
                    try:
                        os.remove(ogg_path)
                    except OSError:
                        pass

        try:
            await self.coordinator.client.async_send_message(
                {
                    "recipient": target_jid,
                    "message": reply_text,
                    "reply_to": msg_id,
                    "typing": True,
                }
            )
        except Exception as err:
            _LOGGER.warning("Assist text reply failed: %s", err)

    async def _run_conversation(self, prompt: str, sender: str) -> str:
        svc_data: dict[str, Any] = {
            "text": prompt,
            "conversation_id": f"wa_{self.coordinator.entry.entry_id}_{normalize_phone_digits(sender)}",
        }
        if agent_id := str(self._opt("assist_agent_id", "") or "").strip():
            svc_data["agent_id"] = agent_id

        try:
            res = await self.hass.services.async_call(
                "conversation",
                "process",
                svc_data,
                blocking=True,
                return_response=True,
            )
            speech = (
                (res or {})
                .get("response", {})
                .get("speech", {})
                .get("plain", {})
                .get("speech")
            )
            return str(speech or "").strip()
        except Exception as err:
            _LOGGER.warning("Assist conversation.process failed: %s", err)
            return ""

    async def _transcribe_voice_note(self, media_path: str, stt_entity: str) -> str | None:
        try:
            from homeassistant.components import stt
        except ImportError:
            return None

        if not os.path.isfile(media_path):
            return None

        entity = stt.async_get_speech_to_text_entity(self.hass, stt_entity)
        if entity is None:
            _LOGGER.warning("Configured STT entity %s not found", stt_entity)
            return None

        try:
            proc = await asyncio.create_subprocess_exec(
                "ffmpeg",
                "-y",
                "-i",
                media_path,
                "-ar",
                "16000",
                "-ac",
                "1",
                "-f",
                "s16le",
                "-",
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            pcm_bytes, _ = await asyncio.wait_for(proc.communicate(), timeout=20)
            if proc.returncode != 0 or not pcm_bytes:
                return None

            lang = (entity.supported_languages or ["es"])[0]
            if self.hass.config.language in (entity.supported_languages or []):
                lang = self.hass.config.language

            metadata = stt.SpeechMetadata(
                language=lang,
                format=stt.AudioFormats.WAV,
                codec=stt.AudioCodecs.PCM,
                bit_rate=stt.AudioBitRates.BITRATE_16,
                sample_rate=stt.AudioSampleRates.RATE_16000,
                channel=stt.AudioChannels.CHANNEL_MONO,
            )
            result = await entity.async_process_audio_stream(metadata, _bytes_chunks(pcm_bytes))
            if result.result == stt.SpeechResultState.SUCCESS and result.text:
                return result.text.strip()
        except Exception as err:
            _LOGGER.warning("Assist STT transcription failed: %s", err)
        return None

    async def _synthesize_ogg_voice(self, text: str, tts_entity: str) -> str | None:
        try:
            from homeassistant.components import tts
        except ImportError:
            return None

        media_dir = "/media/whatsapp"
        if not os.path.isdir("/media"):
            return None
        os.makedirs(media_dir, exist_ok=True)
        ts = int(time.time() * 1000)
        raw_tmp = os.path.join(media_dir, f"assist_tts_{ts}.tmp")
        out_ogg = os.path.join(media_dir, f"assist_tts_{ts}.ogg")

        try:
            media_id = f"media-source://tts/{tts_entity}?message={quote(text)}"
            _ext, audio_bytes = await tts.async_get_media_source_audio(self.hass, media_id)
            with open(raw_tmp, "wb") as fp:
                fp.write(audio_bytes)

            proc = await asyncio.create_subprocess_exec(
                "ffmpeg",
                "-y",
                "-i",
                raw_tmp,
                "-c:a",
                "libopus",
                "-b:a",
                "24k",
                "-ar",
                "16000",
                "-ac",
                "1",
                out_ogg,
                stdout=asyncio.subprocess.PIPE,
                stderr=asyncio.subprocess.PIPE,
            )
            await asyncio.wait_for(proc.communicate(), timeout=25)
            if proc.returncode == 0 and os.path.isfile(out_ogg):
                return out_ogg
        except Exception as err:
            _LOGGER.warning("Assist TTS synthesis failed: %s", err)
        finally:
            try:
                if os.path.exists(raw_tmp):
                    os.remove(raw_tmp)
            except OSError:
                pass
        return None
