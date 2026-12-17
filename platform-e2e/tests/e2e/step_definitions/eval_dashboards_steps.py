"""Step definitions for ops/eval_dashboards.feature (change eval-dashboards)."""

from __future__ import annotations

import time
import uuid
from datetime import timedelta

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from src.pages.grafana_page import GrafanaPage
from tests.e2e.support import eval_dashboards_support as ed

DEFAULT_PASSWORD_ENV = {"GRAFANA_EVAL_DB_PASSWORD": ""}


class Ctx:
    def __init__(self) -> None:
        self.views = ed.SeededViews()
        self.pending: dict[str, list[dict]] = {}
        self.fixture: ed.MetricsFixture | None = None
        self.fixture_final: dict[str, float] = {}
        self.fixture_hist: list[tuple[str, dict, list[float]]] = []
        self.arms: dict[str, dict] = {}
        self.grafana_changed = False
        self.db_renamed = False
        self.frames: list[dict] = []
        self.named: dict[str, list[dict]] = {}
        self.all_frames: dict[str, list[dict]] = {}
        self.response: httpx.Response | None = None
        self.error: str | None = None
        self.log_after_start = ""
        self.email = ""
        self.timings: list[tuple[str, str, float]] = []
        self.window = timedelta(days=30)


@pytest.fixture
def ctx():
    c = Ctx()
    yield c
    try:
        if c.fixture:
            c.fixture.stop()
        if c.db_renamed:
            ed.rename_eval_db(ed.EVAL_DB)
        c.views.restore()
    finally:
        if c.grafana_changed:
            ed.compose_recreate_grafana(env=DEFAULT_PASSWORD_ENV)


def _flush_views(c: Ctx) -> None:
    for view, rows in c.pending.items():
        c.views.replace(view, rows)
    c.pending.clear()


def _add(c: Ctx, view: str, row: dict | None) -> None:
    rows = c.pending.setdefault(view, [])
    if row is not None:
        rows.append(row)


def _flush_arms(c: Ctx) -> None:
    rows = []
    for arm, vals in c.arms.items():
        rows.append({"day": ed.day(), "arm": arm, "replies": 100, **vals})
    c.pending["ab_arm_metrics"] = rows


def _run_queued(c: Ctx, panel: dict, window: timedelta | None = None) -> list[dict]:
    _flush_views(c)
    return ed.run_panel(panel, window=window or c.window)


def _resolve_panel(uid: str, key: str) -> dict:
    dash = ed.dashboard(uid)
    titles = [p.get("title") for p in ed.panels(dash)]
    if key in titles:
        return ed.panel_by_title(dash, key)
    return ed.panel_by_keyword(uid, key)


@given("grafana runs on empty storage")
def _fresh_grafana(ctx: Ctx):
    ctx.grafana_changed = True
    ed.compose_recreate_grafana(env=DEFAULT_PASSWORD_ENV, fresh_storage=True)


@when(parsers.parse("{seconds:d} seconds have passed after grafana health answers 200"))
def _after_health(ctx: Ctx, seconds: int):
    ed.wait_health()
    time.sleep(seconds)
    ctx.log_after_start = ed.grafana_log()


@then(
    "the LLM eval folder lists exactly the six dashboards l1-pass-rate, judge-pass-rate, "
    "judge-human-alignment, labeler-reliability, inline-guard and ab-arms"
)
def _six_dashboards(ctx: Ctx):
    uids = sorted(d["uid"] for d in ed.folder_dashboards())
    assert uids == sorted(ed.DASHBOARD_UIDS), uids


@then("the grafana log has no error line that mentions provisioning")
def _no_prov_errors(ctx: Ctx):
    assert ed.provisioning_errors(ctx.log_after_start) == []


@given(parsers.parse('an admin reads the dashboard "{uid}"'))
def _admin_reads(ctx: Ctx, uid: str):
    ctx.named["dash"] = [ed.dashboard(uid)]


@when("the admin saves it with overwrite")
def _admin_saves(ctx: Ctx):
    dash = ctx.named["dash"][0]
    ctx.response = ed.admin_post("/api/dashboards/db", {"dashboard": dash, "overwrite": True})


