import re
import shutil
import subprocess
from pathlib import Path

import pytest

from test_check_dashboards import good_dashboards, output, run

DS_FILE = Path(__file__).resolve().parents[1] / "grafana" / "provisioning" / "datasources" / "datasources.yml"


def blocks():
    text = DS_FILE.read_text()
    parts = re.split(r"(?m)^  - name:\s*", text)[1:]
    out = {}
    for part in parts:
        name, _, rest = part.partition("\n")
        out[name.strip()] = rest
    return out


def field(block, key):
    m = re.search(rf"(?m)^\s+{re.escape(key)}:\s*(.+?)\s*$", block)
    return m.group(1).strip("'\"") if m else None


def test_prometheus_uid_is_pinned__scenario_datasource_health_check():
    assert field(blocks()["Prometheus"], "uid") == "prometheus"


def test_evaldb_datasource_is_provisioned_with_pinned_connection__scenario_datasource_health_check():
    block = blocks()["EvalDB"]
    assert field(block, "type") == "postgres"
    assert field(block, "uid") == "eval-db"
    assert field(block, "url") == "postgres:5432"
    assert field(block, "user") == "eval_ro"
    assert field(block, "database") == "eval_db"


def test_evaldb_password_comes_from_env_not_repository__scenario_password_not_in_repo():
    block = blocks()["EvalDB"]
    assert field(block, "password") == "$__env{GRAFANA_EVAL_DB_PASSWORD}"
    assert re.search(r"(?ms)^\s+secureJsonData:\s*\n\s+password:", block)


def test_loki_datasource_is_provisioned():
    block = blocks()["Loki"]
    assert field(block, "type") == "loki"
    assert field(block, "uid") == "loki"
    assert field(block, "url") == "http://loki:3100"


def test_no_literal_password_anywhere_in_file__scenario_password_not_in_repo():
    for m in re.finditer(r"(?mi)^\s*\w*password\w*:\s*(.+?)\s*$", DS_FILE.read_text()):
        assert m.group(1) == "$__env{GRAFANA_EVAL_DB_PASSWORD}"


def test_evaldb_limits_are_set__scenario_datasource_limits():
    block = blocks()["EvalDB"]
    assert field(block, "timeout") == "10"
    assert field(block, "maxOpenConns") == "5"


def test_existing_datasources_are_kept__scenario_datasource_health_check():
    assert {"Prometheus", "Jaeger"} <= set(blocks())


def test_real_datasources_file_passes_gate__scenario_datasource_limits(tmp_path):
    import json

    dash = tmp_path / "llm-eval"
    dash.mkdir()
    for uid, body in good_dashboards().items():
        (dash / f"{uid}.json").write_text(json.dumps(body))
    shutil.copy(DS_FILE, tmp_path / "datasources.yml")
    result = run(tmp_path)
    assert result.returncode == 0, output(result)
