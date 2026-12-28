"""Every way the harness registers a seller opens a shop for it (change shop-on-listings)."""

import base64
import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from types import SimpleNamespace

import pytest

from config import settings as cfg
from src.api.services import AuthService
from tests.e2e.step_definitions import sso_handoff_steps as sso
from tests.e2e.support import d2_support as d2
from tests.e2e.support import oic_order_support as oic
from tests.e2e.support import user_enforcement_support as ue


def _jwt(sub: str) -> str:
    payload = base64.urlsafe_b64encode(json.dumps({"sub": sub}).encode()).decode().rstrip("=")
    return f"h.{payload}.s"


class _Gateway(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):  # noqa: N802
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        method = self.path.rsplit("/", 1)[-1]
        status, answer = 200, {}
        if method == "Register" and body["phone"] in self.server.taken:
            status, answer = 409, {"code": "already_exists"}
        elif method in ("Register", "Login"):
            who = body.get("phone") or body.get("identifier")
            answer = {"result": {"token": _jwt(who)}}
        elif method == "CreateShop":
            self.server.shops.append((self.headers.get("Authorization"), body["name"]))
            answer = {"shop": {"shopId": "s1"}, "created": True}
        data = json.dumps(answer).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


@pytest.fixture
def gateway(monkeypatch):
    server = ThreadingHTTPServer(("127.0.0.1", 0), _Gateway)
    server.shops, server.taken = [], {"0900000999"}
    threading.Thread(target=server.serve_forever, daemon=True).start()
    monkeypatch.setenv("GATEWAY_URL", f"http://127.0.0.1:{server.server_port}")
    cfg.get_settings.cache_clear()
    yield server
    server.shutdown()
    server.server_close()
    cfg.get_settings.cache_clear()


def _world() -> SimpleNamespace:
    return SimpleNamespace(state=SimpleNamespace(extra={}))


ENTRIES = {
    "auth": lambda role, shop: AuthService().register("0900000001", "pw", role, shop=shop),
    "auth_again": lambda role, shop: AuthService().register("0900000999", "pw", role, shop=shop),
    "d2": lambda role, shop: d2.register(role, shop=shop),
    "oic": lambda role, shop: oic.register(oic.OicWorld(), "a", role, shop=shop),
    "enforcement": lambda role, shop: ue.register_user(role, shop=shop),
    "handoff": lambda role, shop: sso._new_session_owner(_world(), role, shop=shop),
    "handoff_named": lambda role, shop: sso._new_session_owner(
        _world(), role, "0900000002", shop=shop
    ),
}


@pytest.mark.parametrize("entry", ENTRIES)
def test_every_registered_seller_gets_a_shop(gateway, entry):
    ENTRIES[entry]("seller", True)
    assert len(gateway.shops) == 1, gateway.shops
    authorization, name = gateway.shops[0]
    assert authorization.startswith("bearer h.") and name, gateway.shops


@pytest.mark.parametrize("entry", ENTRIES)
@pytest.mark.parametrize("role, shop", [("buyer", True), ("seller", False)])
def test_a_buyer_and_a_seller_without_a_shop_get_none(gateway, entry, role, shop):
    ENTRIES[entry](role, shop)
    assert gateway.shops == []
