"""Config flow and Options flow for WhatsApp Bridge Studio."""

from __future__ import annotations

from collections.abc import Mapping
from typing import Any

import aiohttp
import voluptuous as vol

from homeassistant.config_entries import ConfigEntry, ConfigFlow, ConfigFlowResult, OptionsFlow
from homeassistant.const import CONF_NAME
from homeassistant.core import callback
from homeassistant.helpers import aiohttp_client, selector

from .api import BridgeAuthError, BridgeConnectionError, WhatsAppStudioClient, normalize_urls
from .assist_bridge import parse_allowed_numbers
from .const import (
    ASSIST_REPLY_ALWAYS,
    ASSIST_REPLY_NEVER,
    ASSIST_REPLY_ON_VOICE,
    BRIDGE_URL_CANDIDATES,
    CONF_ACCOUNT_ID,
    CONF_ADMIN_ALERTS_ENABLED,
    CONF_ADMIN_COMMANDS_ENABLED,
    CONF_ADMIN_NUMBERS,
    CONF_AI_ALLOWED_LISTS,
    CONF_AI_COMMAND_CHAT,
    CONF_AI_EXCLUDED_CHATS,
    CONF_AI_EXCLUDE_ARCHIVED,
    CONF_AI_EXCLUDE_MUTED,
    CONF_API_KEY,
    CONF_ASSIST_AGENT_ID,
    CONF_ASSIST_ALLOWED_NUMBERS,
    CONF_ASSIST_ENABLED,
    CONF_ASSIST_PREFIX,
    CONF_ASSIST_REPLY_VOICE,
    CONF_ASSIST_STT_ENTITY,
    CONF_ASSIST_TTS_ENTITY,
    CONF_BRIDGE_URL,
    CONF_MAP_POLL_ACTIONS,
    CONF_TARGETS,
    DEFAULT_ACCOUNT_ID,
    DEFAULT_BRIDGE_URL,
    DEFAULT_NAME,
    DOMAIN,
    TARGET_TYPE_GROUP,
    TARGET_TYPE_GROUP_ID,
    TARGET_TYPE_NUMBER,
)


async def async_discover_bridge_url(hass: HomeAssistant) -> str | None:
    """Auto-detect an installed WhatsApp Bridge Studio App or local gateway."""
    candidates: list[str] = []

    def _add_candidate(url: str) -> None:
        clean = url.strip().rstrip("/")
        if clean and clean not in candidates:
            candidates.append(clean)

    try:
        from homeassistant.components import hassio

        if getattr(hassio, "is_hassio", lambda _h: False)(hass):
            get_addons = getattr(hassio, "async_get_addons_info", None)
            if get_addons is not None:
                addons = await get_addons(hass)
                items = addons.values() if isinstance(addons, dict) else addons
                for addon in items or ():
                    if not isinstance(addon, dict):
                        continue
                    slug = str(addon.get("slug") or "")
                    if slug == "whatsapp_bridge" or slug.endswith("_whatsapp_bridge"):
                        _add_candidate(f"http://{slug.replace('_', '-')}:8765")
    except Exception:
        pass

    for url in BRIDGE_URL_CANDIDATES:
        _add_candidate(url)

    session = aiohttp_client.async_get_clientsession(hass)
    timeout = aiohttp.ClientTimeout(total=1.8)
    for url in candidates:
        try:
            async with session.get(f"{url}/health", timeout=timeout) as resp:
                if resp.status != 200:
                    continue
                payload = await resp.json(content_type=None)
                if isinstance(payload, dict) and (
                    payload.get("ok") is True or "version" in payload or "service" in payload
                ):
                    return url
        except Exception:
            continue
    return None


