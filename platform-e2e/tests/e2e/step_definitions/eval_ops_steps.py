from __future__ import annotations

import hashlib
import re
from datetime import datetime, timedelta, timezone

from pytest_bdd import parsers, step, then

from tests.e2e.support import erasure_events_support as eev
from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_langfuse as elf
from tests.e2e.support import eval_stack as st
from tests.e2e.support import plp_stack as stack

from .eval_behaviour_steps import *  # noqa: F403
from .eval_behaviour_steps import row
from .eval_common_steps import *  # noqa: F403
from .eval_controls_steps import *  # noqa: F403
from .eval_covert_steps import *  # noqa: F403
from .eval_covert_steps import replies, send, users
from .eval_judges_steps import *  # noqa: F403
from .eval_labeling_steps import *  # noqa: F403

VIEWS = (
    "l1_pass_rate",
    "judge_pass_rate",
    "judge_human_agreement",
    "labeler_reliability",
    "ab_arm_metrics",
)
PINNED = {
    "l1_pass_rate": ["ts", "feature", "scenario", "passed", "total"],
    "judge_pass_rate": ["ts", "judge", "criterion", "passed", "total"],
    "judge_human_agreement": ["ts", "judge", "fail_precision", "fail_recall", "n_traces"],
    "labeler_reliability": [
        "ts", "labeler_pseudonym", "gold_accuracy", "self_consistency", "kappa", "n_labels", "weight",
    ],
    "ab_arm_metrics": [
        "arm", "day", "replies", "card_click_rate", "add_to_cart_rate", "error_rate", "p95_latency_ms", "token_cost",
    ],
}  # fmt: skip
TABLES = (
    "eval_trace_snapshots eval_batches eval_items eval_judge_scores eval_tasks eval_labels eval_writebacks "
    "eval_review_items eval_buyer_feedback eval_behaviour eval_ab_daily eval_l1_runs"
).split()
DENIED = re.compile(
    r"permission denied|cannot (insert|update|delete)|is not a table|not a base table|cannot truncate"
)


@step(
    parsers.re(
        r'"(?P<who>[^"]+)" records run "(?P<run>[^"]*)" commit "(?P<c>[^"]*)" suite "(?P<suite>[^"]*)" with feature '
        r'"(?P<f>[^"]*)" passed (?P<p>-?\d+) of (?P<t>-?\d+) and tolerated rate (?P<r>-?[\d.]+)'
    )
)
def when_record_run(ev, who, run, c, suite, f, p, t, r):
    body = {
        "runId": run,
        "commitSha": c,
        "suite": suite,
        "results": [
            {"feature": f, "passed": int(p), "total": int(t), "toleratedFailureRate": float(r)}
        ],
    }
    ev.call(g.ADMIN, "RecordEvalRun", body, who)


@then(
    parsers.re(
        r'the run history view shows (?P<p>\d+) passed of (?P<t>\d+) for feature "(?P<f>[^"]+)"'
    )
)
def then_run_view(ev, p, t, f):
    ok = st.wait_until(
        lambda: st.eval_ro_rows(
            f"SELECT passed, total FROM eval_dash.l1_pass_rate WHERE feature = {st.sql_lit(f)}"
        )
        == [[p, t]],
        30,
        2,
    )
    assert ok, st.eval_ro_rows("SELECT feature, passed, total FROM eval_dash.l1_pass_rate")


@then(parsers.re(r'the metric eval_l1_pass_rate for feature "(?P<f>[^"]+)" is (?P<v>[\d.]+)'))
def then_l1_metric(ev, f, v):
    ok = st.wait_until(lambda: st.metric("eval_l1_pass_rate", feature=f) == float(v), 30, 2)
    assert ok, st.metric("eval_l1_pass_rate", feature=f)


@then(parsers.re(r"exactly one run row exists and it holds (?P<p>\d+) passed of (?P<t>\d+)"))
def then_one_run(ev, p, t):
    assert st.count("eval_l1_runs") == 1
    assert st.eval_ro_rows("SELECT passed, total FROM eval_dash.l1_pass_rate") == [[p, t]]


@then("no run row exists")
def then_no_run(ev):
    assert st.count("eval_l1_runs") == 0


@step("the blind batch label counter is noted")
def given_label_counter(ev):
    ev.vars["labels"] = st.metric("eval_labels_total", mode="blind", source="batch") or 0.0


@then(parsers.re(r"within (?P<s>\d+) seconds the blind batch label counter has increased by 1"))
def then_label_counter(ev, s):
    def now():
        return st.metric("eval_labels_total", mode="blind", source="batch") or 0.0

    assert st.wait_until(
        lambda: now() > ev.vars["labels"], float(s), 2
    ), "eval_labels_total did not move"
    assert now() - ev.vars["labels"] == 1.0


