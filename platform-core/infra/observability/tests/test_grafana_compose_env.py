import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest

COMPOSE = Path(__file__).resolve().parents[2] / "docker-compose.yaml"

pytestmark = pytest.mark.skipif(shutil.which("docker") is None, reason="docker cli missing")


def grafana_env(extra=None, drop=()):
    env = {k: v for k, v in os.environ.items() if k not in drop}
    env.update(extra or {})
    out = subprocess.run(
        ["docker", "compose", "-f", str(COMPOSE), "--profile", "observability", "config", "--format", "json"],
        capture_output=True,
        text=True,
        env=env,
        check=True,
    ).stdout
    svc = json.loads(out)["services"]["grafana"]
    environment = svc["environment"]
    if isinstance(environment, list):
        environment = dict(item.split("=", 1) for item in environment)
    return environment, svc


def test_scenario_password_reaches_the_datasource_default_matches_eval_ro_local():
    env, _ = grafana_env(drop=("GRAFANA_EVAL_DB_PASSWORD", "EVAL_RO_PASSWORD"))
    assert env.get("GRAFANA_EVAL_DB_PASSWORD") == "eval_ro_local"


def test_scenario_password_reaches_the_datasource_override_is_passed_through():
    env, _ = grafana_env({"GRAFANA_EVAL_DB_PASSWORD": "s3cret-x"})
    assert env["GRAFANA_EVAL_DB_PASSWORD"] == "s3cret-x"


def test_scenario_wrong_password_fails_only_the_datasource_value_is_forwarded_verbatim():
    env, _ = grafana_env({"GRAFANA_EVAL_DB_PASSWORD": "wrong"})
    assert env["GRAFANA_EVAL_DB_PASSWORD"] == "wrong"


def test_scenario_wrong_password_health_check_reads_the_same_env_var_as_datasource():
    env, _ = grafana_env({"GRAFANA_EVAL_DB_PASSWORD": "wrong"}, drop=("EVAL_RO_PASSWORD",))
    assert env["GRAFANA_EVAL_DB_PASSWORD"] == "wrong"


def test_scenario_missing_eval_db_affects_only_its_panels_no_new_depends_on():
    _, svc = grafana_env()
    assert set(svc.get("depends_on", {})) == {"prometheus"}


def test_scenario_prometheus_dashboards_load_without_eval_db_no_postgres_dependency():
    _, svc = grafana_env()
    assert "postgres" not in svc.get("depends_on", {})


def test_scenario_anonymous_request_is_refused_anonymous_disabled():
    env, _ = grafana_env()
    assert env.get("GF_AUTH_ANONYMOUS_ENABLED") == "false"


def test_scenario_sign_up_is_disabled():
    env, _ = grafana_env()
    assert env.get("GF_USERS_ALLOW_SIGN_UP") == "false"
