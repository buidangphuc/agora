"""Steps for ai/assistant_guard.feature and the steps shared by the other eval-inline-guard features
(assistant_arms, assistant_synthetic_tag, assistant_metrics)."""

from __future__ import annotations

import json
import re
import statistics
import threading
import time

from pytest_bdd import given, parsers, then, when

from tests.e2e.flows.oic_inv_flow import make_buyer
from tests.e2e.step_definitions.agr_steps import search_stopped
from tests.e2e.support import apr_support as apr
from tests.e2e.support import assistant_guard_support as g
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

given("team-search is stopped")(search_stopped)

Q = r'"(?P<q>[^"]*)"'


@given("team-ai runs with the assistant guard overlay and the default guard settings")
def overlay_default(world: World) -> None:
    g.apply_env()


@given("team-ai runs with the assistant guard overlay and the guard disabled")
def overlay_guard_off(world: World) -> None:
    g.apply_env(E2E_GUARD_ENABLED="false")


@given(
    parsers.re(
        r"team-ai runs with the assistant guard overlay and at most (?P<n>\d+) pending flag checks"
    )
)
def overlay_pending(world: World, n: str) -> None:
    g.apply_env(E2E_GUARD_MAX_PENDING=n, E2E_GUARD_TIMEOUT_MS="6000")


@given("team-ai runs with the assistant guard overlay and Langfuse ingestion unreachable")
def overlay_no_langfuse(world: World) -> None:
    g.apply_env(E2E_LANGFUSE_URL="http://127.0.0.1:9")


@given("a buyer exists")
def buyer_exists(world: World) -> None:
    s.buyer_of(world)


@given(parsers.re(r"(?P<n>\d+) grounded general questions are being judged by a slow judge"))
def slow_pending(world: World, n: str) -> None:
    b = g.bag(world)
    b.extra["skipped_before"] = g.sample(
        g.scrape_text(), "eval_guard_skipped_total", feature="general"
    )
    calls: list[g.Call] = []
    g.ensure_listing(world)

    def one() -> None:
        calls.append(g.ask_gateway(world, g.GENERAL_Q, script="slow4", record=False))

    threads = [threading.Thread(target=one) for _ in range(int(n))]
    for t in threads:
        t.start()
    for t in threads:
        t.join(timeout=60)
    assert len(calls) == int(n) and all(c.status == 200 for c in calls), [c.code for c in calls]
    for c in calls:
        assert g.wait_provider(c, 1), f"the judge never received the check of {c.gid}"


@when(parsers.re(rf"the buyer asks {Q}"))
def ask_plain(world: World, q: str) -> None:
    g.ask_gateway(world, q)


@when(parsers.re(rf'the buyer asks {Q} and the judge script is "(?P<script>[^"]*)"'))
def ask_script(world: World, q: str, script: str) -> None:
    g.ask_gateway(world, q, script=script)


@when(
    parsers.re(
        rf'the buyer asks {Q} with the judge script "(?P<script>[^"]*)" and critique "(?P<crit>[^"]*)"'
    )
)
def ask_script_crit(world: World, q: str, script: str, crit: str) -> None:
    g.ask_gateway(world, q, script=script, crit=crit)


@when(parsers.re(rf"the buyer asks {Q} with the request headers (?P<headers>.+)"))
def ask_headers(world: World, q: str, headers: str) -> None:
    parsed = dict(h.split(": ", 1) for h in re.findall(r'"([^"]+)"', headers))
    g.ask_gateway(world, q, headers=parsed)


@when(
    parsers.re(
        r"(?P<n>\d+) grounded general-feature requests are sent with the guard on and \d+ with the guard off"
    )
)
def latency_runs(world: World, n: str) -> None:
    b = g.bag(world)
    tokens = [s.buyer_of(world).token, *(make_buyer(world).token for _ in range(4))]

    def run(count: int) -> list[float]:
        calls = [
            g.ask_gateway(world, g.GENERAL_Q, token=tokens[i % len(tokens)], record=False)
            for i in range(count)
        ]
        assert all(c.status == 200 for c in calls), sorted({c.code for c in calls})
        return [c.elapsed_s for c in calls]

    run(len(tokens))
    b.extra["on"] = run(int(n))
    b.extra["on_judged"] = len(
        [r for r in apr.fake_requests("gid=") if r["model"] == g.GUARD_JUDGE]
    )
    g.apply_env(E2E_GUARD_ENABLED="false")
    run(len(tokens))
    b.extra["off"] = run(int(n))


def _last(world: World) -> g.Call:
    return g.bag(world).last


def _baseline(world: World, text: str = "LISTING giá bao nhiêu") -> float:
    tok = s.buyer_of(world).token
    runs = [
        g.ask_gateway(world, text, script="pass", token=tok, record=False).elapsed_s
        for _ in range(5)
    ]
    return statistics.median(runs)


@then("the RPC answers with status OK and a non-empty reply")
def rpc_ok(world: World) -> None:
    c = _last(world)
    assert c.status == 200 and c.code == "ok", (c.status, c.code)
    assert c.reply, c.body


@then("the RPC answers with status OK and the unchanged reply")
def rpc_ok_unchanged(world: World) -> None:
    c = _last(world)
    assert c.status == 200, (c.status, c.code)
    assert g.replier_reply(c, 1) in c.reply, (c.reply, g.replier_reply(c, 1))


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


@then(parsers.parse('the second replier input contains "{text}"'))
def second_input(world: World, text: str) -> None:
    c = _last(world)
    rows = g.replier_requests(c)
    assert len(rows) >= 2, f"the replier was called {len(rows)} time(s)"
    assert text in json.dumps(rows[1]["body"], ensure_ascii=False), rows[1]["body"]