class WhatsAppStudioConfigFlow(ConfigFlow, domain=DOMAIN):
    """Handle config flow for WhatsApp Bridge Studio."""

    VERSION = 1

    async def async_step_user(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Handle the initial setup step."""
        errors: dict[str, str] = {}
        if user_input is not None:
            raw_url = user_input[CONF_BRIDGE_URL]
            http_base, _ = normalize_urls(raw_url)
            api_key = (user_input.get(CONF_API_KEY) or "").strip()
            account_id = (user_input.get(CONF_ACCOUNT_ID) or DEFAULT_ACCOUNT_ID).strip().lower() or DEFAULT_ACCOUNT_ID

            await self.async_set_unique_id(f"{http_base}#{account_id}")
            self._abort_if_unique_id_configured()

            session = aiohttp_client.async_get_clientsession(self.hass)
            client = WhatsAppStudioClient(
                session=session,
                bridge_url=http_base,
                api_key=api_key,
                account_id=account_id,
            )
            try:
                await client.async_test_connection()
            except BridgeAuthError:
                errors["base"] = "invalid_auth"
            except BridgeConnectionError:
                errors["base"] = "cannot_connect"
            except Exception:
                errors["base"] = "unknown"
            else:
                title = (user_input.get(CONF_NAME) or DEFAULT_NAME).strip() or DEFAULT_NAME
                return self.async_create_entry(
                    title=title,
                    data={
                        CONF_BRIDGE_URL: http_base,
                        CONF_API_KEY: api_key,
                        CONF_ACCOUNT_ID: account_id,
                        CONF_MAP_POLL_ACTIONS: bool(user_input.get(CONF_MAP_POLL_ACTIONS, True)),
                    },
                    options={CONF_TARGETS: [], CONF_MAP_POLL_ACTIONS: bool(user_input.get(CONF_MAP_POLL_ACTIONS, True))},
                )

            suggested_name = user_input.get(CONF_NAME, DEFAULT_NAME)
            suggested_url = user_input.get(CONF_BRIDGE_URL, DEFAULT_BRIDGE_URL)
            suggested_account = user_input.get(CONF_ACCOUNT_ID, DEFAULT_ACCOUNT_ID)
            suggested_map_polls = bool(user_input.get(CONF_MAP_POLL_ACTIONS, True))
        else:
            suggested_name = DEFAULT_NAME
            suggested_url = await async_discover_bridge_url(self.hass) or DEFAULT_BRIDGE_URL
            suggested_account = DEFAULT_ACCOUNT_ID
            suggested_map_polls = True

        schema = vol.Schema(
            {
                vol.Required(CONF_NAME, default=suggested_name): str,
                vol.Required(CONF_BRIDGE_URL, default=suggested_url): str,
                vol.Optional(CONF_ACCOUNT_ID, default=suggested_account): str,
                vol.Optional(CONF_API_KEY, default=""): str,
                vol.Optional(CONF_MAP_POLL_ACTIONS, default=suggested_map_polls): bool,
            }
        )
        return self.async_show_form(step_id="user", data_schema=schema, errors=errors)

    async def async_step_reauth(
        self, _entry_data: Mapping[str, Any]
    ) -> ConfigFlowResult:
        """Trigger re-authentication when the bridge rejects the API key."""
        return await self.async_step_reauth_confirm()

    async def async_step_reauth_confirm(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        """Confirm updated API key during re-authentication."""
        errors: dict[str, str] = {}
        reauth_entry = self._get_reauth_entry()
        bridge_url = reauth_entry.data[CONF_BRIDGE_URL]

        if user_input is not None:
            new_key = (user_input.get(CONF_API_KEY) or "").strip()
            session = aiohttp_client.async_get_clientsession(self.hass)
            account_id = reauth_entry.data.get(CONF_ACCOUNT_ID, DEFAULT_ACCOUNT_ID)
            client = WhatsAppStudioClient(session=session, bridge_url=bridge_url, api_key=new_key, account_id=account_id)
            try:
                await client.async_test_connection()
            except BridgeAuthError:
                errors["base"] = "invalid_auth"
            except BridgeConnectionError:
                errors["base"] = "cannot_connect"
            except Exception:
                errors["base"] = "unknown"
            else:
                return self.async_update_reload_and_abort(
                    reauth_entry,
                    data_updates={CONF_API_KEY: new_key},
                )

        schema = vol.Schema({vol.Required(CONF_API_KEY): str})
        return self.async_show_form(
            step_id="reauth_confirm",
            data_schema=schema,
            description_placeholders={"bridge_url": bridge_url},
            errors=errors,
        )

    @staticmethod
    @callback
    def async_get_options_flow(config_entry: ConfigEntry) -> WhatsAppStudioOptionsFlow:
        return WhatsAppStudioOptionsFlow(config_entry)


class WhatsAppStudioOptionsFlow(OptionsFlow):
    """Manage saved notify targets and general options."""

    def __init__(self, config_entry: ConfigEntry) -> None:
        self._config_entry = config_entry

    async def async_step_init(
        self, _user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        return self.async_show_menu(
            step_id="init",
            menu_options=[
                "add_target",
                "remove_target",
                "assist_settings",
                "ai_scope_settings",
                "admin_settings",
                "settings",
            ],
        )

    async def _async_load_chat_and_list_options(
        self,
    ) -> tuple[list[dict[str, str]], list[dict[str, str]]]:
        chat_opts: list[dict[str, str]] = []
        list_opts: list[dict[str, str]] = []
        coord = self.hass.data.get(DOMAIN, {}).get(self._config_entry.entry_id)
        if coord is None or not hasattr(coord, "client"):
            return chat_opts, list_opts
        try:
            res = await coord.client.async_get_chats(limit=500)
            seen_jids: set[str] = set()
            for ch in res.get("chats") or []:
                jid = str(ch.get("chat_jid") or "").strip()
                if not jid or jid in seen_jids:
                    continue
                seen_jids.add(jid)
                name = str(ch.get("name") or "").strip() or jid.split("@")[0]
                prefix = "📢 " if ch.get("is_channel") else ("👥 " if ch.get("is_group") else "")
                chat_opts.append({"value": jid, "label": f"{prefix}{name} ({jid})"})
            for lst in res.get("lists") or []:
                lname = str(lst.get("name") or "").strip()
                if lname:
                    list_opts.append({"value": lname, "label": f"{lname} ({lst.get('count', 0)})"})
        except Exception:
            pass
        return chat_opts, list_opts

    async def async_step_add_target(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        if user_input is not None:
            existing_chat = str(user_input.get("existing_chat") or "").strip()
            destination = str(user_input.get("destination") or "").strip()
            name = str(user_input.get("name") or "").strip()
            target_type = str(user_input.get("target_type") or TARGET_TYPE_NUMBER)
            if existing_chat and not destination:
                destination = existing_chat
                if existing_chat.endswith(("@g.us", "@newsletter")):
                    target_type = TARGET_TYPE_GROUP_ID
                else:
                    target_type = TARGET_TYPE_NUMBER
            if not name and existing_chat:
                chat_opts, _ = await self._async_load_chat_and_list_options()
                for opt in chat_opts:
                    if opt["value"] == existing_chat:
                        name = opt["label"].split(" (")[0].lstrip("👥📢 ").strip()
                        break
            if not name or not destination:
                errors["base"] = "invalid_target"
            else:
                targets = list(self._config_entry.options.get(CONF_TARGETS, []))
                targets.append(
                    {
                        "name": name,
                        "type": target_type,
                        "destination": destination,
                    }
                )
                new_opts = {**self._config_entry.options, CONF_TARGETS: targets}
                return self.async_create_entry(title="", data=new_opts)

        chat_opts, _ = await self._async_load_chat_and_list_options()
        schema_fields: dict[Any, Any] = {}
        if chat_opts:
            schema_fields[vol.Optional("existing_chat", default="")] = selector.SelectSelector(
                selector.SelectSelectorConfig(
                    options=chat_opts,
                    custom_value=True,
                    mode=selector.SelectSelectorMode.DROPDOWN,
                )
            )
        schema_fields.update(
            {
                vol.Optional("name", default=""): str,
                vol.Required("target_type", default=TARGET_TYPE_NUMBER): vol.In(
                    {
                        TARGET_TYPE_NUMBER: "Phone number",
                        TARGET_TYPE_GROUP: "Group name",
                        TARGET_TYPE_GROUP_ID: "Group / Channel ID",
                    }
                ),
                vol.Optional("destination", default=""): str,
            }
        )
        return self.async_show_form(
            step_id="add_target", data_schema=vol.Schema(schema_fields), errors=errors
        )

    async def async_step_ai_scope_settings(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        opts = self._config_entry.options
        if user_input is not None:
            prev_excl = {
                str(x).strip()
                for x in (opts.get(CONF_AI_EXCLUDED_CHATS) or [])
                if str(x).strip()
            }
            new_excl_list = [
                str(x).strip()
                for x in (user_input.get(CONF_AI_EXCLUDED_CHATS) or [])
                if str(x).strip()
            ]
            new_excl = set(new_excl_list)
            new_opts = {
                **opts,
                CONF_AI_COMMAND_CHAT: str(user_input.get(CONF_AI_COMMAND_CHAT) or "").strip(),
                CONF_AI_EXCLUDE_ARCHIVED: bool(user_input.get(CONF_AI_EXCLUDE_ARCHIVED, True)),
                CONF_AI_EXCLUDE_MUTED: bool(user_input.get(CONF_AI_EXCLUDE_MUTED, False)),
                CONF_AI_EXCLUDED_CHATS: new_excl_list,
                CONF_AI_ALLOWED_LISTS: [
                    str(x).strip()
                    for x in (user_input.get(CONF_AI_ALLOWED_LISTS) or [])
                    if str(x).strip()
                ],
            }
            coord = self.hass.data.get(DOMAIN, {}).get(self._config_entry.entry_id)
            if coord is not None and hasattr(coord, "client"):
                for jid in new_excl - prev_excl:
                    try:
                        await coord.client.async_set_chat_ai_excluded(jid, True)
                    except Exception:
                        pass
                for jid in prev_excl - new_excl:
                    try:
                        await coord.client.async_set_chat_ai_excluded(jid, False)
                    except Exception:
                        pass
            return self.async_create_entry(title="", data=new_opts)

        chat_opts, list_opts = await self._async_load_chat_and_list_options()
        schema = vol.Schema(
            {
                vol.Optional(
                    CONF_AI_COMMAND_CHAT,
                    default=str(opts.get(CONF_AI_COMMAND_CHAT, "")),
                ): selector.SelectSelector(
                    selector.SelectSelectorConfig(
                        options=chat_opts,
                        custom_value=True,
                        mode=selector.SelectSelectorMode.DROPDOWN,
                    )
                ),
                vol.Required(
                    CONF_AI_EXCLUDE_ARCHIVED,
                    default=bool(opts.get(CONF_AI_EXCLUDE_ARCHIVED, True)),
                ): bool,
                vol.Required(
                    CONF_AI_EXCLUDE_MUTED,
                    default=bool(opts.get(CONF_AI_EXCLUDE_MUTED, False)),
                ): bool,
                vol.Optional(
                    CONF_AI_EXCLUDED_CHATS,
                    default=list(opts.get(CONF_AI_EXCLUDED_CHATS) or []),
                ): selector.SelectSelector(
                    selector.SelectSelectorConfig(
                        options=chat_opts,
                        multiple=True,
                        custom_value=True,
                        mode=selector.SelectSelectorMode.DROPDOWN,
                    )
                ),
                vol.Optional(
                    CONF_AI_ALLOWED_LISTS,
                    default=list(opts.get(CONF_AI_ALLOWED_LISTS) or []),
                ): selector.SelectSelector(
                    selector.SelectSelectorConfig(
                        options=list_opts,
                        multiple=True,
                        custom_value=True,
                        mode=selector.SelectSelectorMode.DROPDOWN,
                    )
                ),
            }
        )
        return self.async_show_form(step_id="ai_scope_settings", data_schema=schema)

    async def async_step_remove_target(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        targets = list(self._config_entry.options.get(CONF_TARGETS, []))
        if not targets:
            return await self.async_step_init()

        if user_input is not None:
            idx = int(user_input["target_index"])
            targets.pop(idx)
            new_opts = {**self._config_entry.options, CONF_TARGETS: targets}
            return self.async_create_entry(title="", data=new_opts)

        choices = {
            str(i): f"{t['name']} ({t['type']}: {t['destination']})"
            for i, t in enumerate(targets)
        }
        schema = vol.Schema({vol.Required("target_index"): vol.In(choices)})
        return self.async_show_form(step_id="remove_target", data_schema=schema)

    async def async_step_settings(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        if user_input is not None:
            new_opts = {
                **self._config_entry.options,
                CONF_MAP_POLL_ACTIONS: bool(user_input[CONF_MAP_POLL_ACTIONS]),
            }
            return self.async_create_entry(title="", data=new_opts)

        cur_map = self._config_entry.options.get(
            CONF_MAP_POLL_ACTIONS,
            self._config_entry.data.get(CONF_MAP_POLL_ACTIONS, True),
        )
        schema = vol.Schema({vol.Required(CONF_MAP_POLL_ACTIONS, default=cur_map): bool})
        return self.async_show_form(step_id="settings", data_schema=schema)

    async def async_step_assist_settings(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        if user_input is not None:
            enabled = bool(user_input.get(CONF_ASSIST_ENABLED, False))
            allowed = parse_allowed_numbers(user_input.get(CONF_ASSIST_ALLOWED_NUMBERS, ""))
            if enabled and not allowed:
                errors["base"] = "assist_requires_numbers"
            else:
                new_opts = {
                    **self._config_entry.options,
                    CONF_ASSIST_ENABLED: enabled,
                    CONF_ASSIST_ALLOWED_NUMBERS: (user_input.get(CONF_ASSIST_ALLOWED_NUMBERS) or "").strip(),
                    CONF_ASSIST_PREFIX: (user_input.get(CONF_ASSIST_PREFIX) or "").strip(),
                    CONF_ASSIST_AGENT_ID: (user_input.get(CONF_ASSIST_AGENT_ID) or "").strip(),
                    CONF_ASSIST_STT_ENTITY: (user_input.get(CONF_ASSIST_STT_ENTITY) or "").strip(),
                    CONF_ASSIST_TTS_ENTITY: (user_input.get(CONF_ASSIST_TTS_ENTITY) or "").strip(),
                    CONF_ASSIST_REPLY_VOICE: user_input.get(CONF_ASSIST_REPLY_VOICE, ASSIST_REPLY_ON_VOICE),
                }
                return self.async_create_entry(title="", data=new_opts)

        opts = self._config_entry.options
        schema = vol.Schema(
            {
                vol.Required(CONF_ASSIST_ENABLED, default=bool(opts.get(CONF_ASSIST_ENABLED, False))): bool,
                vol.Optional(CONF_ASSIST_ALLOWED_NUMBERS, default=str(opts.get(CONF_ASSIST_ALLOWED_NUMBERS, ""))): str,
                vol.Optional(CONF_ASSIST_PREFIX, default=str(opts.get(CONF_ASSIST_PREFIX, "!ha"))): str,
                vol.Optional(CONF_ASSIST_AGENT_ID, default=str(opts.get(CONF_ASSIST_AGENT_ID, ""))): str,
                vol.Optional(CONF_ASSIST_STT_ENTITY, default=str(opts.get(CONF_ASSIST_STT_ENTITY, ""))): str,
                vol.Optional(CONF_ASSIST_TTS_ENTITY, default=str(opts.get(CONF_ASSIST_TTS_ENTITY, ""))): str,
                vol.Required(
                    CONF_ASSIST_REPLY_VOICE,
                    default=str(opts.get(CONF_ASSIST_REPLY_VOICE, ASSIST_REPLY_ON_VOICE)),
                ): vol.In(
                    {
                        ASSIST_REPLY_NEVER: "Text only",
                        ASSIST_REPLY_ON_VOICE: "Voice note when input was voice",
                        ASSIST_REPLY_ALWAYS: "Always reply with voice note",
                    }
                ),
            }
        )
        return self.async_show_form(step_id="assist_settings", data_schema=schema, errors=errors)

    async def async_step_admin_settings(
        self, user_input: dict[str, Any] | None = None
    ) -> ConfigFlowResult:
        errors: dict[str, str] = {}
        if user_input is not None:
            alerts_on = bool(user_input.get(CONF_ADMIN_ALERTS_ENABLED, False))
            cmds_on = bool(user_input.get(CONF_ADMIN_COMMANDS_ENABLED, False))
            raw_nums = (user_input.get(CONF_ADMIN_NUMBERS) or "").strip()
            allowed = parse_allowed_numbers(raw_nums)
            if (alerts_on or cmds_on) and not allowed:
                errors["base"] = "admin_requires_numbers"
            else:
                new_opts = {
                    **self._config_entry.options,
                    CONF_ADMIN_NUMBERS: raw_nums,
                    CONF_ADMIN_ALERTS_ENABLED: alerts_on,
                    CONF_ADMIN_COMMANDS_ENABLED: cmds_on,
                }
                return self.async_create_entry(title="", data=new_opts)

        opts = self._config_entry.options
        schema = vol.Schema(
            {
                vol.Optional(CONF_ADMIN_NUMBERS, default=str(opts.get(CONF_ADMIN_NUMBERS, ""))): str,
                vol.Required(
                    CONF_ADMIN_ALERTS_ENABLED,
                    default=bool(opts.get(CONF_ADMIN_ALERTS_ENABLED, False)),
                ): bool,
                vol.Required(
                    CONF_ADMIN_COMMANDS_ENABLED,
                    default=bool(opts.get(CONF_ADMIN_COMMANDS_ENABLED, False)),
                ): bool,
            }
        )
        return self.async_show_form(step_id="admin_settings", data_schema=schema, errors=errors)
