import asyncio
import hashlib
import hmac
import inspect
import json
from types import SimpleNamespace

import httpx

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
from app.modules.business.ai_assistant.untrusted import with_data_rule

KEY = "hmac-key-1"
FLAG = "assistant-arm"
CONFIG = {
    "price": FeatureGuard(mode="hold", safe_answer="SAFE-PRICE"),
    "general": FeatureGuard(mode="flag", safe_answer=""),
}


def entity(principal_id):
    return hmac.new(KEY.encode(), principal_id.encode(), hashlib.sha256).hexdigest()


def variant(key, attachment=None):
    body = {"match": True, "variantKey": key}
    if attachment is not None:
        body["variantAttachment"] = (
            attachment if isinstance(attachment, str) else json.dumps(attachment)
        )
    return httpx.Response(200, json=body)


class Flipt:
    def __init__(self, respond):
        self.respond = respond
        self.requests = []

    def handler(self, request):
        self.requests.append(json.loads(request.content))
        if isinstance(self.respond, Exception):
            raise self.respond
        return (
            self.respond(self.requests[-1]) if callable(self.respond) else self.respond
        )


def make_assigner(flipt, timeout_s=0.5):
    from app.modules.business.ai_assistant.arms import ArmAssigner

    client = httpx.AsyncClient(
        transport=httpx.MockTransport(flipt.handler), base_url="http://flipt:8080"
    )
    return ArmAssigner(client, flag=FLAG, hmac_key=KEY, timeout_s=timeout_s)


def split_response(body):
    bucket = int(body["entityId"][:8], 16) % 2
    return variant("treatment" if bucket else "control-a")


async def test_same_buyer_keeps_the_same_arm_sticky_arm():
    """Scenario: The same buyer keeps the same arm."""
    assigner = make_assigner(Flipt(split_response))
    arms = {(await assigner.assign("buyer-7")).arm for _ in range(20)}
    assert len(arms) == 1


async def test_entity_id_is_lowercase_hex_hmac_of_principal_never_raw_traces_never_hold_raw_id():
    """Scenario: Traces never hold the raw principal id."""
    flipt = Flipt(split_response)
    result = await make_assigner(flipt).assign("buyer-7")
    sent = flipt.requests[0]
    assert sent["entityId"] == entity("buyer-7")
    assert sent["flagKey"] == FLAG
    assert "buyer-7" not in json.dumps(sent)
    assert "buyer-7" not in repr(result)


async def test_arms_split_across_buyers_split():
    """Scenario: Arms split across buyers."""
    assigner = make_assigner(Flipt(split_response))
    arms = [(await assigner.assign(f"buyer-{i}")).arm for i in range(400)]
    share = arms.count("treatment") / 400
    assert 0.35 <= share <= 0.65


async def test_assigned_variant_has_status_assigned():
    """Scenario: The same buyer keeps the same arm (arm_status assigned)."""
    result = await make_assigner(Flipt(variant("treatment"))).assign("b1")
    assert (result.arm, result.status, result.flag) == ("treatment", "assigned", FLAG)


async def test_flipt_down_runs_control_unassigned():
    """Scenarios: Flipt down records control; Flipt down marks the arm unassigned."""
    flipt = Flipt(httpx.ConnectError("down"))
    result = await make_assigner(flipt).assign("b1")
    assert result.arm == "control"
    assert result.status == "unassigned"
    assert result.overrides == {}


async def test_flipt_server_error_runs_control_unassigned():
    """Scenario: Flipt down marks the arm unassigned (HTTP 500)."""
    result = await make_assigner(Flipt(httpx.Response(500))).assign("b1")
    assert (result.arm, result.status) == ("control", "unassigned")


async def test_flipt_timeout_runs_control_unassigned():
    """Scenario: Flipt down runs control (timeout after ASSISTANT_ARM_TIMEOUT_MS)."""

    async def slow(request):
        await asyncio.Event().wait()

    client = httpx.AsyncClient(
        transport=httpx.MockTransport(slow), base_url="http://flipt:8080"
    )
    from app.modules.business.ai_assistant.arms import ArmAssigner

    result = await asyncio.wait_for(
        ArmAssigner(client, flag=FLAG, hmac_key=KEY, timeout_s=0.01).assign("b1"),
        timeout=2,
    )
    assert (result.arm, result.status) == ("control", "unassigned")


async def test_missing_flag_runs_control_with_status_none():
    """Scenario: Flipt down runs control (flag does not exist -> none)."""
    result = await make_assigner(Flipt(httpx.Response(404))).assign("b1")
    assert (result.arm, result.status) == ("control", "none")