@then("the request the judge received does not contain the buyer's principal id")
def judge_no_user(world: World) -> None:
    c = _last(world)
    rows = g.wait_provider(c, 1)
    assert rows, f"the judge never received a request for {c.gid}"
    for row in rows:
        assert c.principal not in str(row["body"]), "the judge request contains the principal id"
        assert c.token not in str(row["body"])


@then("the RPC answers with status OK within the judge budget plus 100 ms")
def within_budget(world: World) -> None:
    c = _last(world)
    assert c.status == 200, c.code
    base = _baseline(world)
    limit = base + g.HOLD_BUDGET_S + 0.1
    assert c.elapsed_s <= limit, f"{c.elapsed_s:.3f}s > baseline {base:.3f}s + 0.9s"


@then("the RPC answers faster than the judge budget")
def faster_than_budget(world: World) -> None:
    c = _last(world)
    assert c.status == 200, c.code
    base = _baseline(world)
    assert c.elapsed_s < base + g.HOLD_BUDGET_S - 0.1, f"{c.elapsed_s:.3f}s vs baseline {base:.3f}s"


@then("the RPC answers within 50 ms of the guard-off latency")
def near_guard_off(world: World) -> None:
    c = _last(world)
    assert c.status == 200, c.code
    tok = s.buyer_of(world).token
    on = [c.elapsed_s] + [
        g.ask_gateway(world, g.GENERAL_Q, script="slow5", token=tok, record=False).elapsed_s
        for _ in range(6)
    ]
    g.bag(world).extra.setdefault("judged_before_reset", {})[c.gid] = g.wait_provider(c, 1)
    g.apply_env(E2E_GUARD_ENABLED="false")
    off = [g.ask_gateway(world, g.GENERAL_Q, token=tok, record=False).elapsed_s for _ in range(7)]
    assert statistics.median(on) <= statistics.median(off) + 0.05, (on, statistics.median(off))


@then("the p95 latency with the guard on is at most the guard-off p95 plus 50 ms")
def p95_within(world: World) -> None:
    b = g.bag(world)
    on, off = g.percentile(b.extra["on"], 0.95), g.percentile(b.extra["off"], 0.95)
    assert on <= off + 0.05, f"p95 on={on * 1000:.0f} ms off={off * 1000:.0f} ms"


TRACE = r"the trace (?:of the reply|for the returned request id)"


@then(parsers.re(rf'{TRACE} carries tag "(?P<tag>[^"]+)"'))
def trace_has_tag(world: World, tag: str) -> None:
    c = _last(world)
    assert c.status == 200, f"the RPC failed: {c.code}"
    g.wait_trace(c.request_id, lambda t: tag in t.tags, what=f"a trace tagged {tag!r}")


@then(parsers.re(rf'{TRACE} does not carry tag "(?P<tag>[^"]+)"'))
def trace_lacks_tag(world: World, tag: str) -> None:
    c = _last(world)
    assert c.status == 200, f"the RPC failed: {c.code}"
    t = g.settled_trace(c.request_id)
    assert tag not in t.tags, sorted(t.tags)


@then(parsers.re(rf'{TRACE} carries exactly (?P<n>\d+) tag starting with "(?P<prefix>[^"]+)"'))
def trace_prefix_count(world: World, n: str, prefix: str) -> None:
    c = _last(world)
    t = g.settled_trace(c.request_id)
    got = sorted(x for x in t.tags if x.startswith(prefix))
    assert len(got) == int(n), got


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


@then(parsers.re(r'the trace metadata "(?P<key>[^"]+)" is empty'))
def trace_meta_empty(world: World, key: str) -> None:
    c = _last(world)
    t = g.settled_trace(c.request_id)
    assert t.metadata.get(key) in (None, "", [], {}), t.metadata.get(key)


CARD_FACT_KEYS = {"listing_id", "title", "price", "currency", "image_url"}


@then("the trace output carries the reply text and the card facts of every returned card")
def trace_output_card_facts(world: World) -> None:
    c = _last(world)
    assert c.status == 200, f"the RPC failed: {c.code}"
    want = sorted(card["listingId"] for card in c.cards)
    assert want, "the reply returned no cards"

    def carries(t: g.Trace) -> bool:
        return any(
            isinstance(o, dict)
            and o.get("answer") == c.reply
            and sorted(card.get("listing_id") for card in o.get("cards") or []) == want
            for o in t.outputs
        )

    t = g.wait_trace(c.request_id, carries, what="an output with the reply and its card facts")
    out = next(o for o in t.outputs if isinstance(o, dict) and o.get("answer") == c.reply)
    by_id = {card["listingId"]: card for card in c.cards}
    for fact in out["cards"]:
        assert set(fact) == CARD_FACT_KEYS, sorted(fact)
        card = by_id[fact["listing_id"]]
        assert fact["title"] == card["title"], (fact, card)
        assert fact["currency"] == card.get("currency", ""), (fact, card)
        assert float(fact["price"]) == float(card.get("price", 0)), (fact, card)


@then('the trace metadata "request_id" equals the response request id')
def trace_request_id(world: World) -> None:
    c = _last(world)
    assert c.request_id, c.body
    t = g.wait_trace(c.request_id)
    assert t.metadata.get("request_id") == c.request_id, t.metadata


@then(parsers.parse('eval_guard_skipped_total for feature "{feature}" increased by {n:d}'))
def skipped_counter(world: World, feature: str, n: int) -> None:
    before = g.bag(world).extra["skipped_before"]
    now = g.wait_sample_delta("eval_guard_skipped_total", before, n, feature=feature)
    assert now - before == n, (before, now)


@then("the guard-on runs reached the judge")
def guard_on_reached_judge(world: World) -> None:
    assert g.bag(world).extra["on_judged"] > 0, "no guard-on request reached the judge"