@then("grafana answers 400 with a message that the dashboard is provisioned")
def _provisioned_refusal(ctx: Ctx):
    assert ctx.response.status_code == 400, ctx.response.text
    assert "provisioned" in ctx.response.text.lower(), ctx.response.text


@given("the LLM eval folder lists six dashboards")
def _lists_six(ctx: Ctx):
    assert len(ed.folder_dashboards()) == 6


@when("grafana restarts on the same storage")
def _restart(ctx: Ctx):
    ed.restart_grafana()
    time.sleep(15)


@then("the LLM eval folder holds exactly six dashboards with distinct uids and titles")
def _six_distinct(ctx: Ctx):
    found = ed.folder_dashboards()
    assert len(found) == 6, [d["uid"] for d in found]
    assert len({d["uid"] for d in found}) == 6
    assert len({d["title"] for d in found}) == 6


@given(
    parsers.parse(
        'eval_dash.l1_pass_rate holds a run for feature "{feature}" with {passed:d} of {total:d} passed {days:d} days ago'
    )
)
def _seed_l1(ctx: Ctx, feature: str, passed: int, total: int, days: int):
    _add(ctx, "l1_pass_rate", {"ts": ed.day(days), "feature": feature, "scenario": "one_match", "passed": passed, "total": total})


@given("eval_dash.l1_pass_rate holds no run in the window")
def _seed_l1_empty(ctx: Ctx):
    _add(ctx, "l1_pass_rate", None)


@given(
    parsers.parse(
        'eval_dash.judge_pass_rate holds {passed:d} passed of {total:d} for judge "{judge}" and criterion "{criterion}" {days:d} days ago'
    )
)
def _seed_judge_pass(ctx: Ctx, passed: int, total: int, judge: str, criterion: str, days: int):
    _add(ctx, "judge_pass_rate", {"ts": ed.day(days), "judge": judge, "criterion": criterion, "passed": passed, "total": total})


@given(
    parsers.parse(
        'eval_dash.judge_human_agreement holds fail_precision {p:f}, fail_recall {r:f} and n_traces {n:d} for judge "{judge}"'
    )
)
def _seed_agreement(ctx: Ctx, p: float, r: float, n: int, judge: str):
    _add(ctx, "judge_human_agreement", {"ts": ed.day(1), "judge": judge, "fail_precision": p, "fail_recall": r, "n_traces": n})


@given(parsers.parse('eval_dash.judge_human_agreement holds no row for judge "{judge}"'))
def _no_agreement_row(ctx: Ctx, judge: str):
    _add(ctx, "judge_human_agreement", None)


@given(
    parsers.parse(
        'eval_dash.labeler_reliability holds pseudonym "{ps}" with gold_accuracy {ga:f}, self_consistency {sc:f}, kappa {k:f} and weight {w:g}'
    )
)
def _seed_reliability(ctx: Ctx, ps: str, ga: float, sc: float, k: float, w: float):
    _add(
        ctx,
        "labeler_reliability",
        {"ts": ed.day(1), "labeler_pseudonym": ps, "gold_accuracy": ga, "self_consistency": sc, "kappa": k, "n_labels": 40, "weight": w},
    )


def _start_fixture(ctx: Ctx) -> ed.MetricsFixture:
    if ctx.fixture is None:
        ctx.fixture = ed.MetricsFixture()
        ctx.fixture.start()
    return ctx.fixture


def _publish_counters(ctx: Ctx, series: list[tuple[str, dict, float]]) -> None:
    fx = _start_fixture(ctx)
    for name, labels, _ in series:
        fx.set(name, labels, 0.0)
    ed.wait_prometheus_sees(series[0][0])
    time.sleep(6)
    for name, labels, value in series:
        fx.set(name, labels, value)
    time.sleep(16)
    time.sleep(62 - time.time() % 60)