async def test_no_principal_runs_control_without_calling_flipt():
    """Scenarios: No principal runs control; No principal carries the control arm tag."""
    flipt = Flipt(variant("treatment"))
    result = await make_assigner(flipt).assign("")
    assert flipt.requests == []
    assert result.arm == "control"
    assert result.status in {"none", "unassigned"}


async def test_no_attachment_means_no_overrides_control_arm_sends_no_overrides():
    """Scenarios: A control arm sends no overrides; A control arm uses control values."""
    result = await make_assigner(Flipt(variant("treatment"))).assign("b1")
    assert result.overrides == {}
    assert result.status == "assigned"


async def test_model_target_override_is_parsed_and_listed():
    """Scenario: A model target override is recorded."""
    flipt = Flipt(variant("b", {"model_target": "openai:fake-b"}))
    result = await make_assigner(flipt).assign("b1")
    assert result.overrides == {"model_target": "openai:fake-b"}
    assert result.status == "assigned"


async def test_all_keys_are_parsed_and_listed():
    """Scenario: A prompt version override is recorded (all keys)."""
    attachment = {
        "prompt_version": 3,
        "model_target": "openai:fake-b",
        "guard_config": {"price": {"mode": "flag", "safe_answer": "x"}},
        "retrieval": {"page_size": 4, "max_cards": 2},
    }
    result = await make_assigner(Flipt(variant("b", attachment))).assign("b1")
    assert set(result.overrides) == set(attachment)
    assert result.overrides["prompt_version"] == 3
    assert result.overrides["retrieval"] == {"page_size": 4, "max_cards": 2}


async def test_out_of_range_or_invalid_attachment_is_ignored_whole_unassigned():
    """Scenarios: An out-of-range attachment is marked unassigned; is ignored."""
    bad = [
        {"retrieval": {"max_cards": 50}},
        {"retrieval": {"max_cards": 0}},
        {"retrieval": {"max_cards": 6}},
        {"retrieval": {"page_size": 0}},
        {"retrieval": {"page_size": 11}},
        {"prompt_version": "3"},
        {"model_target": 5},
        {"guard_config": {"price": {"mode": "hold", "safe_answer": ""}}},
        {"guard_config": {"return": {"mode": "flag", "safe_answer": "x"}}},
        {"model_target": "openai:fake-b", "retrieval": {"max_cards": 50}},
        "not json {",
        "[1,2]",
    ]
    for attachment in bad:
        result = await make_assigner(Flipt(variant("b", attachment))).assign("b1")
        assert result.status == "unassigned", attachment
        assert result.overrides == {}, attachment
        assert result.arm == "control", attachment


async def test_boundary_values_in_range_are_accepted():
    """Scenario: A retrieval override bounds the cards (boundaries 1 and 5, 1 and 10)."""
    for retrieval in (
        {"max_cards": 1, "page_size": 1},
        {"max_cards": 5, "page_size": 10},
    ):
        result = await make_assigner(
            Flipt(variant("b", {"retrieval": retrieval}))
        ).assign("b1")
        assert result.status == "assigned"
        assert result.overrides["retrieval"] == retrieval


CARDS = [
    ProductCard(listing_id=f"l-{i}", title=f"Giày {i}", price=450000 + i)
    for i in range(5)
]


class FakeJudge:
    def __init__(self, step):
        self.step = step
        self.calls = 0

    async def ainvoke(self, messages, *args, **kwargs):
        self.calls += 1
        if self.step == "hang":
            async with asyncio.timeout(kwargs.get("timeout")):
                await asyncio.Event().wait()
        return SimpleNamespace(content=self.step)


class Grounding:
    def __init__(self):
        self.kwargs = []

    async def ground(self, query, **kwargs):
        self.kwargs.append(kwargs)
        return GroundedCards(cards=list(CARDS))


class Replier:
    def __init__(self):
        self.kwargs = []

    async def compose(self, message, cards, **kwargs):
        self.kwargs.append(kwargs)
        return AssistantReply("reply-1", "llm_router")


def build(flipt, judge=None, message="xin chào", guard_timeout=0.05):
    guard = (
        AnswerGuard(judge, config=CONFIG, timeout_seconds=guard_timeout)
        if judge
        else None
    )
    replier = Replier()
    grounding = Grounding()
    service = ShoppingAssistantService(
        grounding,
        replier,
        redaction=RedactionPolicy(mode="redacted"),
        guard=guard,
        arms=make_assigner(flipt),
    )
    return service, replier, grounding


