"""Validation and unit tests for custom_components/whatsapp_studio."""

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


def _load_api_module():
    """Import api.py cleanly with a lightweight aiohttp stub if aiohttp is absent."""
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

    spec = importlib.util.spec_from_file_location("wa_studio_api", COMP_DIR / "api.py")
    assert spec and spec.loader
    mod = importlib.util.module_from_spec(spec)
    sys.modules["wa_studio_api"] = mod
    spec.loader.exec_module(mod)
    return mod


class TestHACSManifestAndSchemas(unittest.TestCase):
    def test_python_syntax_all_files(self) -> None:
        py_files = sorted(COMP_DIR.glob("*.py"))
        self.assertGreaterEqual(len(py_files), 9)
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
        self.assertEqual(data["version"], "1.2.0")

    def test_translations_and_services_yaml(self) -> None:
        strings = json.loads((COMP_DIR / "strings.json").read_text(encoding="utf-8"))
        en = json.loads((COMP_DIR / "translations" / "en.json").read_text(encoding="utf-8"))
        es = json.loads((COMP_DIR / "translations" / "es.json").read_text(encoding="utf-8"))
        for doc in (strings, en, es):
            for section in ("config", "options", "entity", "device_automation", "issues"):
                self.assertIn(section, doc)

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


class TestClientAPI(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.api = _load_api_module()

    def test_normalize_urls(self) -> None:
        self.assertEqual(
            self.api.normalize_urls("http://local-whatsapp-bridge:8765/"),
            ("http://local-whatsapp-bridge:8765", "ws://local-whatsapp-bridge:8765/api/ws"),
        )
        self.assertEqual(
            self.api.normalize_urls("https://bridge.example.com/api/ws"),
            ("https://bridge.example.com", "wss://bridge.example.com/api/ws"),
        )
        self.assertEqual(
            self.api.normalize_urls("192.168.1.50:8765"),
            ("http://192.168.1.50:8765", "ws://192.168.1.50:8765/api/ws"),
        )

    def test_headers_and_auth_error(self) -> None:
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

        sess_unauth = _FakeSession(401, {"ok": False})
        client = self.api.WhatsAppStudioClient(sess_unauth, "http://127.0.0.1:8765", "secret-key-123456")
        self.assertEqual(client.build_headers()["X-API-Key"], "secret-key-123456")
        self.assertEqual(client.build_headers()["Authorization"], "Bearer secret-key-123456")

        with self.assertRaises(self.api.BridgeAuthError):
            asyncio.run(client.async_get_status())

        sess_ok = _FakeSession(200, {"ok": True, "message_id": "MSG1"})
        client_ok = self.api.WhatsAppStudioClient(sess_ok, "http://127.0.0.1:8765")
        asyncio.run(client_ok.async_send_message({"recipient": "15550199999", "message": "hi"}))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/ha-send"))

        asyncio.run(client_ok.async_send_message({"recipient": "15550199999", "media_path": "/media/a.jpg"}))
        self.assertTrue(sess_ok.calls[-1][1].endswith("/api/send"))


if __name__ == "__main__":
    unittest.main()