@given(
    parsers.parse(
        'the guard fixture reports for feature "{feature}" in mode "{mode}" {total:d} decisions of which {fails:d} with outcome "fail"'
    )
)
def _guard_counts(ctx: Ctx, feature: str, mode: str, total: int, fails: int):
    ctx.window = timedelta(minutes=15)
    base = {"feature": feature, "mode": mode}
    series = [
        ("eval_guard_decisions_total", {**base, "outcome": "fail"}, float(fails)),
        ("eval_guard_decisions_total", {**base, "outcome": "pass"}, float(total - fails)),
    ]
    _publish_counters(ctx, series)


@given(
    parsers.parse(
        'the guard fixture reports for feature "{feature}" in mode "{mode}" {total:d} decisions of which {fails:d} with outcome "fail" and {errors:d} with outcome "guard_error"'
    )
)
def _guard_counts_err(ctx: Ctx, feature: str, mode: str, total: int, fails: int, errors: int):
    ctx.window = timedelta(minutes=15)
    base = {"feature": feature, "mode": mode}
    series = [
        ("eval_guard_decisions_total", {**base, "outcome": "fail"}, float(fails)),
        ("eval_guard_decisions_total", {**base, "outcome": "guard_error"}, float(errors)),
        ("eval_guard_decisions_total", {**base, "outcome": "pass"}, float(total - fails - errors)),
    ]
    _publish_counters(ctx, series)


@given("the guard fixture reports no decision")
def _guard_none(ctx: Ctx):
    ed.purge_fixture_series()
    _start_fixture(ctx)


@given(parsers.parse('the guard fixture reports a guard p95 of {p95:f} seconds for {kind} feature "{feature}"'))
def _guard_p95(ctx: Ctx, p95: float, kind: str, feature: str):
    ctx.window = timedelta(hours=1)
    fx = _start_fixture(ctx)
    mode = "hold" if kind == "hold" else "flag"
    observations = [p95] * 100
    fx.set_histogram("eval_guard_duration_seconds", {"feature": feature, "mode": mode}, [0.0] * 0)
    ed.wait_prometheus_sees("eval_guard_duration_seconds_count")
    time.sleep(6)
    fx.set_histogram("eval_guard_duration_seconds", {"feature": feature, "mode": mode}, observations)
    time.sleep(16)


@given(parsers.parse('eval_dash.ab_arm_metrics holds arms "{a}" and "{b}" with {n:d} replies each today'))
def _two_arms(ctx: Ctx, a: str, b: str, n: int):
    ctx.arms = {
        a: {"card_click_rate": 0.2, "add_to_cart_rate": 0.1, "error_rate": 0.01, "p95_latency_ms": 100.0, "token_cost": 1.0},
        b: {"card_click_rate": 0.2, "add_to_cart_rate": 0.1, "error_rate": 0.01, "p95_latency_ms": 100.0, "token_cost": 1.0},
    }
    _flush_arms(ctx)
    for row in ctx.pending["ab_arm_metrics"]:
        row["replies"] = n


@given(parsers.parse('eval_dash.ab_arm_metrics holds only arm "{arm}" with {n:d} replies today'))
def _one_arm(ctx: Ctx, arm: str, n: int):
    ctx.arms = {arm: {"card_click_rate": 0.2, "add_to_cart_rate": 0.1, "error_rate": 0.01, "p95_latency_ms": 100.0, "token_cost": 1.0}}
    _flush_arms(ctx)
    ctx.pending["ab_arm_metrics"][0]["replies"] = n


@given(
    parsers.parse(
        'eval_dash.ab_arm_metrics holds arm "{a}" with {na:d} replies today and arm "{b}" with {nb:d} replies today'
    )
)
def _zero_reply_arm(ctx: Ctx, a: str, na: int, b: str, nb: int):
    ctx.pending["ab_arm_metrics"] = [
        {"day": ed.day(), "arm": a, "replies": na, "card_click_rate": None, "add_to_cart_rate": None, "error_rate": None, "p95_latency_ms": None, "token_cost": 0.0},
        {"day": ed.day(), "arm": b, "replies": nb, "card_click_rate": 0.2, "add_to_cart_rate": 0.1, "error_rate": 0.01, "p95_latency_ms": 100.0, "token_cost": 1.0},
    ]


