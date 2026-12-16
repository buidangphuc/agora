import hashlib
import json
import re
import time
from collections.abc import Callable
from datetime import UTC, datetime, timedelta
from pathlib import Path

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.errors import StepError
from langfuse_setup.experiment import collect_scores, summarize
from langfuse_setup.settings import ROOT

FEATURES = ("price", "stock", "returns", "cod", "general")
SCENARIOS = ("one_match", "many_matches", "no_match", "out_of_scope")
DATASET_PATTERN = re.compile(r"assistant-(" + "|".join(FEATURES) + r")-(" + "|".join(SCENARIOS) + r")")
PRINCIPAL_ID = "service-eval-synth"
PRINCIPAL_TYPE = "service"
SHOPPING_ASSISTANT = "/platform.ai.v1.AIService/ShoppingAssistant"
TRACE_TIMEOUT = 60.0
JUDGE_TIMEOUT = 600.0
POLL_SECONDS = 5.0
RPC_TIMEOUT = 30.0
AUTH_STATUSES = ("PERMISSION_DENIED", "UNAUTHENTICATED")


def is_assistant_dataset(name: str) -> bool:
    return name.startswith("assistant-")


def parse_dataset(name: str) -> tuple[str, str]:
    match = DATASET_PATTERN.fullmatch(name)
    if not match:
        raise StepError("dataset", f"{name!r} is not assistant-<feature>-<scenario> for a known cell")
    return match.group(1), match.group(2)


def gold_item_id(feature: str, scenario: str, text: str) -> str:
    raw = f"gold|{feature}|{scenario}|{' '.join(text.lower().split())}"
    return "gold-" + hashlib.sha256(raw.encode()).hexdigest()[:24]


def load_gold(root: Path, feature: str, scenario: str) -> list[dict]:
    gold_dir = root / "datasets" / "gold"
    items = []
    if not gold_dir.is_dir():
        return items
    for path in sorted(gold_dir.glob("*.jsonl")):
        for line in path.read_text().splitlines():
            if not line.strip():
                continue
            row = json.loads(line)
            meta = row.get("metadata") or {}
            if meta.get("feature") == feature and meta.get("scenario") == scenario:
                criterion = (row.get("expected_output") or {}).get("criterion")
                if criterion not in d.EVALUATOR_NAMES:
                    raise StepError(
                        "gold",
                        f"{path.name}: a gold line needs expected_output.criterion, one of {', '.join(d.EVALUATOR_NAMES)}",
                    )
                items.append(row)
    return items


def upsert_gold(api: LangfuseApi, dataset: str, feature: str, scenario: str, root: Path) -> None:
    for row in load_gold(root, feature, scenario):
        meta = {**(row.get("metadata") or {}), "source": "gold"}
        api.request(
            "gold",
            "POST",
            "/api/public/dataset-items",
            json={
                "id": gold_item_id(feature, scenario, row["input"]),
                "datasetName": dataset,
                "input": row["input"],
                "expectedOutput": row.get("expected_output"),
                "metadata": meta,
            },
        )


def _status_name(exc: Exception) -> str:
    code = getattr(exc, "code", None)
    name = getattr(code() if callable(code) else None, "name", None)
    return str(name) if name else type(exc).__name__


def call_team_ai(call_assistant: Callable, message: str) -> str:
    try:
        response = call_assistant(message, "")
    except StepError:
        raise
    except Exception as exc:  # noqa: BLE001
        status = _status_name(exc)
        if status in AUTH_STATUSES:
            raise StepError("team-ai-auth", f"team-ai rejected the service principal ({status})") from None
        raise StepError("team-ai", f"team-ai call failed ({status})") from None
    return getattr(response, "request_id", "") or ""


def wait_for_trace(
    traces, request_id: str, item_id: str, timeout: float, sleep: Callable, clock: Callable[[], float]
) -> str:
    start = clock()
    while True:
        trace_id = traces.find(request_id) if request_id else None
        if trace_id:
            return trace_id
        if clock() - start >= timeout:
            raise StepError("trace-lookup", f"no Langfuse trace for item {item_id} after {timeout:.0f}s")
        sleep(POLL_SECONDS)


def run_assistant_experiment(
    *,
    api: LangfuseApi,
    client,
    call_assistant: Callable,
    traces,
    dataset: str,
    run_name: str,
    root: Path | None = None,
    sleep: Callable[[float], None] = time.sleep,
    clock: Callable[[], float] = time.monotonic,
    trace_timeout: float = TRACE_TIMEOUT,
    judge_timeout: float = JUDGE_TIMEOUT,
) -> dict:
    if not re.fullmatch(r"[A-Za-z0-9_.-]{1,64}", run_name):
        raise StepError("run-name", "use 1-64 characters from A-Z a-z 0-9 _ . -")
    feature, scenario = parse_dataset(dataset)
    upsert_gold(api, dataset, feature, scenario, root or ROOT)
    try:
        items = list(client.get_dataset(dataset).items)
    except Exception as exc:  # noqa: BLE001
        raise StepError("dataset", f"cannot load dataset ({type(exc).__name__})") from None
    if not items:
        raise StepError("dataset", f"dataset {dataset!r} has no items")
    started = datetime.now(UTC) - timedelta(seconds=30)
    trace_ids: set[str] = set()
    for item in items:
        request_id = call_team_ai(call_assistant, item.input)
        trace_id = wait_for_trace(traces, request_id, item.id, trace_timeout, sleep, clock)
        metadata: dict = {}
        item_meta = getattr(item, "metadata", None) or {}
        expected = getattr(item, "expected_output", None) or {}
        verdict = expected.get("verdict")
        if item_meta.get("source") == "gold" and verdict:
            metadata["gold_verdict"] = verdict
            if expected.get("criterion") in d.EVALUATOR_NAMES:
                metadata["gold_criterion"] = expected["criterion"]
        traces.patch(trace_id, add_tags=[f"scenario:{scenario}"], metadata=metadata)
        trace_ids.add(trace_id)
    scores = collect_scores(api, trace_ids, started, judge_timeout, sleep, clock)
    unjudged = [t for t in trace_ids if len(scores.get(t, {})) < len(d.EVALUATOR_NAMES)]
    summary = {
        "run_name": run_name,
        "dataset": dataset,
        **summarize(len(items), scores),
        "unjudged": len(unjudged),
    }
    if unjudged:
        raise StepError(
            "judge-wait",
            f"{len(unjudged)} trace(s) still missing judge verdicts after {judge_timeout:.0f}s",
            summary=summary,
        )
    return summary
