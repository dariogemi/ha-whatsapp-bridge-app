"""Validation and unit tests for custom_components/whatsapp_studio and Blueprints."""

from __future__ import annotations

import asyncio
import importlib.util
import json
from pathlib import Path
import py_compile
import shutil
import struct
import subprocess
import sys
import types
import unittest

import yaml

ROOT = Path(__file__).resolve().parent.parent
COMP_DIR = ROOT / "custom_components" / "whatsapp_studio"
BLUEPRINTS_DIR = ROOT / "blueprints" / "automation" / "whatsapp_studio"


class _HABlueprintLoader(yaml.SafeLoader):
    """YAML SafeLoader supporting Home Assistant !input tags."""


def _ha_input_constructor(loader: yaml.Loader, node: yaml.Node) -> str:
    return f"!input:{loader.construct_scalar(node)}"


_HABlueprintLoader.add_constructor("!input", _ha_input_constructor)


def _load_module(name: str, path: Path):
    if "aiohttp" not in sys.modules:
        fake_aiohttp = types.ModuleType("aiohttp")

        class _ClientError(Exception):
            pass

        class _WSServerHandshakeError(_ClientError):
            def __init__(self, status: int = 401):
                self.status = status

        class _ClientTimeout:
            def __init__(self, total=None):
                self.total = total

        class _WSMsgType:
            TEXT = 1
            CLOSED = 2
            ERROR = 3

        class _ClientSession:
            pass

        fake_aiohttp.ClientError = _ClientError
        fake_aiohttp.WSServerHandshakeError = _WSServerHandshakeError
        fake_aiohttp.ClientTimeout = _ClientTimeout
        fake_aiohttp.WSMsgType = _WSMsgType
        fake_aiohttp.ClientSession = _ClientSession
        sys.modules["aiohttp"] = fake_aiohttp

    spec = importlib.util.spec_from_file_location(name, path)
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    sys.modules[name] = mod
    spec.loader.exec_module(mod)
    return mod


