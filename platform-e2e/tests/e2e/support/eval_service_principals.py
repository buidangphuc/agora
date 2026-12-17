from __future__ import annotations

import hashlib
import json
import os
import subprocess
import uuid

from tests.e2e.support import assistant_guard_support as ag
from tests.e2e.support import eval_grpc as g
from tests.e2e.support import langfuse_support as lf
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


def record_eval_run(principal: g.Principal | None, run_id: str, commit: str, suite: str, results):
    body = {"runId": run_id, "commitSha": commit, "suite": suite, "results": results}
    return g.call(g.ADMIN, "RecordEvalRun", body, principal)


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


def langfuse_env_args() -> list[str]:
    return [
        "-e", f"LANGFUSE_BASE_URL={os.getenv('LANGFUSE_INTERNAL_URL', 'http://langfuse-web:3000')}",
        "-e", f"LANGFUSE_PUBLIC_KEY={lf.PUBLIC_KEY}",
        "-e", f"LANGFUSE_SECRET_KEY={lf.SECRET_KEY}",
    ]  # fmt: skip


def run_generator(seed: int = 0) -> subprocess.CompletedProcess[str]:
    return lf.dc_run(
        "run", "--rm", "--no-deps", *langfuse_env_args(), "team-ai",
        "python", "-m", "scripts.generate_cases", "--seed", str(seed),
        timeout=1800,
    )  # fmt: skip


def run_assistant_experiment(dataset: str, run_name: str) -> subprocess.CompletedProcess[str]:
    addr = os.getenv("TEAM_AI_GRPC_ADDR_INTERNAL", ag.AI_ADDR)
    return lf.dc_run(
        "run", "--rm", "-e", f"TEAM_AI_GRPC_ADDR={addr}", "langfuse-bootstrap",
        "experiment", "--dataset", dataset, "--run-name", run_name,
        timeout=lf.EXPERIMENT_BUDGET_S * 4,
    )  # fmt: skip


def dataset_items(name: str) -> list[dict]:
    return lf.paged("/api/public/dataset-items", datasetName=name)


GOLD_CRITERION = "groundedness"


def upsert_gold_item(
    dataset: str, item_id: str, text: str, verdict: str, feature: str, scenario: str
):
    import httpx

    body = {
        "datasetName": dataset,
        "id": item_id,
        "input": text,
        "expectedOutput": {"verdict": verdict, "criterion": GOLD_CRITERION},
        "metadata": {"source": "gold", "feature": feature, "scenario": scenario},
    }
    resp = httpx.post(
        f"{lf.base_url()}/api/public/dataset-items", json=body, auth=lf.auth(), timeout=30
    )
    assert resp.status_code in (200, 201), f"gold upsert {resp.status_code}: {resp.text[:300]}"


def delete_gold_items(dataset: str) -> None:
    import httpx

    for item in dataset_items(dataset):
        if (item.get("metadata") or {}).get("source") == "gold":
            resp = httpx.delete(
                f"{lf.base_url()}/api/public/dataset-items/{item['id']}", auth=lf.auth(), timeout=30
            )
            assert resp.status_code in (
                200,
                204,
                404,
            ), f"gold delete {resp.status_code}: {resp.text[:300]}"


def unique(prefix: str) -> str:
    return f"{prefix}-{uuid.uuid4().hex[:10]}"
