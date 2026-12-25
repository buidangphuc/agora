import re
from pathlib import Path

import yaml

OBS = Path(__file__).resolve().parents[1]
ROOT = OBS.parents[1]
ALLOY = OBS / "alloy" / "config.alloy"
LOKI = OBS / "loki" / "loki.yaml"


def service(name):
    return yaml.safe_load((ROOT / "infra/compose/infra.yaml").read_text())["services"][name]


def test_the_log_store_is_reached_through_grafana_only():
    for name in ("loki", "alloy"):
        assert "ports" not in service(name)


def test_the_collector_reads_its_own_compose_project_only():
    alloy, text = service("alloy"), ALLOY.read_text()
    assert alloy["environment"]["COMPOSE_PROJECT"] == "${COMPOSE_PROJECT_NAME}"
    assert '"com.docker.compose.project=" + sys.env("COMPOSE_PROJECT")' in text
    assert "/var/run/docker.sock:/var/run/docker.sock:ro" in alloy["volumes"]
    assert alloy["user"].split(":")[0] not in ("0", "root")
    assert re.search(r'regex\s*=\s*"loki\|alloy"\s*\n\s*action\s*=\s*"drop"', text)


def test_the_size_and_the_age_of_the_logs_are_limited():
    loki = yaml.safe_load(LOKI.read_text())
    limits = loki["limits_config"]
    assert limits["retention_period"] == "24h"
    assert loki["compactor"]["retention_enabled"] is True
    assert (limits["max_line_size"], limits["max_line_size_truncate"]) == ("16KB", True)
    limit = re.search(r"stage\.limit \{(.*?)\}", ALLOY.read_text(), re.S).group(1)
    assert dict(re.findall(r"(\w+)\s*=\s*(\S+)", limit)) == {
        "rate": "200",
        "burst": "20000",
        "drop": "true",
        "by_label_name": '"service"',
    }


def test_the_service_is_the_only_label():
    text = ALLOY.read_text()
    assert re.findall(r'target_label\s*=\s*"(\w+)"', text) == ["service"]
    assert "stage.labels" not in text
    assert yaml.safe_load(LOKI.read_text())["limits_config"]["discover_service_name"] == []