def _arm(ctx: Ctx, arm: str) -> dict:
    return ctx.arms.setdefault(
        arm, {"card_click_rate": 0.2, "add_to_cart_rate": 0.1, "error_rate": 0.01, "p95_latency_ms": 100.0, "token_cost": 1.0}
    )


@given(parsers.parse('arm "{arm}" has a p95 latency of {ms:d} ms against {base:d} ms for "{control}" today'))
def _latency_pair(ctx: Ctx, arm: str, ms: int, base: int, control: str):
    _arm(ctx, arm)["p95_latency_ms"] = float(ms)
    _arm(ctx, control)["p95_latency_ms"] = float(base)
    _flush_arms(ctx)


@given(parsers.parse('arm "{arm}" has a card_click_rate of {v:f} against {base:f} for "{control}" today'))
def _click_pair(ctx: Ctx, arm: str, v: float, base: float, control: str):
    _arm(ctx, arm)["card_click_rate"] = v
    _arm(ctx, control)["card_click_rate"] = base
    _flush_arms(ctx)


@when(parsers.parse('the panel "{key}" of dashboard "{uid}" is queried'))
def _query_panel(ctx: Ctx, key: str, uid: str):
    ctx.frames = _run_queued(ctx, _resolve_panel(uid, key))


@when(parsers.parse('the panel "{key}" of dashboard "{uid}" is queried over the last {hours:d} hours'))
def _query_panel_hours(ctx: Ctx, key: str, uid: str, hours: int):
    ctx.frames = _run_queued(ctx, _resolve_panel(uid, key), window=timedelta(hours=hours))
    ctx.error = None


@when(parsers.parse('the panel "{key}" of dashboard "{uid}" is also queried'))
def _query_panel_also(ctx: Ctx, key: str, uid: str):
    ctx.named[key] = _run_queued(ctx, _resolve_panel(uid, key))


@when(parsers.parse('every panel of dashboard "{uid}" is queried'))
def _query_every(ctx: Ctx, uid: str):
    _flush_views(ctx)
    ctx.all_frames = {
        p["title"]: ed.run_panel(p, window=ctx.window) for p in ed.panels(ed.dashboard(uid)) if p.get("targets")
    }


@when(parsers.parse('every business and guardrail panel of dashboard "{uid}" is queried'))
def _query_every_ab(ctx: Ctx, uid: str):
    _flush_views(ctx)
    dash = ed.dashboard(uid)
    titles = ("Card click rate", "Add-to-cart rate", "Error rate", "P95 latency", "Token cost")
    ctx.all_frames = {t: ed.run_panel(ed.panel_by_title(dash, t), window=ctx.window) for t in titles}


@then(parsers.parse('the result has {n:d} points for series "{series}"'))
def _points(ctx: Ctx, n: int, series: str):
    assert ed.points_for(ctx.frames, series) == n, ed.pretty(ctx.frames)


@then(parsers.parse('the result holds the value {value:f} for series "{series}"'))
def _value(ctx: Ctx, value: float, series: str):
    assert ed.has_value(ctx.frames, series, value), (value, series, ed.pretty(ctx.frames))


@then(parsers.parse('the precision result holds the value {value:f} for series "{series}"'))
def _prec_value(ctx: Ctx, value: float, series: str):
    assert ed.has_value(ctx.frames, series, value), ed.pretty(ctx.frames)


@then(parsers.parse('the recall result holds the value {value:f} for series "{series}"'))
def _rec_value(ctx: Ctx, value: float, series: str):
    assert ed.has_value(ctx.named["recall"], series, value), ed.pretty(ctx.named["recall"])


@then(parsers.parse("the result carries the field passed with value {passed:d} and the field total with value {total:d}"))
def _tooltip_fields(ctx: Ctx, passed: int, total: int):
    cols: dict[str, list] = {}
    for frame in ctx.frames:
        cols.update(ed.frame_columns(frame))
    assert passed in cols.get("passed", []), ed.pretty(ctx.frames)
    assert total in cols.get("total", []), ed.pretty(ctx.frames)


@then("every result is empty")
def _all_empty(ctx: Ctx):
    for title, frames in ctx.all_frames.items():
        rows = ed.frame_rows(frames)
        assert rows == [], f"{title}: {ed.pretty(rows)}"


