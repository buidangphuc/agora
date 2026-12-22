"""Steps for ai/assistant_guard.feature and the steps shared by the other eval-inline-guard features
(assistant_arms, assistant_synthetic_tag, assistant_metrics)."""

from __future__ import annotations

import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.step_definitions.agr_steps import search_stopped
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

given("team-search is stopped")(search_stopped)

Q = r'"(?P<q>[^"]*)"'


@given("team-ai runs with the assistant guard overlay and the default guard settings")
def overlay_default(world: World) -> None:
    g.apply_env()


@given("a buyer exists")
def buyer_exists(world: World) -> None:
    s.buyer_of(world)


@when(parsers.re(rf"the buyer asks {Q}"))
def ask_plain(world: World, q: str) -> None:
    g.ask_gateway(world, q)


@when(parsers.re(rf'the buyer asks {Q} and the judge script is "(?P<script>[^"]*)"'))
def ask_script(world: World, q: str, script: str) -> None:
    g.ask_gateway(world, q, script=script)


def _last(world: World) -> g.Call:
    return g.bag(world).last


@then("the RPC answers with status OK and a non-empty reply")
def rpc_ok(world: World) -> None:
    c = _last(world)
    assert c.status == 200 and c.code == "ok", (c.status, c.code)
    assert c.reply, c.body


@then(parsers.parse('the reply_text equals the pinned default safe answer of "{feature}"'))
def safe_answer(world: World, feature: str) -> None:
    c = _last(world)
    assert c.status == 200, c.code
    assert c.reply == g.SAFE[feature], c.reply


@then(parsers.parse("the reply_text is the replier's reply number {n:d}"))
def reply_number(world: World, n: int) -> None:
    c = _last(world)
    assert c.status == 200, c.code
    want = g.replier_reply(c, n)
    assert want in c.reply, (c.reply, want)
    other = [m for m in (1, 2) if m != n]
    for m in other:
        try:
            unwanted = g.replier_reply(c, m)
        except AssertionError:
            continue
        assert unwanted not in c.reply or unwanted == want, (c.reply, unwanted)


@then(parsers.parse("the judge received {n:d} requests"))
@then(parsers.parse("the judge received exactly {n:d} requests"))
def judge_count(world: World, n: int) -> None:
    c = _last(world)
    time.sleep(1.5)
    saved = g.bag(world).extra.get("judged_before_reset", {})
    got = len(saved[c.gid] if c.gid in saved else g.judge_requests(c))
    assert got == n, f"the judge received {got} request(s) for {c.gid}, wanted {n}"


@then(parsers.parse("the replier was called exactly {n:d} times"))
def replier_count(world: World, n: int) -> None:
    c = _last(world)
    time.sleep(1.5)
    got = len(g.replier_requests(c))
    assert got == n, f"the replier received {got} request(s) for {c.gid}, wanted {n}"


TRACE = r"the trace (?:of the reply|for the returned request id)"


@then(parsers.re(rf'{TRACE} carries tag "(?P<tag>[^"]+)"'))
def trace_has_tag(world: World, tag: str) -> None:
    c = _last(world)
    assert c.status == 200, f"the RPC failed: {c.code}"
    g.wait_trace(c.request_id, lambda t: tag in t.tags, what=f"a trace tagged {tag!r}")


@then(parsers.re(r'the trace metadata "(?P<key>[^"]+)" equals "(?P<value>[^"]*)"'))
def trace_meta_equals(world: World, key: str, value: str) -> None:
    c = _last(world)
    assert c.status == 200, f"the RPC failed: {c.code}"
    t = g.wait_trace(
        c.request_id, lambda t: str(t.metadata.get(key)) == value, what=f"metadata {key}={value!r}"
    )
    assert str(t.metadata.get(key)) == value, t.metadata


@then(parsers.re(r'the trace metadata "(?P<key>[^"]+)" lists "(?P<item>[^"]+)"'))
def trace_meta_lists(world: World, key: str, item: str) -> None:
    c = _last(world)

    def lists(t: g.Trace) -> bool:
        v = t.metadata.get(key)
        return item in v if isinstance(v, (list, str, dict)) else False

    g.wait_trace(c.request_id, lists, what=f"metadata {key} listing {item!r}")
