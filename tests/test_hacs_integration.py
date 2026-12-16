"""Validation and unit tests for custom_components/whatsapp_studio and Blueprints."""

from __future__ import annotations

import asyncio
import importlib.util
import json
from pathlib import Path
import py_compile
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
        self.assertEqual(data["version"], "2.0.0")

    def test_translations_and_services_yaml(self) -> None:
        strings = json.loads((COMP_DIR / "strings.json").read_text(encoding="utf-8"))
        en = json.loads((COMP_DIR / "translations" / "en.json").read_text(encoding="utf-8"))
        es = json.loads((COMP_DIR / "translations" / "es.json").read_text(encoding="utf-8"))
        for doc in (strings, en, es):
            for section in ("config", "options", "entity", "device_automation", "issues"):
                self.assertIn(section, doc)
            self.assertIn("account_id", doc["config"]["step"]["user"]["data"])
            self.assertIn("assist_settings", doc["options"]["step"])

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
        cls.api = _load_module("wa_studio_api", COMP_DIR / "api.py")
        cls.assist = _load_module("wa_studio_assist", COMP_DIR / "assist_bridge.py")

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


if __name__ == "__main__":
    unittest.main()