class TestHACSManifestSchemasAndBlueprints(unittest.TestCase):
    def test_python_syntax_all_files(self) -> None:
        py_files = sorted(COMP_DIR.glob("*.py"))
        self.assertGreaterEqual(len(py_files), 10)
        for path in py_files:
            py_compile.compile(str(path), doraise=True)

    def test_hacs_json(self) -> None:
        data = json.loads((ROOT / "hacs.json").read_text(encoding="utf-8"))
        self.assertEqual(data["name"], "WhatsApp Bridge Studio")
        self.assertTrue(data["render_readme"])
        self.assertIn("homeassistant", data)

    def test_manifest_json_hassfest_key_order(self) -> None:
        data = json.loads((COMP_DIR / "manifest.json").read_text(encoding="utf-8"))
        keys = list(data.keys())
        self.assertEqual(keys[:2], ["domain", "name"])
        self.assertEqual(keys[2:], sorted(keys[2:]))
        self.assertEqual(data["domain"], "whatsapp_studio")
        self.assertTrue(data["config_flow"])
        self.assertEqual(data["requirements"], [])
        self.assertEqual(data["iot_class"], "local_push")
        self.assertEqual(data["version"], "2.2.1")
        self.assertIn("messaging_notifications.chat_apps", data.get("categories", []))
        self.assertEqual(data.get("dependencies"), ["frontend", "http", "websocket_api"])

    def test_frontend_card_exists_and_valid(self) -> None:
        card_js = COMP_DIR / "frontend" / "whatsapp-studio-chat-card.js"
        self.assertTrue(card_js.is_file(), "missing Lovelace frontend card JS")
        src = card_js.read_text(encoding="utf-8")
        self.assertIn("whatsapp-studio-chat-card", src)
        self.assertIn("whatsapp-studio-chat-card-editor", src)
        self.assertIn("getGridOptions", src)
        self.assertIn("window.customCards", src)
        self.assertIn("is-fullscreen", src)
        if node := shutil.which("node"):
            subprocess.run([node, "--check", str(card_js)], check=True)

    def test_brand_assets_exist_and_dimensions(self) -> None:
        brand_dir = COMP_DIR / "brand"
        expected_dims = {
            "icon.png": (256, 256),
            "icon@2x.png": (512, 512),
            "logo.png": (512, 128),
            "logo@2x.png": (1024, 256),
        }
        for fname, dims in expected_dims.items():
            fpath = brand_dir / fname
            self.assertTrue(fpath.is_file(), f"missing brand asset {fname}")
            raw = fpath.read_bytes()
            self.assertEqual(raw[:8], b"\x89PNG\r\n\x1a\n")
            w, h = struct.unpack(">II", raw[16:24])
            self.assertEqual((w, h), dims, f"unexpected dimensions for {fname}")

    def test_translations_and_services_yaml(self) -> None:
        strings = json.loads((COMP_DIR / "strings.json").read_text(encoding="utf-8"))
        en = json.loads((COMP_DIR / "translations" / "en.json").read_text(encoding="utf-8"))
        es = json.loads((COMP_DIR / "translations" / "es.json").read_text(encoding="utf-8"))
        de = json.loads((COMP_DIR / "translations" / "de.json").read_text(encoding="utf-8"))
        for doc in (strings, en, es, de):
            for section in ("config", "options", "entity", "device_automation", "issues"):
                self.assertIn(section, doc)
            self.assertIn("account_id", doc["config"]["step"]["user"]["data"])
            self.assertIn("assist_settings", doc["options"]["step"])
            self.assertIn("admin_settings", doc["options"]["step"])
            self.assertIn("admin_requires_numbers", doc["options"]["error"])
            self.assertIn("logout", doc["entity"]["button"])
            self.assertIn("assist_enabled", doc["entity"]["switch"])
            self.assertIn("admin_alerts_enabled", doc["entity"]["switch"])

        services = yaml.safe_load((COMP_DIR / "services.yaml").read_text(encoding="utf-8"))
        expected = {
            "send_message",
            "send_poll",
            "send_event",
            "send_location",
            "send_contact",
            "send_broadcast",
            "react",
            "edit_message",
            "revoke_message",
            "get_groups",
            "set_group_subject",
            "set_group_picture",
            "pair_phone",
        }
        self.assertEqual(set(services.keys()), expected)
        self.assertIn("expiration", services["send_message"]["fields"])
        self.assertIn("expiration", services["send_broadcast"]["fields"])
        self.assertIn("name_filter", services["get_groups"]["fields"])
        self.assertIn("create_notification", services["get_groups"]["fields"])

    def test_blueprints_yaml_valid(self) -> None:
        expected_files = [
            "camera_motion_poll.yaml",
            "daily_home_digest.yaml",
            "whatsapp_keyword_action.yaml",
        ]
        for fname in expected_files:
            bp_path = BLUEPRINTS_DIR / fname
            self.assertTrue(bp_path.is_file(), f"missing blueprint {fname}")
            doc = yaml.load(bp_path.read_text(encoding="utf-8"), Loader=_HABlueprintLoader)
            self.assertEqual(doc["blueprint"]["domain"], "automation")
            self.assertIsInstance(doc["blueprint"]["input"], dict)
            self.assertIn("action", doc)


