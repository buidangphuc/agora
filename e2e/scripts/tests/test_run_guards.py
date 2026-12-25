import types

import pytest

from src.api.services.auth_service import AuthService
from src.api.services.base_service import GatewayError
from tests import conftest


def _config(collect_only=False):
    return types.SimpleNamespace(option=types.SimpleNamespace(collectonly=collect_only))


def test_a_run_that_names_no_env_stops_before_the_first_scenario(monkeypatch):
    monkeypatch.delenv("AGORA_ENV", raising=False)
    with pytest.raises(pytest.UsageError, match="agora_env.py e2e"):
        conftest.pytest_configure(_config())


def test_a_run_with_an_env_or_without_scenarios_is_allowed(monkeypatch):
    monkeypatch.setenv("AGORA_ENV", "feat")
    conftest.pytest_configure(_config())
    monkeypatch.delenv("AGORA_ENV")
    conftest.pytest_configure(_config(collect_only=True))


def _auth(monkeypatch, error):
    auth = AuthService()
    logins = []

    def post(endpoint, payload=None):
        raise error

    monkeypatch.setattr(auth, "post", post)
    monkeypatch.setattr(auth, "login", lambda u, p: logins.append(u) or "token")
    return auth, logins


def test_register_logs_in_when_the_account_exists(monkeypatch):
    auth, logins = _auth(monkeypatch, GatewayError("/Register", 409, '{"code":"already_exists"}'))
    assert auth.register("u1", "pw") == "token"
    assert logins == ["u1"]


def test_register_reports_a_timeout_as_a_timeout(monkeypatch):
    auth, logins = _auth(
        monkeypatch, GatewayError("/Register", 504, '{"code":"deadline_exceeded"}')
    )
    with pytest.raises(GatewayError, match="504"):
        auth.register("u1", "pw")
    assert logins == []