@then("the result is empty")
def _empty(ctx: Ctx):
    assert ed.frame_rows(ctx.frames) == [], ed.pretty(ctx.frames)


@then("the query raised no error")
def _no_error(ctx: Ctx):
    assert ctx.error is None


@then(parsers.parse('the result holds the value {value:d} in the column "{column}"'))
def _column_value(ctx: Ctx, value: int, column: str):
    values = [v for f in ctx.frames for v in ed.frame_columns(f).get(column, [])]
    assert value in values, ed.pretty(ctx.frames)


@then(parsers.parse('the precision result has series "{a}" and no series named "{b}"'))
def _prec_series(ctx: Ctx, a: str, b: str):
    names = ed.series_names(ctx.frames)
    assert a in names and b not in names, names


@then(parsers.parse('the recall result has series "{a}" and no series named "{b}"'))
def _rec_series(ctx: Ctx, a: str, b: str):
    names = ed.series_names(ctx.named["recall"])
    assert a in names and b not in names, names


@then(
    parsers.parse(
        'the result has exactly one row for pseudonym "{ps}" with gold_accuracy {ga:f}, self_consistency {sc:f}, kappa {k:f} and weight {w:g}'
    )
)
def _reliability_row(ctx: Ctx, ps: str, ga: float, sc: float, k: float, w: float):
    rows = [r for r in ed.frame_rows(ctx.frames) if r.get("labeler_pseudonym") == ps]
    assert len(rows) == 1, ed.pretty(ctx.frames)
    row = rows[0]
    for key, expected in (("gold_accuracy", ga), ("self_consistency", sc), ("kappa", k), ("weight", w)):
        assert abs(float(row[key]) - expected) < 1e-6, (key, row)


@then(parsers.parse('the result has no series named "{series}"'))
def _no_series(ctx: Ctx, series: str):
    assert series not in ed.series_names(ctx.frames), ed.series_names(ctx.frames)


@then(parsers.parse('every result shows exactly the series "{a}" and "{b}"'))
def _exact_two(ctx: Ctx, a: str, b: str):
    for title, frames in ctx.all_frames.items():
        names = ed.series_names(frames) & {a, b, "control", "candidate"}
        assert names == {a, b}, (title, ed.series_names(frames))


@then(parsers.parse('no result has a series named "{series}"'))
def _no_result_series(ctx: Ctx, series: str):
    for title, frames in ctx.all_frames.items():
        assert series not in ed.series_names(frames), title


@then(parsers.parse('every result has the series "{series}"'))
def _every_has(ctx: Ctx, series: str):
    for title, frames in ctx.all_frames.items():
        assert series in ed.series_names(frames), title


def _breach(ctx: Ctx, arm: str) -> list:
    values = []
    for row in ed.frame_rows(ctx.frames):
        if row.get("arm") == arm and "breach" in row:
            values.append(row["breach"])
    for frame in ctx.frames:
        for idx, f in enumerate(frame["schema"]["fields"]):
            if f["name"] == "breach" and arm in (f.get("labels") or {}).values():
                values.extend(v for v in frame["data"]["values"][idx] if v is not None)
    assert values, ed.pretty(ctx.frames)
    return values


@then(parsers.parse('the result holds breach {value:d} for arm "{arm}"'))
def _breach_value(ctx: Ctx, value: int, arm: str):
    assert all(int(v) == value for v in _breach(ctx, arm)), ed.pretty(ctx.frames)


@then(parsers.parse('the result has the series "{a}" and no series named "{b}"'))
def _has_and_not(ctx: Ctx, a: str, b: str):
    names = ed.series_names(ctx.frames)
    assert a in names and b not in names, names


@when("the eval-db datasource health is requested")
def _health(ctx: Ctx):
    ctx.response = ed.datasource_health()


@then("grafana answers 200 with status OK")
def _ok(ctx: Ctx):
    assert ctx.response.status_code == 200, ctx.response.text
    assert ctx.response.json().get("status", "").upper() == "OK", ctx.response.text