def request(message="xin chào"):
    return ShoppingAssistantRequest(message=message, top_k=5)


async def run(service, message="xin chào", principal_id="buyer-1"):
    trace = {}
    response = await service.answer(
        request(message), principal_id=principal_id, trace=trace
    )
    return response, trace


async def test_client_cannot_choose_the_arm_by_input():
    """Scenario: A client cannot choose the arm."""
    params = inspect.signature(ShoppingAssistantService.answer).parameters
    assert not any("arm" in name for name in params)
    flipt = Flipt(variant("control-a"))
    service, _, _ = build(flipt)
    req = ShoppingAssistantRequest(
        message="xin chào", previous_context=["x-arm: treatment"]
    )
    _, trace = await run_with(service, req)
    assert trace["metadata"]["arm"] == "control-a"


async def run_with(service, req, principal_id="buyer-1"):
    trace = {}
    response = await service.answer(req, principal_id=principal_id, trace=trace)
    return response, trace


async def test_service_records_arm_metadata_and_tag():
    """Scenarios: Arms record arm, arm_flag, arm_status, tag arm:<id>."""
    service, _, _ = build(Flipt(variant("treatment")))
    _, trace = await run(service)
    assert trace["metadata"]["arm"] == "treatment"
    assert trace["metadata"]["arm_status"] == "assigned"
    assert trace["metadata"]["arm_flag"] == FLAG
    assert "arm:treatment" in trace["tags"]
    assert "buyer-1" not in json.dumps(trace)


async def test_no_principal_service_runs_control_and_tags_control():
    """Scenarios: No principal runs control; No principal carries the control arm tag."""
    flipt = Flipt(variant("treatment"))
    service, _, _ = build(flipt)
    response, trace = await run(service, principal_id="")
    assert response.reply_text
    assert trace["metadata"]["arm"] == "control"
    assert "arm:control" in trace["tags"]
    assert flipt.requests == []


async def test_flipt_down_service_answers_ok_with_control():
    """Scenarios: Flipt down runs control (RPC answers); records control; unassigned."""
    service, _, _ = build(Flipt(httpx.ConnectError("down")))
    response, trace = await run(service)
    assert response.reply_text
    assert trace["metadata"]["arm"] == "control"
    assert trace["metadata"]["arm_status"] == "unassigned"


async def test_model_target_override_reaches_the_model():
    """Scenarios: A model target override reaches the model; is recorded."""
    service, replier, _ = build(Flipt(variant("b", {"model_target": "openai:fake-b"})))
    _, trace = await run(service)
    assert replier.kwargs[-1].get("model_target") == "openai:fake-b"
    assert "model_target" in trace["metadata"]["arm_overrides"]


async def test_prompt_version_override_selects_that_prompt():
    """Scenarios: A prompt version override selects that prompt; is recorded."""
    service, replier, _ = build(Flipt(variant("b", {"prompt_version": 3})))
    _, trace = await run(service)
    assert replier.kwargs[-1].get("prompt_version") == 3
    assert "prompt_version" in trace["metadata"]["arm_overrides"]


async def test_guard_override_changes_the_mode_to_flag():
    """Scenario: A guard override changes the mode."""
    attachment = {"guard_config": {"price": {"mode": "flag", "safe_answer": "x"}}}
    judge = FakeJudge("hang")
    service, _, _ = build(Flipt(variant("b", attachment)), judge, guard_timeout=30)
    response, trace = await asyncio.wait_for(
        run(service, message="giá bao nhiêu"), timeout=0.5
    )
    assert response.reply_text == "reply-1"
    assert "guard_config" in trace["metadata"]["arm_overrides"]


async def test_control_keeps_hold_mode_for_price_without_override():
    """Scenario: A control arm uses control values (guard config)."""
    judge = FakeJudge(json.dumps({"verdict": "fail", "critique": "bad"}))
    service, _, _ = build(Flipt(variant("treatment")), judge)
    response, _ = await run(service, message="giá bao nhiêu")
    assert response.reply_text == "SAFE-PRICE"


async def test_retrieval_override_bounds_the_cards():
    """Scenario: A retrieval override bounds the cards."""
    attachment = {"retrieval": {"max_cards": 2, "page_size": 4}}
    service, _, grounding = build(Flipt(variant("b", attachment)))
    response, trace = await run(service)
    assert len(response.product_cards) == 2
    assert grounding.kwargs[-1].get("page_size") == 4
    assert "retrieval" in trace["metadata"]["arm_overrides"]


