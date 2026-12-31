"""What the harness needs to know of an environment: certificate, cookie names, windows, model."""

import http.server
import ssl
import subprocess
import threading
from types import SimpleNamespace

import httpx
import pytest

from config import settings as cfg
from src.api.services.base_service import BaseService
from tests.e2e.flows.auth_flow import host_cookie, session_cookies, sign_in_shipping_app
from tests.e2e.flows.recommendation_flow import model_is_served
from tests.e2e.step_definitions.referral_reward_steps import when_return
from tests.e2e.support.plp_support import require_return_wait
from tests.e2e.support.xu_support import earn


class _Gateway(http.server.BaseHTTPRequestHandler):
    def do_POST(self):  # noqa: N802
        self.send_response(200)
        self.send_header("Content-Length", "2")
        self.end_headers()
        self.wfile.write(b"{}")

    def log_message(self, *args):
        pass


@pytest.fixture
def https_gateway(tmp_path, monkeypatch):
    cert, key = tmp_path / "ca.pem", tmp_path / "key.pem"
    subprocess.run(
        ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=localhost",
         "-addext", "subjectAltName=DNS:localhost", "-keyout", str(key), "-out", str(cert)],
        check=True, capture_output=True,
    )  # fmt: skip
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    server = http.server.HTTPServer(("127.0.0.1", 0), _Gateway)
    server.socket = context.wrap_socket(server.socket, server_side=True)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    monkeypatch.setenv("GATEWAY_URL", f"https://localhost:{server.server_port}")
    monkeypatch.delenv("SSL_CERT_FILE", raising=False)
    cfg.get_settings.cache_clear()
    yield cert
    server.shutdown()
    cfg.get_settings.cache_clear()


def test_a_self_signed_gateway_is_refused_without_its_certificate(https_gateway):
    with pytest.raises(httpx.ConnectError, match="CERTIFICATE_VERIFY_FAILED"):
        BaseService().post("/x")


def test_ssl_cert_file_makes_the_gateway_trusted(https_gateway, monkeypatch):
    monkeypatch.setenv("SSL_CERT_FILE", str(https_gateway))
    assert BaseService().post("/x") == {}
    assert httpx.post(f"{cfg.get_settings().gateway_url}/x").status_code == 200


def test_the_cookie_name_follows_the_scheme_of_the_app():
    assert host_cookie("https://admin.dev.example", "admin_session") == "__Host-admin_session"
    assert host_cookie("http://localhost:3002", "admin_session") == "admin_session"
    apps = SimpleNamespace(
        base_url="https://buyer.example", seller_base_url="https://seller.example"
    )
    assert [c["name"] for c in session_cookies(apps, "t")] == ["session", "__Host-seller_session"]


@pytest.mark.parametrize(
    ("url", "name"),
    [
        ("https://shipping.dev.example", "__Host-shipping_session"),
        ("http://localhost:3004", "shipping_session"),
    ],
)
def test_the_shipping_app_gets_its_own_session_cookie(url, name):
    added = []
    world = SimpleNamespace(
        settings=SimpleNamespace(shipping_base_url=url),
        context=SimpleNamespace(add_cookies=added.extend),
    )
    sign_in_shipping_app(world, "t")
    assert added == [{"name": name, "value": "t", "url": url}]


def test_a_window_is_read_as_the_go_duration_of_the_service(monkeypatch):
    monkeypatch.setenv("RETURN_WINDOW", "1m30s")
    assert cfg._go_duration_s("RETURN_WINDOW", "20s") == 90.0
    monkeypatch.setenv("RETURN_WINDOW", "90")
    with pytest.raises(ValueError, match="RETURN_WINDOW"):
        cfg._go_duration_s("RETURN_WINDOW", "20s")


def test_a_run_that_does_not_say_if_a_model_is_served_is_refused_by_name(monkeypatch):
    monkeypatch.delenv("RECOMMENDATIONS_TRAINED", raising=False)
    cfg.get_settings.cache_clear()
    with pytest.raises(AssertionError, match="RECOMMENDATIONS_TRAINED"):
        model_is_served()
    monkeypatch.setenv("RECOMMENDATIONS_TRAINED", "false")
    cfg.get_settings.cache_clear()
    assert model_is_served() is False
    cfg.get_settings.cache_clear()


def test_a_long_window_is_refused_by_name(monkeypatch):
    monkeypatch.delenv("RETURN_WINDOW", raising=False)
    cfg.get_settings.cache_clear()
    with pytest.raises(AssertionError, match="RETURN_WINDOW"):
        require_return_wait()
    with pytest.raises(AssertionError, match="RETURN_WINDOW"):
        earn(None, None, 10_000)
    with pytest.raises(AssertionError, match="RETURN_WINDOW"):
        when_return(None, "bob", "bob")
    cfg.get_settings.cache_clear()
