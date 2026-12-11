import sys
from pathlib import Path
from urllib.parse import quote

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.errors import StepError
from langfuse_setup.settings import ROOT, Settings


def _log(action: str, kind: str, name: str) -> None:
    print(f"{action} {kind} {name}", file=sys.stdout)


def _ensure_connection(api: LangfuseApi, settings: Settings) -> None:
    step = "llm-connection"
    desired = d.connection_definition(settings)
    existing = api.paginate_pages(step, "/api/public/llm-connections")
    current = next((c for c in existing if c.get("provider") == d.CONNECTION_NAME), None)
    if current and d.stable_hash(d.connection_comparable(current)) == d.stable_hash(
        d.connection_comparable(desired)
    ):
        _log("unchanged", "llm-connection", d.CONNECTION_NAME)
        return
    api.request(step, "PUT", "/api/public/llm-connections", json=desired)
    _log("updated" if current else "created", "llm-connection", d.CONNECTION_NAME)


def _rejected(exc: StepError) -> bool:
    return exc.status == 400


def _save_evaluator(api: LangfuseApi, step: str, current: dict | None, desired: dict) -> tuple[str, str]:
    if current is None:
        return api.request(step, "POST", "/api/public/v2/evaluators", json=desired)["id"], "created"
    try:
        api.request(step, "PATCH", f"/api/public/v2/evaluators/{current['id']}", json=desired)
        return current["id"], "updated"
    except StepError as exc:
        if not _rejected(exc):
            raise
    return api.request(step, "POST", "/api/public/v2/evaluators", json=desired)["id"], "updated"


def _write_evaluator(
    api: LangfuseApi, step: str, name: str, current: dict | None, candidates: list[dict]
) -> str:
    for index, desired in enumerate(candidates):
        try:
            evaluator_id, action = _save_evaluator(api, step, current, desired)
        except StepError as exc:
            if _rejected(exc) and index < len(candidates) - 1:
                continue
            raise
        _log(action, "evaluator", name)
        return evaluator_id
    raise StepError(step, f"no accepted definition for {name}")


def _ensure_evaluators(api: LangfuseApi, root: Path) -> dict[str, str]:
    step = "evaluators"
    existing = api.paginate_cursor(step, "/api/public/v2/evaluators")
    by_name: dict[str, dict] = {}
    for evaluator in existing:
        by_name.setdefault(evaluator.get("name"), evaluator)
    ids: dict[str, str] = {}
    for name in d.EVALUATOR_NAMES:
        candidates = [d.evaluator_definition(name, root, t) for t in ("CATEGORICAL", "BOOLEAN")]
        current = by_name.get(name)
        if current is not None:
            ids[name] = current["id"]
            if any(
                d.stable_hash(d.evaluator_comparable(current)) == d.stable_hash(d.evaluator_comparable(c))
                for c in candidates
            ):
                _log("unchanged", "evaluator", name)
                continue
        ids[name] = _write_evaluator(api, step, name, current, candidates)
    return ids


def _ensure_rules(api: LangfuseApi, evaluator_ids: dict[str, str]) -> None:
    step = "evaluation-rules"
    existing = api.paginate_cursor(step, "/api/public/v2/evaluation-rules")
    by_name: dict[str, dict] = {}
    for rule in existing:
        by_name.setdefault(rule.get("name"), rule)
    for name in d.EVALUATOR_NAMES:
        desired = d.rule_definition(name, evaluator_ids[name])
        current = by_name.get(desired["name"])
        if current is None:
            api.request(step, "POST", "/api/public/v2/evaluation-rules", json=desired)
            _log("created", "evaluation-rule", desired["name"])
            continue
        if d.stable_hash(d.rule_comparable(current)) == d.stable_hash(d.desired_rule_comparable(desired)):
            _log("unchanged", "evaluation-rule", desired["name"])
            continue
        api.request(step, "PATCH", f"/api/public/v2/evaluation-rules/{current['id']}", json=desired)
        _log("updated", "evaluation-rule", desired["name"])


def _ensure_dataset(api: LangfuseApi, root: Path) -> None:
    step = "dataset"
    name = d.DATASET_NAME
    dataset = api.request(step, "GET", f"/api/public/v2/datasets/{name}", ok_404=True)
    if dataset is None:
        api.request(step, "POST", "/api/public/v2/datasets", json={"name": name})
        _log("created", "dataset", name)
    else:
        _log("unchanged", "dataset", name)
    current = {
        item["id"]: item
        for item in api.paginate_pages(step, "/api/public/dataset-items", {"datasetName": name})
    }
    for item in d.load_dataset_items(root):
        existing = current.get(item["id"])
        if existing and d.item_comparable(existing) == d.item_comparable(item):
            continue
        api.request(step, "POST", "/api/public/dataset-items", json={"datasetName": name, **item})
        _log("updated" if existing else "created", "dataset-item", item["id"])


def _ensure_chat_prompt(api: LangfuseApi, root: Path) -> None:
    step = "prompt"
    name = d.CHAT_PROMPT_NAME
    text = d.load_chat_prompt(root)
    current = api.request(
        step,
        "GET",
        f"/api/public/v2/prompts/{quote(name, safe='')}",
        params={"label": d.CHAT_PROMPT_LABEL},
        ok_404=True,
    )
    if current and current.get("type") == "text" and current.get("prompt") == text:
        _log("unchanged", "prompt", name)
        return
    api.request(
        step,
        "POST",
        "/api/public/v2/prompts",
        json={"name": name, "type": "text", "prompt": text, "labels": [d.CHAT_PROMPT_LABEL]},
    )
    _log("updated" if current else "created", "prompt", name)


def _require_active_evaluators(api: LangfuseApi) -> None:
    step = "evaluators"
    paused = [
        f"{e.get('name')} ({e.get('pausedReason') or 'paused'})"
        for e in api.paginate_cursor(step, "/api/public/v2/evaluators")
        if e.get("name") in d.EVALUATOR_NAMES and e.get("status") == "paused"
    ]
    if paused:
        raise StepError(
            step,
            "paused evaluators: "
            + ", ".join(sorted(paused))
            + "; the judge model must answer when an evaluator is saved (is llm-fake up?)",
        )


def run_bootstrap(api: LangfuseApi, settings: Settings, root: Path = ROOT) -> None:
    api.health()
    _log("ok", "step", "health-check")
    api.request("auth", "GET", "/api/public/llm-connections", params={"limit": 1})
    _ensure_connection(api, settings)
    ids = _ensure_evaluators(api, root)
    _require_active_evaluators(api)
    _ensure_rules(api, ids)
    _ensure_dataset(api, root)
    _ensure_chat_prompt(api, root)
    _log("done", "bootstrap", "agora")


def fail(error: StepError) -> int:
    print(f"bootstrap failed at step '{error.step}': {error.detail}", file=sys.stderr)
    return 1