@when(parsers.parse('the SQL "{sql}" is run on eval-db'))
def _run_sql(ctx: Ctx, sql: str):
    ctx.error = ed.raw_sql_error(sql)


@then("the query fails with a permission or read-only error")
def _perm_or_ro(ctx: Ctx):
    low = ctx.error.lower()
    assert (
        "permission denied" in low
        or "read-only" in low
        or "read only" in low
        or "cannot insert into view" in low
    ), ctx.error


@then("the query fails with a permission denied error")
def _perm(ctx: Ctx):
    assert "permission denied" in ctx.error.lower(), ctx.error


@then("the query fails with a column does not exist error")
def _col(ctx: Ctx):
    assert "does not exist" in ctx.error.lower() and "column" in ctx.error.lower(), ctx.error


@given("grafana is recreated with GRAFANA_EVAL_DB_PASSWORD unset")
def _recreate_unset(ctx: Ctx):
    ctx.grafana_changed = True
    ed.compose_recreate_grafana(env=DEFAULT_PASSWORD_ENV)


@given(parsers.parse('grafana is recreated with GRAFANA_EVAL_DB_PASSWORD "{value}"'))
def _recreate_with(ctx: Ctx, value: str):
    ctx.grafana_changed = True
    ed.compose_recreate_grafana(env={"GRAFANA_EVAL_DB_PASSWORD": value})


@then("grafana health answers 200")
def _health_200(ctx: Ctx):
    assert httpx.get(f"{ed.grafana_url()}/api/health", timeout=10).status_code == 200


@then("grafana reports an authentication error for the datasource")
def _auth_error(ctx: Ctx):
    text = ctx.response.text.lower()
    assert ctx.response.status_code != 200, ctx.response.text
    assert "password authentication failed" in text or "authentication" in text, ctx.response.text


@given("the database eval_db is renamed away")
def _rename_away(ctx: Ctx):
    ed.rename_eval_db("eval_db_hidden")
    ctx.db_renamed = True


@when("grafana is recreated with the default environment")
def _recreate_default(ctx: Ctx):
    ctx.grafana_changed = True
    ed.compose_recreate_grafana(env=DEFAULT_PASSWORD_ENV)


@when(parsers.parse('the dashboard "{uid}" is requested as admin'))
def _dash_admin(ctx: Ctx, uid: str):
    ctx.response = ed.admin_get(f"/api/dashboards/uid/{uid}")


@then(parsers.parse("grafana answers {code:d}"))
def _answers(ctx: Ctx, code: int):
    assert ctx.response.status_code == code, f"{ctx.response.status_code} {ctx.response.text[:200]}"


@then("grafana answers 401 or 403")
def _answers_401_403(ctx: Ctx):
    assert ctx.response.status_code in (401, 403), f"{ctx.response.status_code} {ctx.response.text[:200]}"


@when("GET /api/search is called without credentials")
def _anon_search(ctx: Ctx):
    ctx.response = ed.get("/api/search")


@when("POST /api/user/signup is called with a new email")
def _signup(ctx: Ctx):
    ctx.email = f"eval-dash-{uuid.uuid4().hex[:8]}@example.test"
    ctx.response = httpx.post(
        f"{ed.grafana_url()}/api/user/signup",
        json={"email": ctx.email, "name": "x", "username": ctx.email, "password": "Passw0rd!"},
        timeout=30,
    )


@then("no grafana user exists for that email")
def _no_user(ctx: Ctx):
    r = ed.admin_get("/api/users/lookup", loginOrEmail=ctx.email)
    assert r.status_code == 404, r.text


@when("POST /api/ds/query on eval-db for eval_dash.labeler_reliability is called without credentials")
def _anon_query(ctx: Ctx):
    ctx.response = ed.raw_sql("SELECT labeler_pseudonym FROM eval_dash.labeler_reliability", auth=False)


@pytest.fixture
def grafana_ui(world):
    gp = GrafanaPage(world.page)
    gp.login()
    return gp


@when(parsers.parse('an admin opens the dashboard "{uid}" in the browser'))
def _open_dashboard(ctx: Ctx, grafana_ui: GrafanaPage, uid: str):
    _flush_views(ctx)
    grafana_ui.open_dashboard(uid)
    ctx.named["ui"] = [uid]