@then("the scraped metrics contain no labeller id, user id, HMAC user id, trace id or request id")
def then_metrics_clean(ev):
    text = st.scrape_text()
    needles = [p.id for p in ev.principals.values() if p.id]
    needles += [u["id"] for u in users(ev).values()]
    needles += [s.hmac_user for s in ev.seeds if s.hmac_user]
    needles += [s.trace_id for s in ev.seeds] + [s.request_id for s in ev.seeds]
    for needle in needles:
        assert needle not in text, f"/metrics exposes {needle!r}"


@then("the health endpoint reports serving")
def then_health(ev):
    status = g.health_status()
    assert status == "SERVING", status


@then("eval_db holds the migrated tables")
def then_tables(ev):
    have = {r[0] for r in st.rows("SELECT tablename FROM pg_tables WHERE schemaname = 'public'")}
    missing = [t for t in TABLES if t not in have]
    assert not missing, f"missing tables {missing}"


def view_defs() -> dict[str, str]:
    out = {}
    for v in VIEWS:
        out[v] = st.scalar(f"SELECT pg_get_viewdef('eval_dash.{v}'::regclass)")
    return out


def recreate_and_migrate(env: dict[str, str]) -> None:
    stack.docker("stop", st.eval_container(), timeout=120)
    st.psql("DROP DATABASE IF EXISTS eval_db WITH (FORCE)", db="postgres")
    st.psql("CREATE DATABASE eval_db OWNER eval_svc", db="postgres")
    done = st.compose_run_migrate(env)
    assert done.returncode == 0, done.stderr[-400:]


@step("the eval database is recreated empty and the migrations are run")
def given_recreated(ev):
    def restart():
        stack.docker("start", st.eval_container(), timeout=120)

    ev.world.add_cleanup(restart)
    recreate_and_migrate({})
    ev.vars["defs"] = view_defs()


@then(
    "schema eval_dash holds exactly the views l1_pass_rate, judge_pass_rate, judge_human_agreement, "
    "labeler_reliability and ab_arm_metrics"
)
def then_exact_views(ev):
    rel = st.rows(
        "SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace "
        "WHERE n.nspname = 'eval_dash' AND c.relkind IN ('r','v','m','p','f') ORDER BY 1"
    )
    assert [r[0] for r in rel] == sorted(VIEWS), rel
    kinds = st.rows(
        "SELECT table_name FROM information_schema.views WHERE table_schema = 'eval_dash' ORDER BY 1"
    )
    assert [r[0] for r in kinds] == sorted(VIEWS)


@then("role eval_ro exists")
def then_role(ev):
    assert st.scalar("SELECT count(*) FROM pg_roles WHERE rolname = 'eval_ro'") == "1"


@step("the migrations are run again")
def when_migrate_again(ev):
    ev.vars["rerun"] = st.compose_run_migrate({})


@then("the migration succeeds and the views are unchanged")
def then_unchanged(ev):
    assert ev.vars["rerun"].returncode == 0, ev.vars["rerun"].stderr[-400:]
    assert view_defs() == ev.vars["defs"]


@then("role eval_ro is denied SELECT on eval_labels, eval_items, eval_tasks and eval_review_items")
def then_denied_select(ev):
    for table in ("eval_labels", "eval_items", "eval_tasks", "eval_review_items"):
        done = st.eval_ro_try(f"SELECT 1 FROM public.{table} LIMIT 1")
        assert done.returncode != 0 and "permission denied" in done.stderr, (
            table,
            done.stderr,
            done.stdout,
        )


@then("role eval_ro can SELECT from each of the five eval_dash views")
def then_views_select(ev):
    for v in VIEWS:
        done = st.eval_ro_try(f"SELECT * FROM eval_dash.{v} LIMIT 1")
        assert done.returncode == 0, (v, done.stderr)


