"""Steps for ai/assistant_arms.feature (change eval-inline-guard)."""

from __future__ import annotations

import httpx
from pytest_bdd import given, parsers, then, when

from tests.e2e.flows import stop_container
from tests.e2e.flows.flipt_flow import flipt_container, wait_flipt_healthy
from tests.e2e.step_definitions.assistant_guard_steps import *  # noqa: F401,F403
from tests.e2e.support import agr_support as agr
from tests.e2e.support import apr_support as apr
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


def _seed(world: World, split: dict[str, float], attachments: dict[str, str] | None = None) -> None:
    g.registered_cleanup(world)
    g.seed_arm_flag(split, attachments)


@given("the arm flag splits control and treatment 50/50")
def flag_even(world: World) -> None:
    _seed(world, {"control": 50.0, "treatment": 50.0})


@given("the arm flag assigns every buyer to control")
def flag_control(world: World) -> None:
    _seed(world, {"control": 100.0})


@given("the arm flag assigns every buyer to treatment")
def flag_treatment(world: World) -> None:
    _seed(world, {"control": 0.0, "treatment": 100.0})


@given(
    parsers.re(
        r"the treatment variant attachment is '(?P<attachment>.+)' and every buyer gets treatment"
    )
)
def flag_attachment(world: World, attachment: str) -> None:
    g.bag(world).attachment = attachment
    _seed(world, {"control": 0.0, "treatment": 100.0}, {"treatment": attachment})


@given("Flipt is stopped")
def flipt_stopped(world: World) -> None:
    restore = stop_container(flipt_container())

    def _restore() -> None:
        restore()
        wait_flipt_healthy()
        g.delete_arm_flag()

    world.add_cleanup(_restore)


@given(parsers.re(r"(?P<n>\d+) published listings share a unique title word"))
def shared_listings(world: World, n: str) -> None:
    word = "sh" + g.letters(10)
    labels = [f"ig-sh{i}" for i in range(int(n))]
    for i, label in enumerate(labels):
        agr.publish(world, label, f"{word} mẫu {i}", price=100_000 + i, stock=5)
    agr.wait_searchable(world, *labels)
    g.bag(world).extra["shared"] = word


@given(parsers.re(r'the control cards for "(?P<q>[^"]*)" are recorded'))
def record_control_cards(world: World, q: str) -> None:
    g.registered_cleanup(world)
    g.delete_arm_flag()
    import time

    time.sleep(3)
    call = g.ask_gateway(world, q, record=False)
    assert call.status == 200, call.code
    ids = [c.get("listingId") for c in call.cards]
    assert len(ids) >= 2, (
        f"the control path returned {len(ids)} card(s); the scenario needs several"
    )
    g.bag(world).baseline_ids = ids


@when(parsers.parse("the buyer calls ShoppingAssistant {n:d} times"))
def call_n_times(world: World, n: int) -> None:
    tok = s.buyer_of(world).token
    for _ in range(n):
        c = g.ask_gateway(world, "LISTING giá bao nhiêu", token=tok)
        assert c.status == 200, c.code


@when(parsers.parse("{n:d} distinct buyers call ShoppingAssistant"))
def many_buyers(world: World, n: int) -> None:
    tokens = g.register_buyers(world, n)
    calls = g.ask_many(world, tokens, "LISTING giá bao nhiêu")
    assert all(c.status == 200 for c in calls), [c.code for c in calls if c.status != 200][:5]
    g.bag(world).calls.extend(calls)


@when("ShoppingAssistant is called by direct gRPC with no forwarded principal")
def direct_no_principal(world: World) -> None:
    g.ask_direct(world, "LISTING giá bao nhiêu", scopes="")


@then(parsers.parse('the direct call is refused with "{code}"'))
def direct_refused(world: World, code: str) -> None:
    c = g.bag(world).last
    assert c.status != 200 and c.code == code, (c.status, c.code)


@then("no trace is exported for the direct call")
def direct_no_trace(world: World) -> None:
    import time

    c = g.bag(world).last
    time.sleep(g.SETTLE_S)
    assert not apr.fake_ingested(c.gid), f"a trace was exported for {c.gid}"
    assert not g.provider_requests(c), f"the model was called for {c.gid}"


@then(parsers.parse("all {n:d} traces record the same arm"))
def same_arm(world: World, n: int) -> None:
    calls = g.bag(world).calls
    assert len(calls) == n, len(calls)
    arms = g.arms_of([c.request_id for c in calls])
    assert len(set(arms.values())) == 1, sorted(set(arms.values()))


@then(parsers.parse("none of the {n:d} traces contains the buyer's raw principal id"))
def no_raw_id(world: World, n: int) -> None:
    calls = g.bag(world).calls
    assert len(calls) == n
    g.arms_of([c.request_id for c in calls])
    principal = calls[0].principal
    assert principal, "no principal id"
    leaked = apr.fake_ingested(principal)
    assert not leaked, f"{len(leaked)} ingested body(ies) contain the raw principal id"


@then("each arm receives between 35% and 65% of the traces")
def split_ratio(world: World) -> None:
    calls = g.bag(world).calls
    arms = g.arms_of([c.request_id for c in calls], budget_s=240)
    total = len(arms)
    for arm in ("control", "treatment"):
        share = sum(1 for a in arms.values() if a == arm) / total
        assert 0.35 <= share <= 0.65, f"arm {arm} got {share:.0%} of {total} traces"


@then(parsers.parse('the replier model that received the call is "{model}"'))
def replier_model(world: World, model: str) -> None:
    c = g.bag(world).last
    models = {r["model"] for r in g.replier_requests(c)}
    assert model in models, models


@then(parsers.parse("the system prompt was fetched with version {version:d}"))
def prompt_version(world: World, version: int) -> None:
    import time

    deadline = time.monotonic() + 15
    gets: list[dict] = []
    while time.monotonic() < deadline:
        gets = httpx.get(f"{apr.fake_url()}/_prompt_gets", timeout=10).json()["gets"]
        if any(x["query"].get("version") == str(version) for x in gets):
            return
        time.sleep(1)
    raise AssertionError(f"no prompt fetch with version {version}: {gets}")


@then(parsers.parse("the response holds exactly {n:d} product cards"))
def exact_cards(world: World, n: int) -> None:
    c = g.bag(world).last
    assert c.status == 200, c.code
    assert len(c.cards) == n, [x.get("listingId") for x in c.cards]


@then("the response cards equal the recorded control cards")
def control_cards(world: World) -> None:
    b = g.bag(world)
    ids = [c.get("listingId") for c in b.last.cards]
    assert ids == b.baseline_ids, (ids, b.baseline_ids)


@then("the control prompt, model, guard config and retrieval apply")
def control_values(world: World) -> None:
    c = g.bag(world).last
    assert c.status == 200, c.code
    models = {r["model"] for r in g.replier_requests(c)}
    assert models == {"primary"}, models
    assert len(g.wait_provider(c, 1)) == 1, "the default hold guard did not judge the price reply"
    gets = httpx.get(f"{apr.fake_url()}/_prompt_gets", timeout=10).json()["gets"]
    assert not any("version" in x["query"] for x in gets if c.gid in str(x)), gets