class TestClientAPIAndAssistBridge(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        pkg = types.ModuleType("whatsapp_studio")
        pkg.__path__ = [str(COMP_DIR)]
        sys.modules["whatsapp_studio"] = pkg

        cls.const = _load_module("whatsapp_studio.const", COMP_DIR / "const.py")
        cls.api = _load_module("whatsapp_studio.api", COMP_DIR / "api.py")
        cls.assist = _load_module("whatsapp_studio.assist_bridge", COMP_DIR / "assist_bridge.py")
        cls.admin_tools = _load_module("whatsapp_studio.admin_tools", COMP_DIR / "admin_tools.py")

        # Minimal stubs so services.py can be imported & tested without Home Assistant installed
        if "voluptuous" not in sys.modules:
            fake_vol = types.ModuleType("voluptuous")
            fake_vol.Schema = lambda s: s
            fake_vol.Optional = lambda k, default=None: k
            fake_vol.Required = lambda k: k
            fake_vol.Any = lambda *a: a
            fake_vol.All = lambda *a: a
            fake_vol.Coerce = lambda t: t
            fake_vol.Range = lambda **kw: kw
            fake_vol.In = lambda v: v
            sys.modules["voluptuous"] = fake_vol

        if "homeassistant" not in sys.modules:
            ha_pkg = types.ModuleType("homeassistant")
            ha_comp = types.ModuleType("homeassistant.components")
            ha_pn = types.ModuleType("homeassistant.components.persistent_notification")
            ha_pn.async_create = lambda *a, **kw: None
            ha_core = types.ModuleType("homeassistant.core")
            ha_core.HomeAssistant = object
            ha_core.ServiceCall = object
            ha_core.ServiceResponse = object
            ha_core.SupportsResponse = types.SimpleNamespace(OPTIONAL="optional")
            ha_exc = types.ModuleType("homeassistant.exceptions")
            ha_exc.HomeAssistantError = Exception
            ha_exc.ServiceValidationError = Exception
            ha_helpers = types.ModuleType("homeassistant.helpers")
            ha_cv = types.ModuleType("homeassistant.helpers.config_validation")
            ha_cv.string = str
            ha_cv.boolean = bool
            ha_cv.ensure_list = list
            ha_pkg.__path__ = []
            ha_comp.__path__ = []
            ha_helpers.__path__ = []
            sys.modules["homeassistant"] = ha_pkg
            sys.modules["homeassistant.components"] = ha_comp
            sys.modules["homeassistant.components.persistent_notification"] = ha_pn
            sys.modules["homeassistant.core"] = ha_core
            sys.modules["homeassistant.exceptions"] = ha_exc
            sys.modules["homeassistant.helpers"] = ha_helpers
            sys.modules["homeassistant.helpers.config_validation"] = ha_cv

        # Provide minimal coordinator stub before importing services.py
        if "whatsapp_studio.coordinator" not in sys.modules:
            fake_coord = types.ModuleType("whatsapp_studio.coordinator")
            fake_coord.WhatsAppStudioCoordinator = object
            sys.modules["whatsapp_studio.coordinator"] = fake_coord

        cls.services = _load_module("whatsapp_studio.services", COMP_DIR / "services.py")

    def test_normalize_urls_and_account_headers(self) -> None:
        self.assertEqual(
            self.api.normalize_urls("http://local-whatsapp-bridge:8765/"),
            ("http://local-whatsapp-bridge:8765", "ws://local-whatsapp-bridge:8765/api/ws"),
        )
        self.assertEqual(
            self.api.normalize_urls("https://bridge.example.com/api/ws"),
            ("https://bridge.example.com", "wss://bridge.example.com/api/ws"),
        )

        class _FakeSession:
            pass

        c_work = self.api.WhatsAppStudioClient(_FakeSession(), "http://127.0.0.1:8765", "secret-key-123456", account_id="work")
        self.assertEqual(c_work.build_headers()["X-Account-ID"], "work")
        self.assertEqual(c_work.build_headers()["X-API-Key"], "secret-key-123456")
        self.assertTrue(c_work.ws_url.endswith("/api/ws?account_id=work"))

    def test_auth_error_and_send_routing(self) -> None:
        class _FakeResp:
            def __init__(self, status: int, body: dict):
                self.status = status
                self._body = body

            async def __aenter__(self):
                return self

            async def __aexit__(self, *args):
                return False

            async def json(self, content_type=None):
                return self._body

            async def text(self):
                return json.dumps(self._body)

        class _FakeSession:
            def __init__(self, status: int, body: dict):
                self.status = status
                self.body = body
                self.calls = []

            def request(self, method, url, **kwargs):
                self.calls.append((method, url, kwargs))
                return _FakeResp(self.status, self.body)

        client_unauth = self.api.WhatsAppStudioClient(_FakeSession(401, {"ok": False}), "http://127.0.0.1:8765", "secret")
        with self.assertRaises(self.api.BridgeAuthError):
            asyncio.run(client_unauth.async_get_status())

        sess_ok = _FakeSession(200, {"ok": True, "message_id": "MSG1"})
        client_ok = self.api.WhatsAppStudioClient(sess_ok, "http://127.0.0.1:8765")
        asyncio.run(client_ok.async_send_message({"recipient": "15550199999", "message": "hi"}))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/ha-send"))

        asyncio.run(client_ok.async_send_message({"recipient": "15550199999", "media_path": "/media/a.jpg"}))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/send"))

        asyncio.run(client_ok.async_logout())
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/logout"))

        asyncio.run(client_ok.async_get_logs())
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/logs"))

        asyncio.run(client_ok.async_send_presence({"recipient": "15550199999", "state": "recording"}))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/presence"))

        asyncio.run(client_ok.async_get_chats(50))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/chats"))

        asyncio.run(client_ok.async_get_chat_messages("15550199999@s.whatsapp.net"))
        self.assertIn("/api/chats/15550199999%40s.whatsapp.net/messages", sess_ok.calls[-1][1])

        asyncio.run(client_ok.async_mark_chat_read("15550199999@s.whatsapp.net"))
        self.assertIn("/api/chats/15550199999%40s.whatsapp.net/read", sess_ok.calls[-1][1])

    def test_assist_whitelist_and_prompt_extraction(self) -> None:
        allowed = self.assist.parse_allowed_numbers("+1 555-019-9999, 59899000111@s.whatsapp.net")
        self.assertEqual(allowed, ["15550199999", "59899000111"])
        self.assertTrue(self.assist.is_sender_authorized("15550199999", allowed))
        self.assertFalse(self.assist.is_sender_authorized("59899888777", allowed))
        self.assertFalse(self.assist.is_sender_authorized("15550199999", []))

        # In groups, prefix is strictly required
        self.assertIsNone(self.assist.extract_assist_prompt("turn on kitchen light", "!ha", is_group=True))
        self.assertEqual(self.assist.extract_assist_prompt("!ha: turn on kitchen light", "!ha", is_group=True), "turn on kitchen light")
        # In DMs, works with or without prefix
        self.assertEqual(self.assist.extract_assist_prompt("turn on kitchen light", "!ha", is_group=False), "turn on kitchen light")
        self.assertEqual(self.assist.extract_assist_prompt("!ha status?", "!ha", is_group=False), "status?")

    def test_parse_recipient_targets(self) -> None:
        self.assertEqual(self.services.parse_recipient_targets("15550199999"), ["15550199999"])
        self.assertEqual(
            self.services.parse_recipient_targets("15550199999, 15550198888, 15550199999"),
            ["15550199999", "15550198888"],
        )
        self.assertEqual(
            self.services.parse_recipient_targets([" 15550199999 ", "", "1203630001@g.us"]),
            ["15550199999", "1203630001@g.us"],
        )
        self.assertEqual(self.services.parse_recipient_targets(None), [])

    def test_admin_tools_commands_and_duration(self) -> None:
        self.assertEqual(self.admin_tools.format_duration(45), "45s")
        self.assertEqual(self.admin_tools.format_duration(192), "3m 12s")
        self.assertEqual(self.admin_tools.format_duration(3665), "1h 01m 05s")

        self.assertEqual(self.admin_tools.parse_admin_command(" !WA-Status "), "!wa-status")
        self.assertIsNone(self.admin_tools.parse_admin_command("hello world"))

        sent_replies = []

        class _FakeClient:
            account_id = "default"

            async def async_send_message(self, payload):
                sent_replies.append(payload)
                return {"ok": True}

        class _FakeEntry:
            title = "Studio Test"
            data = {}
            options = {
                "admin_numbers": "15550199999",
                "admin_commands_enabled": True,
                "admin_alerts_enabled": True,
                "assist_enabled": False,
            }

        class _FakeCoord:
            entry = _FakeEntry()
            client = _FakeClient()
            ws_connected = True
            status = {
                "version": "2.1.0",
                "state": "connected",
                "connected": True,
                "uptime_sec": 120,
                "messages_sent": 4,
                "messages_received": 9,
                "messages_failed": 0,
            }

        tools = self.admin_tools.WhatsAppAdminTools(None, _FakeCoord())

        # Unauthorized sender must be rejected
        self.assertFalse(
            asyncio.run(
                tools.async_handle_message(
                    {"sender": "15550190000", "from": "15550190000@s.whatsapp.net", "body": "!wa-status"}
                )
            )
        )
        # Own message must be ignored
        self.assertFalse(
            asyncio.run(
                tools.async_handle_message(
                    {"sender": "15550199999", "from_me": True, "body": "!wa-status"}
                )
            )
        )
        # Authorized admin executes !wa-status
        handled = asyncio.run(
            tools.async_handle_message(
                {
                    "sender": "15550199999",
                    "from": "15550199999@s.whatsapp.net",
                    "message_id": "MSG_ADMIN_1",
                    "body": "!wa-status",
                }
            )
        )
        self.assertTrue(handled)
        self.assertEqual(len(sent_replies), 1)
        self.assertIn("v2.1.0", sent_replies[0]["message"])
        self.assertEqual(sent_replies[0]["reply_to"], "MSG_ADMIN_1")


if __name__ == "__main__":
    unittest.main()