@then("role eval_ro cannot INSERT, UPDATE, DELETE, TRUNCATE or CREATE TABLE and no row changes")
def then_no_write(ev):
    before = {t: st.count(t) for t in ("eval_trace_snapshots", "eval_labels", "eval_batches")}
    statements = [
        "INSERT INTO public.eval_labels DEFAULT VALUES",
        "UPDATE public.eval_trace_snapshots SET feature = 'x'",
        "DELETE FROM public.eval_trace_snapshots",
        "TRUNCATE public.eval_trace_snapshots",
        "CREATE TABLE public.eval_ro_probe (a int)",
        "CREATE TABLE eval_dash.eval_ro_probe (a int)",
        "INSERT INTO eval_dash.l1_pass_rate DEFAULT VALUES",
        "UPDATE eval_dash.l1_pass_rate SET passed = 0",
        "DELETE FROM eval_dash.l1_pass_rate",
        "TRUNCATE eval_dash.l1_pass_rate",
    ]
    for sql in statements:
        done = st.eval_ro_try(sql)
        assert done.returncode != 0 and DENIED.search(done.stderr), (sql, done.stderr, done.stdout)
    for sql in statements[:4]:
        assert "permission denied" in st.eval_ro_try(sql).stderr, sql
    assert {t: st.count(t) for t in before} == before
    assert st.scalar("SELECT count(*) FROM pg_tables WHERE tablename = 'eval_ro_probe'") == "0"


def reliability_rows():
    return st.eval_ro_rows(
        "SELECT labeler_pseudonym, gold_accuracy, v::text FROM eval_dash.labeler_reliability v"
    )


@then(
    parsers.re(
        r'the reliability view shows the pseudonym of "(?P<who>[^"]+)" and no identity user id'
    )
)
def then_pseudonym_view(ev, who):
    pseudo = st.pseudonym_of(ev.principal(who).id)
    ok = st.wait_until(lambda: pseudo in {r[0] for r in reliability_rows()}, 60, 2)
    assert ok, f"{pseudo} not in {reliability_rows()}"
    for r in reliability_rows():
        for p in ev.principals.values():
            assert p.id not in "|".join(r), f"view leaks {p.id}"


@step(parsers.re(r'UserErased arrives for "(?P<who>[^"]+)"'))
def when_erased(ev, who):
    uid = ev.principal(who).id if who in ev.principals else users(ev)[who]["id"]
    roles = ("labeler",) if who.startswith(("labeler", "labeller")) else ("buyer",)
    eev.publish_user_erased(uid, roles=roles)


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds the reliability view no longer holds the pseudonym of "(?P<who>[^"]+)" and shows "erased"'
    )
)
def then_pseudonym_erased(ev, s, who):
    uid = ev.principal(who).id
    pseudo = st.pseudonym_of(uid)
    full = st.hmac_hex(st.PSEUDONYM_KEY, uid)

    def gone():
        rows = reliability_rows()
        return "erased" in {r[0] for r in rows} and pseudo not in {r[0] for r in rows}

    assert st.wait_until(gone, float(s), 2), reliability_rows()
    for r in reliability_rows():
        assert pseudo not in "|".join(r) and full not in "|".join(r)


@then(
    parsers.re(
        r"within (?P<s>\d+) seconds the reliability view holds two separate erased rows with their own figures"
    )
)
def then_two_erased(ev, s):
    def ok():
        rows = reliability_rows()
        return [r[0] for r in rows].count("erased") == 2

    assert st.wait_until(ok, float(s), 2), reliability_rows()
    figures = sorted(float(r[1]) for r in reliability_rows() if r[0] == "erased")
    assert figures == [0.5, 1.0], figures


def can_login(password: str) -> bool:
    return st.eval_ro_try("SELECT 1", password).returncode == 0


@then(
    parsers.re(r'role eval_ro logs in with "(?P<ok>[^"]+)" and is rejected with "(?P<bad>[^"]+)"')
)
def then_login(ev, ok, bad):
    assert can_login(ok), f"eval_ro could not log in with {ok!r}"
    assert not can_login(bad), f"eval_ro logged in with {bad!r}"


@step(parsers.re(r'the migrations are run with EVAL_RO_PASSWORD "(?P<pw>[^"]+)"'))
def when_migrate_password(ev, pw):
    def restore():
        recreate_and_migrate({})
        stack.docker("start", st.eval_container(), timeout=120)

    ev.world.add_cleanup(restore)
    recreate_and_migrate({"EVAL_RO_PASSWORD": pw})


@step(
    parsers.re(
        r'consenting buyers "(?P<a>[^"]+)" and "(?P<b>[^"]+)" own 100 real replies in arm "(?P<arm>[^"]+)" with latencies '
        r"1 to 100 ms, 5 guard errors and token cost 0.002"
    )
)
def given_guardrail_replies(ev, a, b, arm):
    for name in (a, b):
        user = st.register_buyer(True)
        ev.set_principal(name, g.buyer(user["id"]))
        users(ev)[name] = user
    entries, seeds = [], []
    for i in range(1, 101):
        name = (a, b)[i % 2]
        s = ev.seed(
            1,
            scenario=None,
            synthetic=False,
            arm=arm,
            hmac_user=st.hmac_user_of(users(ev)[name]["id"]),
            label="GR",
            latency_ms=i,
            token_cost=0.002,
            extra_tags=("guard_error",) if i <= 5 else (),
            wait=False,
        )[0]
        entries.append((name, s))
        seeds.append(s)
    ev.wait_snapshotted(seeds, 300)
    ev.vars["arms"] = {arm: entries}


