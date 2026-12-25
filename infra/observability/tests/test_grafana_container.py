import json
import subprocess
import urllib.error
import urllib.request
import uuid
from base64 import b64encode
from pathlib import Path

import pytest
from test_dashboard_queries import docker
from test_grafana_compose_env import grafana_env

PROVISIONING = Path(__file__).resolve().parents[1] / "grafana" / "provisioning"


class Grafana:
    def __init__(self, base, login):
        self.base = base
        self.login = login

    def request(self, path, body=None, *, admin=False):
        headers = {"Content-Type": "application/json"}
        if admin:
            headers["Authorization"] = "Basic " + b64encode(self.login.encode()).decode()
        data = None if body is None else json.dumps(body).encode()
        call = urllib.request.Request(self.base + path, data=data, headers=headers)
        try:
            with urllib.request.urlopen(call, timeout=30) as response:
                return response.status, response.read().decode()
        except urllib.error.HTTPError as error:
            return error.code, error.read().decode()


@pytest.fixture(scope="module")
def grafana():
    env, service = grafana_env(drop=("GRAFANA_EVAL_DB_PASSWORD", "EVAL_RO_PASSWORD"))
    name = f"gfc-{uuid.uuid4().hex[:8]}"
    variables = [arg for key, value in env.items() for arg in ("-e", f"{key}={value}")]
    mount = f"{PROVISIONING}:/etc/grafana/provisioning:ro"
    login = f"{env['GF_SECURITY_ADMIN_USER']}:{env['GF_SECURITY_ADMIN_PASSWORD']}"
    try:
        docker("run", "-d", "--name", name, "-p", "127.0.0.1::3000", *variables, "-v", mount, service["image"])
        base = "http://" + docker("port", name, "3000/tcp").stdout.splitlines()[0]
        ready = subprocess.run(
            ["curl", "-fsS", "--retry", "90", "--retry-delay", "1", "--retry-all-errors", "-u", login]
            + ["-o", "/dev/null", f"{base}/api/dashboards/uid/ab-arms"],
            capture_output=True,
            text=True,
            check=False,
        )
        assert ready.returncode == 0, docker("logs", name, check=False).stdout[-2000:]
        yield Grafana(base, login)
    finally:
        docker("rm", "-fv", name, check=False)


def test_grafana_is_healthy_without_eval_db(grafana):
    status, body = grafana.request("/api/health")
    assert status == 200, body
    assert json.loads(body)["database"] == "ok"
    status, body = grafana.request("/api/datasources/uid/eval-db/health", admin=True)
    assert status != 200, body


def test_inline_guard_loads_without_eval_db(grafana):
    status, body = grafana.request("/api/dashboards/uid/inline-guard", admin=True)
    assert status == 200, body
    assert json.loads(body)["dashboard"]["uid"] == "inline-guard"


def test_a_provisioned_dashboard_cannot_be_saved(grafana):
    _, body = grafana.request("/api/dashboards/uid/inline-guard", admin=True)
    dashboard = {**json.loads(body)["dashboard"], "title": "changed in the UI"}
    status, body = grafana.request("/api/dashboards/db", {"dashboard": dashboard, "overwrite": True}, admin=True)
    assert status == 400, body
    assert "provisioned" in body.lower()
    _, body = grafana.request("/api/dashboards/uid/inline-guard", admin=True)
    assert json.loads(body)["dashboard"]["title"] != "changed in the UI"


def test_anonymous_requests_and_sign_up_are_refused(grafana):
    status, body = grafana.request("/api/search")
    assert status == 401, body
    query = {
        "refId": "A",
        "datasource": {"uid": "eval-db", "type": "postgres"},
        "rawSql": "SELECT * FROM eval_dash.labeler_reliability",
        "format": "table",
    }
    status, body = grafana.request("/api/ds/query", {"queries": [query], "from": "now-6h", "to": "now"})
    assert status == 401, body
    email = f"{uuid.uuid4().hex[:8]}@example.test"
    person = {"email": email, "name": "x", "username": email, "password": uuid.uuid4().hex}
    status, body = grafana.request("/api/user/signup", person)
    assert status in (401, 403), body
    status, body = grafana.request(f"/api/users/lookup?loginOrEmail={email}", admin=True)
    assert status == 404, body
