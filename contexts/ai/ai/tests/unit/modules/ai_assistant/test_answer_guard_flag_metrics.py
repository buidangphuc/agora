import asyncio
import json
import re
from types import SimpleNamespace

import pytest

from app.core.redaction import RedactionPolicy
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import AnswerGuard, FeatureGuard
from app.modules.business.ai_assistant.schemas import (
    ProductCard,
    ShoppingAssistantRequest,
)
from app.modules.business.ai_assistant.shopping import (
    AssistantReply,
    ShoppingAssistantService,
)
from tests.unit.modules.ai_assistant.test_arm_assigner import (
    Flipt,
    make_assigner,
    variant,
)

PASS = json.dumps({"verdict": "pass", "critique": ""})
FAIL = json.dumps({"verdict": "fail", "critique": "unsupported claim"})
CONFIG = {
    "price": FeatureGuard(mode="hold", safe_answer="SAFE-PRICE"),
    "cod": FeatureGuard(mode="hold", safe_answer="SAFE-COD"),
    "stock": FeatureGuard(mode="hold", safe_answer="SAFE-STOCK"),
    "general": FeatureGuard(mode="flag", safe_answer=""),
}
CARDS = [ProductCard(listing_id="l-1", title="Giày chạy bộ A", price=450000)]
_SAMPLE = re.compile(r"^([a-zA-Z_:][a-zA-Z0-9_:]*)(?:\{(.*)\})?\s+(\S+)$")


class FakeJudge:
    def __init__(self, *script):
        self.script = list(script)
        self.requests = []
        self.called = asyncio.Event()

    async def ainvoke(self, messages, *args, **kwargs):
        self.requests.append(messages)
        self.called.set()
        step = self.script.pop(0) if len(self.script) > 1 else self.script[0]
        if step == "hang":
            async with asyncio.timeout(kwargs.get("timeout")):
                await asyncio.Event().wait()
        if isinstance(step, Exception):
            raise step
        return SimpleNamespace(content=step)


class Replier:
    def __init__(self):
        self.inputs = []

    async def compose(self, message, cards, **kwargs):
        self.inputs.append(message)
        return AssistantReply(f"reply-{len(self.inputs)}", "llm_router")


class Grounding:
    async def ground(self, query):
        return GroundedCards(cards=CARDS)


@pytest.fixture
def metrics():
    from app.modules.business.ai_assistant import metrics as m

    m.reset()
    yield m
    m.reset()


def sample(metrics, name, **labels):
    total = 0.0
    for line in metrics.render().splitlines():
        match = _SAMPLE.match(line)
        if not match or match.group(1) != name:
            continue
        found = dict(re.findall(r'(\w+)="([^"]*)"', match.group(2) or ""))
        if all(found.get(k) == v for k, v in labels.items()):
            total += float(match.group(3))
    return total


async def settle():
    for _ in range(30):
        await asyncio.sleep(0)


def guard(judge, **kw):
    kw.setdefault("timeout_seconds", 0.05)
    return AnswerGuard(judge, config=CONFIG, **kw)


def service(judge, replier, **kw):
    return ShoppingAssistantService(
        Grounding(),
        replier,
        redaction=RedactionPolicy(mode="redacted"),
        guard=guard(judge, **kw),
    )


async def flag(g, feature="general"):
    return await g.flag(
        feature=feature,
        question="xin chào",
        reply=AssistantReply("first reply", "llm_router"),
        cards=CARDS,
    )


async def hold(g, regen_replies, feature="price"):
    calls = []

    async def regenerate(critique):
        calls.append(critique)
        return AssistantReply(regen_replies[len(calls) - 1], "llm_router")

    return await g.hold(
        feature=feature,
        question="q",
        reply=AssistantReply("first reply", "llm_router"),
        cards=CARDS,
        regenerate=regenerate,
    )


async def test_flag_check_returns_without_waiting_for_the_judge():
    """Scenario: A flag reply does not wait for the judge (judge hangs, flag() still returns)."""
    judge = FakeJudge("hang")
    g = guard(judge, timeout_seconds=30)
    task = await asyncio.wait_for(flag(g), timeout=0.5)
    assert task is not None
    task.cancel()


async def test_service_flag_reply_is_unguarded_reply_while_judge_hangs():
    """Scenarios: A flag reply does not wait for the judge; A flag reply is the unguarded reply."""
    judge = FakeJudge("hang")
    replier = Replier()
    resp = await asyncio.wait_for(
        service(judge, replier, timeout_seconds=30).answer(
            ShoppingAssistantRequest(message="xin chào")
        ),
        timeout=0.5,
    )
    assert resp.reply_text == "reply-1"
    await asyncio.wait_for(judge.called.wait(), timeout=1)
    assert len(judge.requests) == 1


