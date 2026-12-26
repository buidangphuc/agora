"""ci.py builds the services that bring a Dockerfile of their own, and the web apps with every address they need."""
import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import agora_env as ae  # noqa: E402
import ci  # noqa: E402

COMMIT = "0123456789abcdef"
BOTH = ["dev", "staging"]
ADDRESSES = {
    "buyer": {"NEXT_PUBLIC_APP_ENV", "NEXT_PUBLIC_GATEWAY_URL", "NEXT_PUBLIC_MEDIA_BASE_URL", "NEXT_PUBLIC_SELLER_APP_URL", "NEXT_PUBLIC_SITE_URL"},
    "seller": {"NEXT_PUBLIC_GATEWAY_URL", "NEXT_PUBLIC_MEDIA_BASE_URL", "NEXT_PUBLIC_BUYER_APP_URL"},
}


def built(monkeypatch, targets):
    seen, pushed = [], []
    monkeypatch.setattr(ae, "gen_stubs", lambda root, path: None)
    monkeypatch.setattr(ae, "push_image", lambda ref, repo: pushed.append(repo) or f"sha-{ref}")
    monkeypatch.setattr(ae, "run", lambda cmd, **kw: seen.append([str(c) for c in cmd]))
    tags = ci.build(ROOT, targets, COMMIT, {})
    (script,) = [c[-1] for c in seen if c[0].endswith("buildlock.sh")]
    return tags, script.split(" && "), pushed


def test_a_python_service_is_built_as_compose_builds_it(monkeypatch):
    tags, commands, pushed = built(monkeypatch, {"ai": BOTH})
    assert commands == [
        "docker build -q --provenance=false --build-arg SOURCE_DATE_EPOCH=0 -t agora-ai:0123456789ab -f contexts/ai/ai/Dockerfile "
        "--build-context contract=contracts --build-arg 'UV_EXTRAS=ai kafka otel' contexts/ai/ai"]
    assert tags == {"ai": {env: dict.fromkeys(("tag", "migrateTag"), "sha-agora-ai:0123456789ab") for env in BOTH}}
    assert pushed == ["dev/agora-ai", "staging/agora-ai"]


def test_a_go_service_with_a_dockerfile_of_its_own_uses_it(monkeypatch):
    _, commands, pushed = built(monkeypatch, {"analytics": BOTH, "audit": BOTH})
    assert commands[0].endswith("-t agora-analytics:0123456789ab -f contexts/analytics/analytics/Dockerfile .")
    assert "-f infra/docker/go.Dockerfile --build-arg UNIT=contexts/audit/audit ." in commands[1]
    assert len(commands) == 3
    assert "dev/agora-analytics-migrations" not in pushed and "dev/agora-audit-migrations" in pushed


@pytest.mark.parametrize("code", [0, 1])
def test_the_gate_tests_a_python_service(monkeypatch, tmp_path, code):
    units, seen = ae.unit_map(ROOT), []
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    monkeypatch.setattr(subprocess, "call", lambda cmd, cwd=None, env=None: seen.append((cmd, env["UNITS"])) or code)
    if code:
        with pytest.raises(SystemExit, match="tests failed: ai analytics"):
            ci.test_units(tmp_path, ["ai", "analytics"])
    else:
        ci.test_units(tmp_path, ["ai", "analytics"])
    assert seen == [(["tools/asdlc/ci_local.sh", "go", "python"], "ai analytics")]


@pytest.mark.parametrize("file,services", [
    ("contexts/ai/ai/uv.lock", {"ai"}),
    ("contexts/ai/ai/Dockerfile", {"ai"}),
    ("contexts/analytics/analytics/Dockerfile", {"analytics"}),
    ("contracts/platform/ai/v1/ai.proto", {"ai", "analytics"}),
    ("packages/go/pkg/config/config.go", {"analytics"}),
    ("go.sum", {"analytics"}),
])
def test_an_input_of_an_image_builds_it_again(file, services):
    touched = {u.name for u in ae.unit_map(ROOT).affected([file])}
    assert touched & {"ai", "analytics"} == services


def settings(monkeypatch, tmp_path, app, given):
    units = ae.unit_map(ROOT)
    monkeypatch.setattr(ae, "unit_map", lambda src=None: units)
    for path, text in ((f"apps/{app}/Dockerfile", (ROOT / f"apps/{app}/Dockerfile").read_text()),
                       (f"infra/gitops/envs/dev/services/{app}.yaml", yaml.safe_dump({"build": given}))):
        (tmp_path / path).parent.mkdir(parents=True)
        (tmp_path / path).write_text(text)
    return lambda: ci.addresses_of(tmp_path, "dev", [app])


@pytest.mark.parametrize("app", sorted(ADDRESSES))
def test_a_web_app_needs_its_addresses_and_nothing_else(monkeypatch, tmp_path, app):
    given = dict.fromkeys(ADDRESSES[app], "https://x.localtest.me")
    assert settings(monkeypatch, tmp_path, app, given)() == {app: given}


@pytest.mark.parametrize("app,name", [(app, name) for app in sorted(ADDRESSES) for name in sorted(ADDRESSES[app])])
def test_a_missing_address_is_named(monkeypatch, tmp_path, app, name):
    given = dict.fromkeys(ADDRESSES[app] - {name}, "https://x.localtest.me")
    with pytest.raises(SystemExit, match=f"{app} needs {name} under build"):
        settings(monkeypatch, tmp_path, app, given)()


def test_an_optional_value_is_used_when_it_is_given(monkeypatch, tmp_path):
    given = {**dict.fromkeys(ADDRESSES["buyer"], "https://x.localtest.me"), "NEXT_PUBLIC_GTM_ID": "GTM-E2E0001", "NEXT_PUBLIC_LEGAL_TERMS_VERSION": "2027-01"}
    assert settings(monkeypatch, tmp_path, "buyer", given)() == {"buyer": given}


@pytest.mark.parametrize("dockerfile", ["contexts/ai/ai/Dockerfile", "contexts/analytics/analytics/Dockerfile", "apps/buyer/Dockerfile", "apps/seller/Dockerfile"])
def test_an_image_does_not_run_as_root(dockerfile):
    users = re.findall(r"(?m)^USER (\S+)", (ROOT / dockerfile).read_text().split("\nFROM ")[-1])
    assert users and users[-1].split(":")[0] not in ("root", "0")


def test_the_image_of_analytics_depends_only_on_its_code():
    assert "&& touch -t 197001010000 /out/bin/* /out/data\n" in (ROOT / "contexts/analytics/analytics/Dockerfile").read_text()


def test_what_a_test_run_leaves_behind_is_not_in_the_image_of_ai():
    ignored = (ROOT / "contexts/ai/ai/.dockerignore").read_text().splitlines()
    assert {"**/__pycache__/", "**/*.py[cod]", "app/transport/grpc/_pb/"} <= set(ignored)
