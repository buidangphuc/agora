"""The harness against https hosts: the certificate of the cluster, the cookie names, the windows."""

import http.server
import ssl
import subprocess
import threading
from types import SimpleNamespace

import httpx
import pytest

from config import settings as cfg
from src.api.services.base_service import BaseService
from tests.e2e.flows.auth_flow import host_cookie, session_cookies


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


def test_a_window_is_read_as_the_go_duration_of_the_service(monkeypatch):
    monkeypatch.setenv("RETURN_WINDOW", "1m30s")
    assert cfg._go_duration_s("RETURN_WINDOW", "20s") == 90.0
    monkeypatch.setenv("RETURN_WINDOW", "90")
    with pytest.raises(ValueError, match="RETURN_WINDOW"):
        cfg._go_duration_s("RETURN_WINDOW", "20s")