async def test_flag_failure_only_tags_the_trace_and_keeps_reply():
    """Scenarios: A flag failure only tags the trace; leaves the reply unchanged."""
    task = await flag(guard(FakeJudge(FAIL)))
    outcome = await task
    assert "guard_fail" in outcome.tags
    assert outcome.verdict == "fail"
    assert outcome.reply.text == "first reply"


async def test_flag_pass_has_no_tags():
    """Scenario: A flag pass leaves the trace untagged."""
    outcome = await (await flag(guard(FakeJudge(PASS))))
    assert outcome.verdict == "pass"
    assert outcome.tags == ()


async def test_flag_timeout_tags_guard_error_and_keeps_reply():
    """Scenario: IF the judge times out THEN the flag trace is tagged guard_error."""
    outcome = await (await flag(guard(FakeJudge("hang"))))
    assert "guard_error" in outcome.tags
    assert outcome.verdict == "error"
    assert outcome.reply.text == "first reply"


@pytest.mark.parametrize(
    "answer", ["not json", '{"verdict":"maybe"}', RuntimeError("x")]
)
async def test_flag_malformed_or_erroring_judge_tags_guard_error(answer):
    """Scenario: IF the judge errors THEN the flag trace is tagged guard_error."""
    outcome = await (await flag(guard(FakeJudge(answer))))
    assert "guard_error" in outcome.tags


async def test_service_flag_failure_does_not_regenerate_or_change_reply():
    """Scenarios: A flag failure leaves the reply unchanged; does not regenerate."""
    judge = FakeJudge(FAIL)
    replier = Replier()
    resp = await service(judge, replier).answer(
        ShoppingAssistantRequest(message="xin chào")
    )
    await asyncio.wait_for(judge.called.wait(), timeout=1)
    await settle()
    assert resp.reply_text == "reply-1"
    assert len(replier.inputs) == 1


async def test_flag_not_run_for_hold_feature_or_when_disabled():
    """Scenario: Only flag features are checked in the background; disabled guard skips all."""
    judge = FakeJudge(FAIL)
    assert await flag(guard(judge), feature="price") is None
    assert await flag(guard(judge, enabled=False)) is None
    assert judge.requests == []


async def test_pending_checks_are_bounded_and_extra_reply_gets_no_judge_request(
    metrics,
):
    """Scenarios: Pending checks are bounded; A skipped check is counted."""
    judge = FakeJudge("hang")
    g = guard(judge, timeout_seconds=30, max_pending=2)
    first = await flag(g)
    second = await flag(g)
    await settle()
    assert len(judge.requests) == 2
    third = await flag(g)
    await settle()
    assert third is None
    assert len(judge.requests) == 2
    assert sample(metrics, "eval_guard_skipped_total", feature="general") == 1
    for task in (first, second):
        task.cancel()


async def test_finished_check_frees_a_pending_slot(metrics):
    """Scenario: Pending checks are bounded only while checks are running."""
    judge = FakeJudge(PASS)
    g = guard(judge, max_pending=1)
    await (await flag(g))
    await settle()
    again = await flag(g)
    assert again is not None
    await again
    assert sample(metrics, "eval_guard_skipped_total", feature="general") == 0


async def test_passing_hold_reply_counts_as_pass(metrics):
    """Scenario: A passing reply counts as pass."""
    await hold(guard(FakeJudge(PASS)), [])
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="price",
            mode="hold",
            outcome="pass",
        )
        == 1
    )


async def test_regenerated_pass_is_counted(metrics):
    """Scenario: A regenerated pass is counted."""
    await hold(guard(FakeJudge(FAIL, PASS)), ["second"])
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="price",
            mode="hold",
            outcome="regenerated_pass",
        )
        == 1
    )
    assert sample(metrics, "eval_guard_decisions_total", outcome="pass") == 0


async def test_safe_answer_is_counted(metrics):
    """Scenario: A safe answer is counted."""
    await hold(guard(FakeJudge(FAIL)), ["second"], feature="cod")
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="cod",
            mode="hold",
            outcome="safe_answer",
        )
        == 1
    )


async def test_hold_guard_error_is_counted(metrics):
    """Scenario: A guard error is counted."""
    await hold(guard(FakeJudge("garbage")), [], feature="stock")
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="stock",
            mode="hold",
            outcome="guard_error",
        )
        == 1
    )


