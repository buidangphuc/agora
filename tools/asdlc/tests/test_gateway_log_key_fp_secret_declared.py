"""Task 1.6 of gateway-principal-log-fingerprint: GW-FP-12a, GW-FP-12b, GW-FP-12c."""

from __future__ import annotations

import re
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parents[3]
KEY = "LOG_KEY_FP_SECRET"
COMPOSE = ROOT / "infra/compose/services.yaml"
ENV_EXAMPLE = ROOT / "edge/gateway" / ".env.example"
README = ROOT / "edge/gateway" / "README.md"
SETTINGS = ROOT / "infra/gitops" / "services" / "gateway.yaml"


def _compose_gateway_env() -> dict:
    env = yaml.safe_load(COMPOSE.read_text())["services"]["gateway"]["environment"]
    if isinstance(env, dict):
        return {k: "" if v is None else str(v) for k, v in env.items()}
    out = {}
    for item in env:
        k, _, v = item.partition("=")
        out[k] = v
    return out


def _example_env() -> dict:
    out = {}
    for line in ENV_EXAMPLE.read_text().splitlines():
        line = line.strip()
        if line and not line.startswith("#") and "=" in line:
            k, _, v = line.partition("=")
            out[k.strip()] = v.strip().strip("\"'")
    return out


def test_GW_FP_12a_compose_declares_key_with_non_empty_local_value():
    assert _compose_gateway_env().get(KEY, "").strip() != ""


def test_GW_FP_12a_env_example_declares_key_with_non_empty_local_value():
    assert _example_env().get(KEY, "").strip() != ""


def test_GW_FP_12b_readme_env_table_has_key_row():
    rows = [ln for ln in README.read_text().splitlines() if ln.lstrip().startswith("|") and f"`{KEY}`" in ln]
    assert rows


def test_GW_FP_12c_gitops_names_the_key_of_the_gateway_secret():
    secrets = yaml.safe_load(SETTINGS.read_text())["secrets"]
    assert secrets["enabled"] is True
    assert KEY in secrets["keys"]


def test_GW_FP_12c_no_literal_secret_in_gitops_gateway_files():
    values = [SETTINGS, *sorted((ROOT / "infra/gitops/envs").rglob("*.yaml"))]
    assert len(values) > 3
    for path in values:
        assert not re.search(rf"{KEY}[\"']?\s*[:=]", path.read_text()), f"{path.name}: literal {KEY}"
