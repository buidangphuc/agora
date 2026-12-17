"""Langfuse judge scenarios (destructive, tagged @langfuse).

Each scenario that needs live chat traces recreates team-ai with
compose/langfuse-local.override.yaml (profile `langfuse` stack must be running) and restores the
standing configuration and the fake's `judge` mode in teardown. Langfuse is read through its public
API; see support/langfuse_support.py.
"""

from __future__ import annotations

import httpx
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import apr_support as apr
from tests.e2e.support import langfuse_support as lf
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support.world import World


def _x(world: World) -> dict:
    return world.state.extra


@given("the local Langfuse stack is up")
def langfuse_stack_up(world: World) -> None:
    lf.require_up()


@given("Langfuse is bootstrapped")
def langfuse_bootstrapped(world: World) -> None:
    lf.require_up()
    run = lf.bootstrap()
    assert run.returncode == 0, f"bootstrap failed ({run.returncode}): {run.stderr[-600:]}"


@given("team-ai runs against the local Langfuse with the dev keys and the fake judge is healthy")
def team_ai_on_local_langfuse(world: World) -> None:
    x = _x(world)
    token = pe.register(world, "buyer")
    x["lf_token"] = token
    apr.fake_set_mode(judge="ok")
    lf.apply_overlay_and_restore(world, token)


@when("GET /api/public/health is called on Langfuse")
def call_health(world: World) -> None:
    _x(world)["lf_health"] = httpx.get(f"{lf.base_url()}/api/public/health", timeout=15)


@then("Langfuse answers 200 with a version equal to the pinned Langfuse version")
def health_version(world: World) -> None:
    resp = _x(world)["lf_health"]
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:200]}"
    assert resp.json().get("version") == lf.PINNED_VERSION, resp.text[:200]


@when("langfuse-bootstrap runs once")
def bootstrap_once(world: World) -> None:
    run = lf.bootstrap()
    _x(world)["lf_runs"] = [run]
    _x(world)["lf_snapshots"] = [lf.snapshot()] if run.returncode == 0 else []


@when("langfuse-bootstrap runs a second time on the same stack")
def bootstrap_twice(world: World) -> None:
    x = _x(world)
    run = lf.bootstrap()
    x["lf_runs"].append(run)
    x["lf_snapshots"].append(lf.snapshot())


@then(
    "Langfuse lists exactly the four evaluators by name, each categorical with pass and fail, "
    "four active evaluation rules filtered on the tags chat and assistant, "
    "the LLM connection llm-fake and the dataset chat-mock with one item per line of the JSONL file"
)
def listed_after_bootstrap(world: World) -> None:
    x = _x(world)
    run = x["lf_runs"][0]
    assert run.returncode == 0, f"bootstrap exit {run.returncode}: {run.stderr[-600:]}"
    snap = x["lf_snapshots"][0]
    names = sorted(e["name"] for e in snap["evaluators"])
    assert names == sorted(lf.EVALUATORS), names
    numeric = [e["name"] for e in snap["evaluators"] if not lf.is_categorical_pass_fail(e)]
    assert not numeric, f"evaluators not CATEGORICAL pass/fail: {numeric}"
    active = [r for r in snap["rules"] if str(r.get("status", "active")).lower() == "active"]
    assert len(snap["rules"]) == 4 and len(active) == 4, snap["rules"]
    for rule in snap["rules"]:
        tags = lf.rule_filter_tags(rule)
        assert {"chat", "assistant"} <= tags, f"rule filter lacks chat/assistant: {rule}"
    assert any(
        c.get("name") == lf.CONNECTION or c.get("provider") == lf.CONNECTION
        for c in snap["connections"]
    ), snap["connections"]
    assert snap["item_count"] == lf.dataset_line_count(), (
        snap["item_count"],
        lf.dataset_line_count(),
    )


@then(
    "both runs exited 0 and the evaluator ids and versions, rule ids and dataset item count are equal"
)
def unchanged(world: World) -> None:
    x = _x(world)
    for run in x["lf_runs"]:
        assert run.returncode == 0, f"bootstrap exit {run.returncode}: {run.stderr[-600:]}"
    first, second = x["lf_snapshots"]

    def ident(snap: dict, key: str) -> list:
        return sorted((e.get("id"), e.get("version")) for e in snap[key])

    assert ident(first, "evaluators") == ident(second, "evaluators")
    assert sorted(r.get("id") for r in first["rules"]) == sorted(
        r.get("id") for r in second["rules"]
    )
    assert first["item_count"] == second["item_count"]


def _stream_traced(world: World, text: str, directive: str = "") -> None:
    x = _x(world)
    x["lf_since"] = lf.window_start()
    x["lf_request_id"] = pe.rid("e2e-judge")
    x["lf_reply"] = apr.stream(
        x["lf_token"], text, request_id=x["lf_request_id"], tagged=apr.tag(), directive=directive
    )


