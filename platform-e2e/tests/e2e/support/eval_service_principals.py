from __future__ import annotations

import hashlib
import json
import os
import uuid

from tests.e2e.support import assistant_guard_support as ag
from tests.e2e.support import eval_grpc as g
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World

SYNTH_SCOPE = "ai:use"
FEATURES = ("price", "stock", "returns", "cod", "general")
SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")
JUDGE_COLUMNS = ("run_id", "commit_sha", "suite", "feature", "passed", "total")


def service_team_ai() -> g.Principal:
    return g.service_team_ai()


def service_eval_synth() -> g.Principal:
    return g.Principal("service-eval-synth", "service", (SYNTH_SCOPE,))


def other_service() -> g.Principal:
    return g.Principal("service-team-order", "service", (g.RUN_SCOPE,))


def named(who: str) -> g.Principal:
    table = {
        "service-team-ai": service_team_ai,
        "service-eval-synth": service_eval_synth,
        "service-team-order": other_service,
        "buyer": g.buyer,
        "admin": g.admin,
    }
    assert who in table, f"unknown principal {who!r}"
    return table[who]()


def run_id_of(commit_sha: str, suite: str) -> str:
    return hashlib.sha256(f"{commit_sha}|{suite}".encode()).hexdigest()[:32]


def shopping_assistant(world: World, principal: g.Principal, text: str, user_id: str = ""):
    return ag.ask_direct(
        world,
        text,
        principal_id=principal.id,
        principal_type=principal.type,
        scopes=",".join(principal.scopes),
        user_id=user_id,
    )


def eval_addr_from_team_ai() -> str:
    return os.getenv("EVAL_INTERNAL_ADDR", "team-eval-svc:50067")


def run_l1_suite(commit_sha: str, suite: str, eval_addr: str | None = None):
    container = pe.ai_container()
    evals_dir = pe.REPO_ROOT / "team-ai" / "evals"
    pe.docker("cp", str(evals_dir), f"{container}:/app/", timeout=120)
    cmd = ["exec", "-e", f"COMMIT_SHA={commit_sha}"]
    cmd += ["-e", f"TEAM_EVAL_ADDR={eval_addr or eval_addr_from_team_ai()}"]
    cmd += [container, "python", "-m", "scripts.run_eval"]
    cmd += ["--cases", "evals/assistant_l1.jsonl", "--suite", suite]
    return pe.docker(*cmd, check=False, timeout=600)


def summary_of(stdout: str) -> dict:
    for start in range(len(stdout)):
        if stdout[start] != "{":
            continue
        try:
            parsed = json.loads(stdout[start:])
        except ValueError:
            continue
        if isinstance(parsed, dict) and "features" in parsed:
            return parsed
    raise AssertionError(f"run_eval printed no JSON summary with features: {stdout[-500:]!r}")


def unique(prefix: str) -> str:
    return f"{prefix}-{uuid.uuid4().hex[:10]}"