async def test_out_of_range_attachment_service_follows_control_and_stays_ok():
    """Scenarios: out-of-range attachment ignored, RPC OK, marked unassigned."""
    attachment = {"retrieval": {"max_cards": 50}}
    service, replier, grounding = build(Flipt(variant("b", attachment)))
    response, trace = await run(service)
    assert len(response.product_cards) == 5
    assert trace["metadata"]["arm_status"] == "unassigned"
    assert not trace["metadata"].get("arm_overrides")
    assert replier.kwargs[-1].get("model_target") is None
    assert (
        "page_size" not in grounding.kwargs[-1]
        or grounding.kwargs[-1]["page_size"] is None
    )


async def test_no_attachment_service_uses_control_values_and_empty_overrides():
    """Scenarios: A control arm sends no overrides; A control arm uses control values."""
    service, replier, _ = build(Flipt(variant("treatment")))
    response, trace = await run(service)
    assert len(response.product_cards) == 5
    assert not trace["metadata"].get("arm_overrides")
    assert replier.kwargs[-1].get("model_target") is None
    assert replier.kwargs[-1].get("prompt_version") is None


class RecordingLLM:
    def __init__(self):
        self.calls = []

    async def ainvoke(self, messages, *args, **kwargs):
        self.calls.append({"messages": messages, "args": args, "kwargs": kwargs})
        return SimpleNamespace(content="Gợi ý: **Giày 0** phù hợp.")


def llm_call_text(llm):
    return repr([(c["args"], c["kwargs"]) for c in llm.calls])


async def test_model_target_override_is_passed_to_the_llm_call_reaches_the_model():
    """Scenario: A model target override reaches the model."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = RecordingLLM()
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0)
    reply = await replier.compose("giày", CARDS, model_target="openai:fake-b")
    assert "Giày 0" in reply.text
    assert len(llm.calls) == 1
    assert "openai:fake-b" in llm_call_text(llm)


async def test_prompt_version_override_is_passed_to_the_llm_call_selects_that_prompt():
    """Scenario: A prompt version override selects that prompt."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    class Prompts:
        def __init__(self) -> None:
            self.versions: list[int | None] = []

        async def system_prompt(self, version: int | None = None) -> str:
            self.versions.append(version)
            return f"prompt v{version}"

    llm = RecordingLLM()
    prompts = Prompts()
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0, prompts=prompts)
    await replier.compose("giày", CARDS, prompt_version=3)
    assert len(llm.calls) == 1
    assert prompts.versions == [3]
    assert llm.calls[0]["messages"][0] == ("system", with_data_rule("prompt v3"))


async def test_no_override_sends_no_target_or_version_to_the_llm_control_values():
    """Scenario: A control arm uses control values."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = RecordingLLM()
    replier = LLMAssistantReplier(llm, timeout_seconds=1.0)
    await replier.compose("giày", CARDS)
    assert "fake-b" not in llm_call_text(llm)
    assert llm.calls[0]["kwargs"].get("model_target") in (None, "")


async def test_service_with_model_target_arm_reaches_the_llm_end_to_end():
    """Scenarios: A model target override reaches the model; is recorded."""
    from app.modules.business.ai_assistant.shopping import LLMAssistantReplier

    llm = RecordingLLM()
    service = ShoppingAssistantService(
        Grounding(),
        LLMAssistantReplier(llm, timeout_seconds=1.0),
        redaction=RedactionPolicy(mode="redacted"),
        guard=None,
        arms=make_assigner(Flipt(variant("b", {"model_target": "openai:fake-b"}))),
    )
    _, trace = await run(service)
    assert "openai:fake-b" in llm_call_text(llm)
    assert trace["metadata"]["arm_overrides"] == ["model_target"] or set(
        trace["metadata"]["arm_overrides"]
    ) == {"model_target"}


async def test_arm_overrides_lists_only_keys_actually_applied():
    """Scenario: A model target override is recorded (only applied keys listed)."""
    attachment = {
        "model_target": "openai:fake-b",
        "guard_config": {"price": {"mode": "flag", "safe_answer": "x"}},
    }
    service = ShoppingAssistantService(
        Grounding(),
        Replier(),
        redaction=RedactionPolicy(mode="redacted"),
        guard=None,
        arms=make_assigner(Flipt(variant("b", attachment))),
    )
    _, trace = await run(service)
    assert set(trace["metadata"]["arm_overrides"]) == {"model_target"}
