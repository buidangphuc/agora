import shutil
import subprocess
from fnmatch import fnmatch
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
RULES = ROOT / "infra/observability/prometheus/rules/alerts.yml"
CLUSTER_RULES = ROOT / "infra/gitops/platform/monitoring/alerts.yaml"
SETTINGS = ("OTEL_ENABLED", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_METRIC_EXPORT_INTERVAL")
OUTBOX_LEAVES = {"promotion"}


def compose(name):
    return yaml.safe_load((ROOT / "infra/compose" / name).read_text())["services"]


def environment(service):
    env = service.get("environment") or {}
    if isinstance(env, list):
        env = dict(item.partition("=")[::2] for item in env)
    return {k: str(v) for k, v in env.items()}


def outbox_units():
    return {
        path.relative_to(ROOT).parts[2]
        for path in (ROOT / "contexts").rglob("*.go")
        if not path.name.endswith("_test.go") and "outbox.NewStore(" in path.read_text()
    }


def missing_settings(services, units):
    wanted = {k: environment(services["gateway"])[k] for k in SETTINGS}
    return {
        f"{unit}: {key}"
        for unit in units
        for key, value in wanted.items()
        if environment(services[unit]).get(key) != value
    }


def test_every_unit_with_an_outbox_exports_telemetry():
    units = outbox_units() - OUTBOX_LEAVES
    assert {"identity", "listing", "order"} <= units
    services = compose("services.yaml")
    assert environment(services["gateway"])["OTEL_ENABLED"] == "${OTEL_ENABLED:-false}"
    assert missing_settings(services, units) == set()


def test_a_missing_setting_names_the_unit():
    gateway = {"environment": [f"{key}=x" for key in SETTINGS]}
    services = {"gateway": gateway, "good": gateway, "bad": {"environment": {"OTEL_ENABLED": "x"}}}
    assert missing_settings(services, {"good", "bad"}) == {f"bad: {key}" for key in SETTINGS[1:]}


def test_the_compose_prometheus_loads_the_rules():
    volumes = [v.split(":") for v in compose("infra.yaml")["prometheus"]["volumes"]]
    mounts = {(ROOT / "infra/compose" / v[0]).resolve(): v[1:] for v in volumes if v[0].startswith(".")}
    target, mode = mounts[RULES.parent]
    assert mode == "ro"
    config = yaml.safe_load((ROOT / "infra/observability/prometheus/prometheus.yml").read_text())
    assert any(fnmatch(f"{target}/{RULES.name}", pattern) for pattern in config["rule_files"])


def test_the_cluster_copy_equals_the_rule_file():
    assert yaml.safe_load(CLUSTER_RULES.read_text())["data"]["alerts.yml"] == RULES.read_text()


def promtool(*args, cwd):
    if shutil.which("promtool") is None:
        pytest.fail("promtool is not installed")
    run = subprocess.run(["promtool", *args], cwd=cwd, capture_output=True, text=True, timeout=60)
    assert run.returncode == 0 and "WARNING" not in run.stderr, run.stdout + run.stderr


def check_alerts(tmp_path, series, expected):
    case = {
        "rule_files": [str(RULES)],
        "evaluation_interval": "1m",
        "tests": [
            {
                "interval": "1m",
                "input_series": [{"series": s, "values": f"{v}x20"} for s, v in series.items()],
                "alert_rule_test": [
                    {"eval_time": at, "alertname": "OutboxRowsParked", "exp_alerts": alerts}
                    for at, alerts in expected.items()
                ],
            }
        ],
    }
    (tmp_path / "case.yml").write_text(yaml.safe_dump(case))
    promtool("test", "rules", "case.yml", cwd=tmp_path)


def rows(service, state, instance="collector-1"):
    return f'marketplace_outbox_rows{{exported_job="{service}",state="{state}",instance="{instance}"}}'


def test_the_rules_are_valid(tmp_path):
    promtool("check", "rules", str(RULES), cwd=tmp_path)


def test_a_parked_row_fires_one_alert_after_five_minutes(tmp_path):
    alert = {
        "exp_labels": {"severity": "warning", "service": "listing", "exported_job": "listing"},
        "exp_annotations": {
            "summary": "listing has 1 parked outbox row(s); later events of the same items wait",
            "runbook": "docs/runbooks/alerts.md",
        },
    }
    series = {
        rows("listing", "parked"): 1,
        rows("listing", "parked", "collector-2"): 1,
        rows("order", "parked"): 0,
    }
    check_alerts(tmp_path, series, {"4m": [], "5m": [alert]})


def test_no_alert_without_a_parked_row(tmp_path):
    series = {rows("listing", "parked"): 0, rows("listing", "pending"): 7, rows("listing", "backing_off"): 2}
    check_alerts(tmp_path, series, {"15m": []})