@then(
    "the arm view column list is exactly arm, day, replies, card_click_rate, add_to_cart_rate, error_rate, "
    "p95_latency_ms, token_cost"
)
def then_arm_columns(ev):
    got = st.eval_ro_rows(
        "SELECT column_name FROM information_schema.columns WHERE table_schema = 'eval_dash' "
        "AND table_name = 'ab_arm_metrics' ORDER BY ordinal_position"
    )
    assert [r[0] for r in got] == PINNED["ab_arm_metrics"], got


@then(
    parsers.re(
        r'within (?P<s>\d+) seconds the arm view row of "(?P<arm>[^"]+)" holds (?P<n>\d+), (?P<c>[\d.]+), (?P<t>[\d.]+), '
        r"(?P<e>[\d.]+), (?P<p>\d+) and (?P<k>[\d.]+)"
    )
)
def then_arm_row(ev, s, arm, n, c, t, e, p, k):
    def fetch():
        got = st.eval_ro_rows(
            "SELECT replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost "
            f"FROM eval_dash.ab_arm_metrics WHERE arm = {st.sql_lit(arm)} AND day = {st.sql_lit(ev.day.isoformat())}"
        )
        return got[0] if got else None

    def matches():
        r = fetch()
        if not r or "" in r:
            return False
        want = [float(n), float(c), float(t), float(e), float(p), float(k)]
        return all(abs(float(x) - y) < 1e-6 for x, y in zip(r, want, strict=True))

    assert st.wait_until(matches, float(s), 4), f"arm view row was {fetch()}"


@then("the view columns equal the pinned lists with ts as timestamptz")
def then_view_columns(ev):
    for view in ("l1_pass_rate", "judge_pass_rate", "judge_human_agreement", "labeler_reliability"):
        got = st.eval_ro_rows(
            "SELECT column_name, data_type FROM information_schema.columns WHERE table_schema = 'eval_dash' "
            f"AND table_name = '{view}' ORDER BY ordinal_position"
        )
        assert [r[0] for r in got] == PINNED[view], (view, got)
        assert dict(got)["ts"] == "timestamp with time zone", (view, got)


@then("within 180 seconds the dashboard views reflect the stored data")
def then_dashboard(ev):
    def probe():
        try:
            l1 = st.eval_ro_rows(
                "SELECT passed, total FROM eval_dash.l1_pass_rate WHERE feature = 'price'"
            )
            agr = st.eval_ro_rows(
                "SELECT fail_precision, fail_recall, n_traces FROM eval_dash.judge_human_agreement WHERE judge = 'relevance'"
            )
            jpr = st.eval_ro_rows(
                "SELECT sum(passed), sum(total) FROM eval_dash.judge_pass_rate WHERE judge = 'relevance'"
            )
            arm = st.eval_ro_rows(
                "SELECT card_click_rate FROM eval_dash.ab_arm_metrics WHERE arm = 'A' "
                f"AND day = {st.sql_lit(ev.day.isoformat())}"
            )
        except Exception:
            return False
        return (
            l1 == [["18", "20"]]
            and len(agr) >= 1
            and abs(float(agr[0][0]) - 1.0) < 1e-6
            and abs(float(agr[0][1]) - 1.0) < 1e-6
            and int(agr[0][2]) == 4
            and jpr == [["2", "4"]]
            and arm
            and abs(float(arm[0][0]) - 0.2) < 1e-6
        )

    assert st.wait_until(probe, 180, 4), "the eval_dash views never reflected the stored data"


@step("a real trace aged 91 days is snapshotted")
def given_aged(ev):
    when = datetime.now(timezone.utc) - timedelta(days=91)
    ev.seed(
        1,
        scenario=None,
        synthetic=False,
        hmac_user=st.hmac_user_of("retention-user"),
        ts=when,
        label="RET",
    )


@step("the human score of the trace is present in Langfuse")
def given_score_present(ev):
    elf.wait_scores(
        ev.seeds[0].trace_id,
        lambda sc: any(x["name"] == "human_relevance" for x in sc),
        90,
        "score",
    )
    assert (
        st.count("eval_labels") == 1
        and st.count("eval_items") >= 1
        and st.count("eval_trace_snapshots") == 1
    )


