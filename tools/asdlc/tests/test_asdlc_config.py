import copy
import sys
from pathlib import Path

import pytest
import yaml

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import asdlc_config as c  # noqa: E402


@pytest.fixture
def raw():
    return yaml.safe_load(c.DEFAULT_PATH.read_text(encoding="utf-8"))


def test_real_file_is_valid(raw):
    assert c.validate(raw) == []


def test_load_merges_active_profile():
    cfg = c.load()
    assert cfg["profile"] == "solo" and "profiles" not in cfg
    assert cfg["wip_limit"] >= 1
    assert c.load("team")["profile"] == "team"


def test_unknown_profile_rejected():
    with pytest.raises(ValueError):
        c.load("nope")


def test_resolved_config_has_only_the_keys_that_tools_and_skills_read():
    assert set(c.load()) == {"profile", "escalation", "routing", "risk_paths", "wip_limit", "approvals", "reviewers"}


@pytest.mark.parametrize("val", [0, 1.5, "3", True])
def test_bad_max_rounds(raw, val):
    raw["escalation"]["max_rounds"] = val
    assert any("escalation.max_rounds" in e for e in c.validate(raw))


def test_mismatched_profile_keys(raw):
    del raw["profiles"]["team"]["approvals"]["high"]
    errs = c.validate(raw)
    assert any("key set differs" in e for e in errs)


def test_extra_key_in_one_profile(raw):
    raw["profiles"]["solo"]["extra"] = 1
    assert any("key set differs" in e for e in c.validate(copy.deepcopy(raw)))


def test_gate_without_reviewers(raw):
    raw["profiles"]["solo"]["reviewers"]["spec"] = []
    assert any("reviewers.spec" in e for e in c.validate(raw))


def test_route_hits():
    assert c.route(["contexts/payment/payment/svc/pay.go"]) == {"payment"}
    assert c.route(["contracts/a/v1/a.proto"]) == {"proto"}
    assert {"auth", "pii"} <= c.route(["contexts/identity/identity/main.go"])
    assert "auth" in c.route(["team-x/internal/interceptor/jwt.go"])
    assert "pii" in c.route(["web/src/address_form.ts"])
    assert c.route(["README.md", "team-listing/main.go"]) == set()


def test_route_release_and_case_insensitive():
    assert "release" in c.route(["infra/gitops/envs/dev/values.yaml"])
    assert "release" in c.route(["infra/gitops/environments/appsets.yaml"])
    assert "auth" in c.route(["team-x/JWT_Verify.go"])
    assert "auth" in c.route(["team-x/ScopeGate.go"])
    assert "release" in c.route(["./Infra/Gitops/Envs/x.yaml"])


def test_route_strips_only_literal_leading_dot_slash():
    cfg = c.load()
    cfg["routing"] = {"auth": [".hidden/*"], "pii": ["a/*"], "payment": ["x"], "proto": ["y"], "release": ["z"]}
    assert c.route([".hidden/f"], cfg) == {"auth"}      # lstrip("./") would have eaten the dot
    assert c.route(["./a/f"], cfg) == {"pii"}


def test_route_gateway_admin_policy_and_wiring_is_auth():
    assert "auth" in c.route(["edge/gateway/internal/edge/policy.go"])
    assert "auth" in c.route(["edge/gateway/internal/edge/server.go"])
    assert "auth" not in c.route(["edge/gateway/internal/edge/listing.go"])


def test_route_frontend_api_routes_and_session_are_auth():
    assert "auth" in c.route(["apps/buyer/src/app/api/analytics/identity/route.ts"])
    assert "auth" in c.route(["apps/buyer/src/app/api/admin/metrics/route.ts"])
    assert "auth" in c.route(["apps/buyer/src/lib/gateway/session.ts"])
    assert "auth" not in c.route(["apps/buyer/src/app/listings/page.tsx"])


def test_route_shared_session_package_is_auth():
    for name in ("return-url.ts", "guest-guard.test.ts", "credentials.ts", "use-credential-form.ts"):
        assert "auth" in c.route([f"packages/web/session/src/{name}"])
    assert "auth" not in c.route(["packages/web/analytics/src/queue.ts"])


@pytest.mark.parametrize("path", ["go.mod", "go.sum", "infra/docker/go.Dockerfile", "infra/docker/go.Dockerfile.dockerignore"])
def test_route_shared_go_dependencies_and_image_carry_the_risk_of_identity_and_payment(path):
    assert {"auth", "payment", "pii"} <= c.route([path])