def _ui_panel(grafana_ui: GrafanaPage, fragment: str):
    return grafana_ui.panel_with_title_like(fragment)


@then(parsers.parse('the guard budget panel draws the series "{series}" in red'))
def _budget_red(ctx: Ctx, grafana_ui: GrafanaPage, series: str):
    panel = _ui_panel(grafana_ui, "p95")
    assert ed.is_red(grafana_ui.legend_color(panel, series))


@then(parsers.parse('the guard budget panel lists the series "{series}" and no series named "{absent}"'))
def _budget_lists(ctx: Ctx, grafana_ui: GrafanaPage, series: str, absent: str):
    text = _ui_panel(grafana_ui, "p95").inner_text()
    assert series in text and absent not in text, text


@then(parsers.parse('the table row for "{cell}" is coloured red'))
def _row_red(ctx: Ctx, grafana_ui: GrafanaPage, cell: str):
    panel = grafana_ui.page.locator('[data-testid^="data-testid Panel header"]').first
    colours = grafana_ui.row_backgrounds(panel, cell)
    assert any(ed.is_red(c) for c in colours), colours


@then(parsers.parse('the table row for "{cell}" is marked "{mark}"'))
def _row_marked(ctx: Ctx, grafana_ui: GrafanaPage, cell: str, mark: str):
    row = grafana_ui.page.get_by_role("row").filter(has_text=cell).first
    assert mark.lower() in row.inner_text().lower(), row.inner_text()


@then(parsers.parse('the "{title}" panel draws the series "{series}" in red'))
def _panel_red(ctx: Ctx, grafana_ui: GrafanaPage, title: str, series: str):
    assert ed.is_red(grafana_ui.legend_color(grafana_ui.panel(title), series))


@then(parsers.parse('the "{title}" panel shows a red breach point beside the series "{series}"'))
def _breach_point(ctx: Ctx, grafana_ui: GrafanaPage, title: str, series: str):
    panel = grafana_ui.panel(title)
    assert not ed.is_red(grafana_ui.legend_color(panel, series)), "the arm line itself is red"
    assert "breach" not in " ".join(grafana_ui.legend_items(panel)), grafana_ui.legend_items(panel)
    assert grafana_ui.red_pixels(panel) > 0, "no red breach point is drawn"


@then(parsers.parse('the "{title}" panel does not draw the series "{series}" in red'))
def _panel_not_red(ctx: Ctx, grafana_ui: GrafanaPage, title: str, series: str):
    assert not ed.is_red(grafana_ui.legend_color(grafana_ui.panel(title), series))


@then("each arm has the same colour in all five panels")
def _shared_colours(ctx: Ctx, grafana_ui: GrafanaPage):
    titles = ("Card click rate", "Add-to-cart rate", "Error rate", "P95 latency", "Token cost")
    for arm in ("control", "candidate"):
        colours = {grafana_ui.legend_color(grafana_ui.panel(t), arm) for t in titles}
        assert len(colours) == 1, (arm, colours)


@given(parsers.parse("eval_dash.l1_pass_rate holds {rows:d} generated rows"))
def _load_rows(ctx: Ctx, rows: int):
    ctx.views.originals.setdefault(
        "l1_pass_rate", ed.psql("SELECT pg_get_viewdef('eval_dash.l1_pass_rate'::regclass, true)").stdout.strip()
    )
    ed.seed_load_rows(rows)


@when("each dashboard panel query is timed")
def _time_panels(ctx: Ctx):
    for uid in ed.DASHBOARD_UIDS:
        for p in ed.panels(ed.dashboard(uid)):
            if not p.get("targets"):
                continue
            started = time.monotonic()
            try:
                ed.run_panel(p)
            except AssertionError:
                pass
            ctx.timings.append((uid, p.get("title", ""), time.monotonic() - started))


@then("the panel query times are printed")
def _print_timings(ctx: Ctx):
    for uid, title, seconds in ctx.timings:
        print(f"eval-dashboards query time {uid} / {title}: {seconds:.2f}s (informational, budget 3s)")
