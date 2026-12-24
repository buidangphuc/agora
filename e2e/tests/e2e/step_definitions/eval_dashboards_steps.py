"""Step definitions for ops/eval_dashboards.feature (change eval-dashboards)."""

from __future__ import annotations

import time

import httpx
import pytest
from pytest_bdd import given, parsers, then, when

from tests.e2e.support import eval_dashboards_support as ed

DEFAULT_PASSWORD_ENV = {"GRAFANA_EVAL_DB_PASSWORD": ""}


class Ctx:
    def __init__(self) -> None:
        self.grafana_changed = False
        self.response: httpx.Response | None = None
        self.log_after_start = ""


@pytest.fixture
def ctx():
    c = Ctx()
    yield c
    if c.grafana_changed:
        ed.compose_recreate_grafana(env=DEFAULT_PASSWORD_ENV)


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


@when("the eval-db datasource health is requested")
def _health(ctx: Ctx):
    ctx.response = ed.datasource_health()


@then("grafana answers 200 with status OK")
def _ok(ctx: Ctx):
    assert ctx.response.status_code == 200, ctx.response.text
    assert ctx.response.json().get("status", "").upper() == "OK", ctx.response.text