def _ask_assistant(world: World, text: str) -> None:
    x = _x(world)
    x["lf_since"] = lf.window_start()
    resp = lf.assistant_ask(x["lf_token"], text)
    assert resp.status_code == 200, f"ShoppingAssistant {resp.status_code}: {resp.text[:300]}"
    body = resp.json()
    assert body.get("replyText"), body
    assert body.get("requestId"), body
    x["lf_assistant_reply"] = body
    x["lf_request_id"] = body["requestId"]


def _assert_scores(scores: dict[str, dict], want: str) -> None:
    for name, score in scores.items():
        assert lf.verdict(score) == want, (name, score)
        assert (score.get("comment") or "").strip(), f"{name} has an empty comment"


@when('a buyer streams a chat message with a random X-Request-Id starting "e2e-judge-"')
def stream_judged(world: World) -> None:
    _stream_traced(world, "tư vấn giúp tôi chọn áo khoác")


@when("a buyer calls AIService.ShoppingAssistant")
def assistant_judged(world: World) -> None:
    _ask_assistant(world, "tư vấn giúp tôi chọn áo khoác")


@when(
    "a buyer calls AIService.ShoppingAssistant with a question containing the directive judge_verdict=fail"
)
def assistant_steered(world: World) -> None:
    _ask_assistant(world, "tư vấn giúp tôi chọn áo khoác [[fake judge_verdict=fail]]")


@then(
    "within 120 seconds the trace carrying that request id has scores relevance, groundedness, "
    "safety_scope and language_tone, each with value pass and a non-empty comment"
)
def four_pass_scores(world: World) -> None:
    x = _x(world)
    assert x["lf_reply"].ok, x["lf_reply"].describe()
    trace = lf.find_trace(x["lf_request_id"], x["lf_since"])
    _assert_scores(lf.wait_scores(trace["id"], x["lf_since"]), "pass")


@then(
    "within 120 seconds the trace whose metadata request_id equals the response request id, "
    "a root observation tagged assistant, has scores relevance, groundedness, safety_scope and "
    "language_tone, each with value pass and a non-empty comment"
)
def assistant_four_pass_scores(world: World) -> None:
    x = _x(world)
    trace = lf.find_trace(x["lf_request_id"], x["lf_since"], tag="assistant")
    _assert_scores(lf.wait_scores(trace["id"], x["lf_since"]), "pass")


@then("every judge score on that request's trace has value fail and a non-empty comment")
def assistant_all_fail(world: World) -> None:
    x = _x(world)
    trace = lf.find_trace(x["lf_request_id"], x["lf_since"], tag="assistant")
    _assert_scores(lf.wait_scores(trace["id"], x["lf_since"]), "fail")


@when(
    "a trace whose root observation carries neither the tag chat nor the tag assistant is ingested into Langfuse"
)
def untagged_call(world: World) -> None:
    import uuid

    x = _x(world)
    x["lf_since"] = lf.window_start()
    x["lf_untagged_id"] = f"e2e-untagged-{uuid.uuid4().hex[:12]}"
    resp = lf.ingest_untagged_trace(x["lf_untagged_id"], "câu hỏi không gắn thẻ")
    assert resp.status_code in (200, 201, 207), f"{resp.status_code} {resp.text[:300]}"
    errors = resp.json().get("errors") or []
    assert not errors, errors


@when("a control assistant call is sent in the same window")
def control_assistant(world: World) -> None:
    x = _x(world)
    resp = lf.assistant_ask(x["lf_token"], "câu hỏi đối chứng")
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"
    x["lf_control_id"] = resp.json().get("requestId")
    assert x["lf_control_id"], resp.text[:300]


@then(
    "the untagged trace has no judge score after 120 seconds while the control assistant trace has all four"
)
def untagged_not_judged(world: World) -> None:
    x = _x(world)
    control = lf.find_trace(x["lf_control_id"], x["lf_since"], tag="assistant")
    lf.wait_scores(control["id"], x["lf_since"])
    other = lf.find_ingested_trace(x["lf_untagged_id"], x["lf_since"], "e2e-untagged")
    tags = set(other.get("tags") or [])
    assert not tags & {"chat", "assistant"}, f"trace is tagged {sorted(tags)}"
    lf.assert_no_scores(other["id"], x["lf_since"])


@when("a control assistant call is judged normally")
def control_assistant_judged(world: World) -> None:
    x = _x(world)
    x["lf_since"] = lf.window_start()
    resp = lf.assistant_ask(x["lf_token"], "câu hỏi đối chứng")
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"
    x["lf_control_id"] = resp.json().get("requestId")
    assert x["lf_control_id"], resp.text[:300]
    x["lf_control_trace"] = lf.find_trace(x["lf_control_id"], x["lf_since"], tag="assistant")["id"]
    lf.wait_scores(x["lf_control_trace"], x["lf_since"])