async def test_flag_failure_is_counted(metrics):
    """Scenario: A flag failure is counted."""
    await (await flag(guard(FakeJudge(FAIL))))
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="general",
            mode="flag",
            outcome="fail",
        )
        == 1
    )


async def test_flag_pass_and_error_are_counted(metrics):
    """Scenarios: flag pass counted as pass; flag judge error counted as guard_error."""
    await (await flag(guard(FakeJudge(PASS))))
    await (await flag(guard(FakeJudge("garbage"))))
    assert (
        sample(metrics, "eval_guard_decisions_total", mode="flag", outcome="pass") == 1
    )
    assert (
        sample(
            metrics, "eval_guard_decisions_total", mode="flag", outcome="guard_error"
        )
        == 1
    )


async def test_disabled_guard_records_no_decision(metrics):
    """Scenario: Guard disabled bypasses the judge and records no guard decision."""
    await hold(guard(FakeJudge(FAIL), enabled=False), [])
    assert sample(metrics, "eval_guard_decisions_total") == 0


async def test_judge_latency_is_observed(metrics):
    """Scenario: Judge latency is observed."""
    await hold(guard(FakeJudge(PASS)), [])
    assert (
        sample(
            metrics, "eval_guard_duration_seconds_count", feature="price", mode="hold"
        )
        == 1
    )


async def test_regeneration_latency_is_observed(metrics):
    """Scenario: Regeneration latency is observed."""
    await hold(guard(FakeJudge(FAIL, PASS)), ["second"])
    assert (
        sample(
            metrics,
            "eval_guard_regenerate_duration_seconds_count",
            feature="price",
            mode="hold",
        )
        == 1
    )
    assert (
        sample(
            metrics, "eval_guard_duration_seconds_count", feature="price", mode="hold"
        )
        >= 1
    )


async def test_no_regeneration_observation_for_passing_reply(metrics):
    """Scenario: Regeneration latency is observed only when a reply is regenerated."""
    await hold(guard(FakeJudge(PASS)), [])
    assert sample(metrics, "eval_guard_regenerate_duration_seconds_count") == 0


async def test_replies_are_counted_per_arm(metrics):
    """Scenario: Replies are counted per arm (no arm assigned means control)."""
    svc = service(FakeJudge(PASS), Replier())
    await svc.answer(ShoppingAssistantRequest(message="giá bao nhiêu"))
    await svc.answer(ShoppingAssistantRequest(message="giá bao nhiêu"))
    assert sample(metrics, "eval_assistant_replies_total", arm="control") == 2


async def test_record_reply_increments_the_named_arm(metrics):
    """Scenario: A buyer assigned variant treatment increases eval_assistant_replies_total{arm=treatment}."""
    metrics.record_reply("treatment")
    assert sample(metrics, "eval_assistant_replies_total", arm="treatment") == 1
    assert sample(metrics, "eval_assistant_replies_total", arm="control") == 0


async def test_service_hold_flow_records_decision(metrics):
    """Scenario: A passing reply counts as pass (through the service)."""
    await service(FakeJudge(PASS), Replier()).answer(
        ShoppingAssistantRequest(message="giá bao nhiêu")
    )
    assert (
        sample(
            metrics,
            "eval_guard_decisions_total",
            feature="price",
            mode="hold",
            outcome="pass",
        )
        == 1
    )


async def test_metrics_carry_no_user_label(metrics):
    """Scenario: Metrics carry no user label."""
    judge = FakeJudge(PASS)
    for message in ("giá bao nhiêu", "xin chào"):
        await service(judge, Replier()).answer(
            ShoppingAssistantRequest(message=message, user_id="buyer-123")
        )
    await settle()
    out = metrics.render()
    assert "eval_guard_decisions_total" in out
    assert "buyer-123" not in out
    assert not re.search(r'(user|principal)\w*="', out)


async def test_reply_of_a_treatment_buyer_is_counted_under_treatment(metrics):
    """Scenario: Replies are counted per arm (assigned arm)."""
    svc = ShoppingAssistantService(
        Grounding(),
        Replier(),
        redaction=RedactionPolicy(mode="redacted"),
        arms=make_assigner(Flipt(variant("treatment"))),
    )
    await svc.answer(
        ShoppingAssistantRequest(message="giá bao nhiêu"), principal_id="buyer-1"
    )
    assert sample(metrics, "eval_assistant_replies_total", arm="treatment") == 1
    assert sample(metrics, "eval_assistant_replies_total", arm="control") == 0