@step("team-eval is restarted with a real label retention of 90 days")
def when_restart_retention(ev):
    ev.world.add_cleanup(
        lambda: st.compose_env_restart(
            st.compose_service(), {"EVAL_REAL_LABEL_RETENTION_DAYS": "1000"}
        )
    )
    st.compose_env_restart(st.compose_service(), {"EVAL_REAL_LABEL_RETENTION_DAYS": "90"})


@then("within 180 seconds the label, text copy and snapshot row of the real trace are gone")
def then_expired(ev):
    def gone():
        return (
            st.count("eval_labels") == 0
            and st.count("eval_items") == 0
            and st.count("eval_trace_snapshots") == 0
        )

    assert st.wait_until(gone, 180, 3), {
        t: st.count(t) for t in ("eval_labels", "eval_items", "eval_trace_snapshots")
    }


@then("the human score of the trace is deleted from Langfuse")
def then_score_deleted(ev):
    trace = ev.seeds[0].trace_id
    assert st.wait_until(lambda: not elf.human_scores(trace), 90, 3), elf.human_scores(trace)


@step(
    parsers.re(
        r'a consenting buyer "(?P<name>[^"]+)" owning a thumb, a behaviour label, a review item and a Langfuse human score'
    )
)
def given_buyer_data(ev, name):
    user = st.register_buyer(True)
    ev.set_principal(name, g.buyer(user["id"]))
    users(ev)[name] = user
    hm = st.hmac_user_of(user["id"])
    t1 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, label="ER1")[0]
    t2 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, label="ER2")[0]
    t3 = ev.seed(1, scenario=None, synthetic=False, hmac_user=hm, guard_fail=True, label="ER3")[0]
    ev.vars["reply_lists"] = {name: [t1, t2, t3]}
    replies(ev)[name] = t1
    elf.ingest([elf.score_event(t1.trace_id, "human_relevance", "fail")])
    res = send(ev, name, t1.request_id, True)
    assert res.ok and res.body.get("stored"), f"{res.code} {res.body}"
    st.write_export([row(ev, name, 2, "card_click")])
    assert st.wait_until(
        lambda: st.count("eval_labels", "source = 'behaviour'") == 1, 150, 3
    ), "no behaviour label"
    assert st.wait_until(lambda: st.count("eval_review_items") >= 1, 60, 2), "no review item"
    res = ev.create_batch("admin-root", size=3, audience="AUDIENCE_REAL", features=["price"])
    assert res.ok, f"CreateBatch {res.code} {res.message}"
    assert st.count("eval_items") >= 1
    elf.wait_scores(
        t1.trace_id, lambda sc: any(x["name"] == "human_relevance" for x in sc), 90, "seeded score"
    )


@then(
    "within 60 seconds none of the buyer's labels, review items, text copies or snapshot rows exist"
)
def then_buyer_gone(ev):
    tables = ("eval_labels", "eval_review_items", "eval_items", "eval_trace_snapshots")
    assert st.wait_until(lambda: all(st.count(t) == 0 for t in tables), 60, 2), {
        t: st.count(t) for t in tables
    }


@then("the Langfuse human scores on the buyer's traces are deleted")
def then_buyer_scores(ev):
    ids = [s.trace_id for s in ev.seeds]
    assert st.wait_until(lambda: not any(elf.human_scores(i) for i in ids), 60, 3)


@then("within 60 seconds the 20 labels remain with two distinct tombstones as labeller")
def then_tombstones(ev):
    col = st.COLS["label_labeller"]

    def ok():
        vals = {r[0] for r in st.rows(f"SELECT DISTINCT {col} FROM eval_labels")}
        ids = {p.id for p in ev.principals.values()}
        return len(vals) == 2 and not vals & ids

    assert st.wait_until(ok, 60, 2), st.rows(f"SELECT DISTINCT {col} FROM eval_labels")
    assert st.count("eval_labels") == 20


@then("no tombstone equals a labeller id or a recomputable pseudonym")
def then_no_pseudonym(ev):
    col = st.COLS["label_labeller"]
    vals = {r[0] for r in st.rows(f"SELECT DISTINCT {col} FROM eval_labels")}
    ids = [p.id for p in ev.principals.values() if p.id.startswith("e2e-labeler")]
    forbidden = set(ids)
    for i in ids:
        forbidden |= {
            st.pseudonym_of(i),
            st.hmac_hex(st.PSEUDONYM_KEY, i),
            hashlib.sha256(i.encode()).hexdigest(),
        }
    assert not vals & forbidden, vals & forbidden
    assert all(i not in v for v in vals for i in ids)