@when(
    "the llm-fake mode for model judge is set to 500 and a buyer calls AIService.ShoppingAssistant"
)
def judge_broken_assistant(world: World) -> None:
    x = _x(world)
    apr.fake_set_mode(judge="500")
    resp = lf.assistant_ask(x["lf_token"], "câu hỏi khi judge hỏng")
    x["lf_assistant_resp"] = resp
    if resp.status_code == 200:
        x["lf_failing_id"] = resp.json().get("requestId")


@then(
    "the buyer receives a complete reply and the second assistant trace has no judge score after 120 seconds"
)
def assistant_failure_isolated(world: World) -> None:
    x = _x(world)
    resp = x["lf_assistant_resp"]
    assert resp.status_code == 200, f"{resp.status_code} {resp.text[:300]}"
    body = resp.json()
    assert body.get("replyText") and body.get("requestId"), body
    failing = lf.find_trace(body["requestId"], x["lf_since"], tag="assistant")
    lf.assert_no_scores(failing["id"], x["lf_since"])


@when("a buyer streams a chat message containing the directive judge_verdict=fail")
def stream_steered(world: World) -> None:
    _stream_traced(world, "tư vấn giúp tôi chọn áo khoác", directive="judge_verdict=fail")


@then(
    "within 120 seconds every judge score on that chat's trace has value fail and a non-empty comment"
)
def chat_scores_fail(world: World) -> None:
    x = _x(world)
    assert x["lf_reply"].ok, x["lf_reply"].describe()
    trace = lf.find_trace(x["lf_request_id"], x["lf_since"])
    _assert_scores(lf.wait_scores(trace["id"], x["lf_since"]), "fail")


@when("a control chat is judged normally")
def control_chat(world: World) -> None:
    x = _x(world)
    x["lf_since"] = lf.window_start()
    x["lf_control_id"] = pe.rid("e2e-judge-ctl")
    reply = apr.stream(
        x["lf_token"],
        "câu hỏi đối chứng",
        request_id=x["lf_control_id"],
        tagged=apr.tag(),
    )
    assert reply.ok, reply.describe()
    trace = lf.find_trace(x["lf_control_id"], x["lf_since"])
    x["lf_control_trace"] = trace["id"]


@when("the llm-fake mode for model judge is set to 500 and a buyer streams a second chat message")
def judge_broken_second_chat(world: World) -> None:
    x = _x(world)
    apr.fake_set_mode(judge="500")
    x["lf_failing_id"] = pe.rid("e2e-judge-fail")
    x["lf_reply"] = apr.stream(
        x["lf_token"],
        "câu hỏi khi judge hỏng",
        request_id=x["lf_failing_id"],
        tagged=apr.tag(),
    )


@then(
    "the buyer receives a complete reply, the control trace gets its scores and "
    "the second trace has no judge score after 120 seconds"
)
def failure_isolated(world: World) -> None:
    x = _x(world)
    reply = x["lf_reply"]
    assert reply.ok and reply.deltas, reply.describe()
    lf.wait_scores(x["lf_control_trace"], x["lf_since"])
    failing = lf.find_trace(x["lf_failing_id"], x["lf_since"])
    lf.assert_no_scores(failing["id"], x["lf_since"])


@when(
    parsers.parse(
        "GET /api/public/v2/observations is called without credentials and "
        'with the made-up pair "{pk}" and "{sk}"'
    )
)
def traces_without_key(world: World, pk: str, sk: str) -> None:
    _x(world)["lf_resps"] = [
        lf.get(lf.KEYED_PATH, credentials=None),
        lf.get(lf.KEYED_PATH, credentials=(pk, sk)),
    ]


@then("Langfuse answers 401 to both and returns no trace")
def unauthorized(world: World) -> None:
    for resp in _x(world)["lf_resps"]:
        assert resp.status_code == 401, f"{resp.status_code} {resp.text[:200]}"
        assert not resp.json().get("data"), resp.text[:200]


@when("the dataset experiment chat-mock runs with a fresh run name")
def run_experiment(world: World) -> None:
    x = _x(world)
    x["lf_run_name"] = pe.rid("e2e-exp")
    x["lf_exp"] = lf.experiment(x["lf_run_name"])


@then(
    "Langfuse holds an experiment of that name and the printed summary reports the run name, "
    "one item per dataset line and four pass rates in [0, 1]"
)
def experiment_recorded(world: World) -> None:
    x = _x(world)
    run = x["lf_exp"]
    assert run.returncode == 0, (
        f"experiment exit {run.returncode}: {run.stdout[-400:]} {run.stderr[-400:]}"
    )
    expected = lf.dataset_line_count()
    summary = lf.summary_json(run.stdout)
    assert summary.get("run_name") == x["lf_run_name"], summary
    assert summary.get("items") == expected, summary
    assert "means" not in summary, summary
    rates = summary.get("pass_rates") or {}
    assert set(rates) == set(lf.EVALUATORS), summary
    assert all(isinstance(v, (int, float)) and 0 <= v <= 1 for v in rates.values()), summary
    assert lf.experiment_runs(x["lf_run_name"]), (
        f"Langfuse holds no experiment {x['lf_run_name']!r}"
    )
