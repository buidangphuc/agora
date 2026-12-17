"""Steps for frontend/admin_eval_labeling_ui.feature (change eval-admin-labeling-ui).

Accounts, batches and review items are seeded through the gateway; everything the change promises
is asserted on the rendered admin app and the stored state read back through the gateway.
"""

from __future__ import annotations

import json
import re
import time

from playwright.sync_api import expect
from pytest_bdd import given, parsers, then, when

from src.constants import timeouts
from src.core.base_page import goto_streamed
from src.pages.admin_eval_labelers_page import AdminEvalLabelersPage
from src.pages.admin_label_page import AdminLabelPage, forbidden_word_hits
from src.pages.admin_moderation_page import FORBIDDEN_TITLE, AdminModerationPage, page_text
from src.pages.change_password_page import ChangePasswordPage
from src.pages.login_page import LoginPage
from tests.e2e.support import admin_eval_ui_support as ui
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

REPLY_TYPE = "Trả lời trợ lý"


def _admin_base(world: World) -> str:
    return world.settings.admin_base_url.rstrip("/")


def _bag(world: World) -> dict:
    return ui.bag(world)


def _forget_browser_session(world: World) -> None:
    world.context.clear_cookies()
    world.service_factory.set_token(None)


def _sign_in_form(world: World, username: str, password: str) -> None:
    _forget_browser_session(world)
    goto_streamed(world.page, f"{_admin_base(world)}/login")
    LoginPage(world.page).login(username, password)
    world.page.wait_for_url(lambda url: "/login" not in url, timeout=timeouts.NAVIGATION)


def _watch_responses(world: World) -> None:
    bodies = _bag(world).setdefault("responses", [])

    def on_response(resp) -> None:  # noqa: ANN001
        if not resp.url.startswith(_admin_base(world)):
            return
        try:
            ctype = resp.headers.get("content-type", "")
            if "json" in ctype or "text" in ctype or "x-component" in ctype:
                bodies.append((resp.url, resp.text()))
        except Exception:  # noqa: BLE001 - body of a redirect or aborted request is unavailable
            pass

    world.page.on("response", on_response)


def _task_text(world: World) -> str:
    return AdminLabelPage(world.page).visible_text()


# ── Givens ───────────────────────────────────────────────────────────────
@given("a labeler with a permanent password")
def given_labeler(world: World) -> None:
    ui.permanent_labeler(world)


@given("a synthetic labelling batch with tasks for that labeler")
def given_batch(world: World) -> None:
    ui.seed_synthetic_snapshots(world)
    ui.create_synthetic_batch(world)
    first = ui.wait_for_tasks(_bag(world)["labeler"]["token"])
    _bag(world)["first_task_id"] = first["task"]["taskId"]


@given("the labeler signs in on the admin login page")
@when("the labeler signs in on the admin login page")
def labeler_signs_in(world: World) -> None:
    acct = _bag(world)["labeler"]
    _sign_in_form(world, acct["username"], acct["password"])


@given("two assistant replies waiting for review")
def given_review_items(world: World) -> None:
    ui.seed_review_items(world, 2)


# ── Whens: labelling ─────────────────────────────────────────────────────
@when("the labeler opens the labelling screen")
def open_label(world: World) -> None:
    _watch_responses(world)
    goto_streamed(world.page, f"{_admin_base(world)}/label")
    page = AdminLabelPage(world.page)
    expect(page.pass_choice).to_be_visible(timeout=timeouts.NAVIGATION)
    _bag(world)["first_text"] = page.visible_text()


@when(parsers.parse('the labeler marks the task "{verdict}" and submits'))
def mark_and_submit(world: World, verdict: str) -> None:
    assert verdict == "Đạt"
    AdminLabelPage(world.page).mark_pass_and_submit()


# ── Whens: admin app navigation ──────────────────────────────────────────
@when(parsers.parse('the labeler opens the admin page "{path}"'))
@when(parsers.parse('the admin opens the admin page "{path}"'))
def open_admin_page(world: World, path: str) -> None:
    goto_streamed(world.page, f"{_admin_base(world)}{path}")


@when("the admin reloads the labelers page")
def reload_labelers(world: World) -> None:
    goto_streamed(world.page, f"{_admin_base(world)}/admin/eval/labelers")
    world.page.reload(wait_until="domcontentloaded")


# ── Whens: labeler creation ──────────────────────────────────────────────
@when("the admin creates a labeler through the labelers page")
def admin_creates_labeler(world: World) -> None:
    goto_streamed(world.page, f"{_admin_base(world)}/admin/eval/labelers")
    username = ui.labeler_username()
    AdminEvalLabelersPage(world.page).create(username)
    _bag(world)["new_username"] = username


@when("the new labeler signs in on the admin login page with the one-time password")
def new_labeler_signs_in(world: World) -> None:
    _sign_in_form(world, _bag(world)["new_username"], _bag(world)["one_time"])


@when(parsers.parse('the labeler sets a new password "{new}"'))
def labeler_sets_password(world: World, new: str) -> None:
    ChangePasswordPage(world.page).change(_bag(world)["one_time"], new)


# ── Whens: moderation ────────────────────────────────────────────────────
def _row(world: World, index: int):
    marker = _bag(world)["review_markers"][index]
    return AdminModerationPage(world.page).rows_of(marker).first, marker


@when(parsers.parse('the admin presses "{name}" on the first assistant reply'))
def press_on_first(world: World, name: str) -> None:
    row, _ = _row(world, 0)
    button = row.get_by_role("button", name=name, exact=True)
    AdminModerationPage(world.page).wait_until_interactive(button)
    button.click()


@when(parsers.parse('the admin presses "{name}" on the second assistant reply and gives the reason "{reason}"'))
def press_on_second(world: World, name: str, reason: str) -> None:
    row, _ = _row(world, 1)
    button = row.get_by_role("button", name=name, exact=True)
    AdminModerationPage(world.page).wait_until_interactive(button)
    button.click()
    field = world.page.get_by_label("Lý do")
    expect(field).to_be_visible(timeout=timeouts.NAVIGATION)
    field.fill(reason)
    AdminModerationPage(world.page).confirm(world.page)
    _bag(world)["reject_reason"] = reason


# ── Thens: labelling ─────────────────────────────────────────────────────
@then("the labelling screen shows one task with a question, an answer and no forbidden words")
def shows_task(world: World) -> None:
    text = _bag(world)["first_text"]
    assert text.strip(), "labelling screen is empty"
    assert forbidden_word_hits(text) == [], f"forbidden words on the labelling screen: {forbidden_word_hits(text)}"
    assert _bag(world)["first_task_id"] not in text, "task id leaked into the visible text"
    hrefs = world.page.eval_on_selector_all("a[href]", "els => els.map(e => e.getAttribute('href'))")
    assert all(_bag(world)["first_task_id"] not in (h or "") for h in hrefs), "task id leaked into a link"


@then("no card on the labelling screen is a link")
def no_card_links(world: World) -> None:
    hrefs = world.page.eval_on_selector_all("main a[href]", "els => els.map(e => e.getAttribute('href'))")
    assert [h for h in hrefs if h and "/listings/" in h] == [], f"card links rendered: {hrefs}"


@then("the labelling screen shows a different task")
def different_task(world: World) -> None:
    page = AdminLabelPage(world.page)
    first = _bag(world)["first_text"]
    deadline = time.monotonic() + timeouts.NAVIGATION / 1000
    while time.monotonic() < deadline:
        current = page.visible_text()
        if page.pass_choice.is_visible() and current != first:
            _bag(world)["second_text"] = current
            return
        world.page.wait_for_timeout(300)
    raise AssertionError("the next task was not shown after submitting")


@then("the labelling screen still has no forbidden words")
def still_clean(world: World) -> None:
    text = _bag(world)["second_text"]
    assert forbidden_word_hits(text) == [], f"forbidden words: {forbidden_word_hits(text)}"


@then("no response of the session exposed a verdict, source, arm or model field")
def no_leak(world: World) -> None:
    leaks = []
    for url, body in _bag(world).get("responses", []):
        for key in ui.LEAK_KEYS:
            hit = re.search(rf'"{key}"\s*:', body)
            if hit:
                leaks.append((url, key, body[max(0, hit.start() - 120) : hit.start() + 80]))
    assert leaks == [], f"responses exposed trace fields: {leaks}"


@then("the batch report counts one finished ordinary task")
def batch_report(world: World) -> None:
    from tests.e2e.support import admin_eval_ui_support as sup
    from tests.e2e.support import eval_stack as st

    labeler = sup.user_id_of(_bag(world)["labeler"]["token"])
    batch_id = st.psql(
        "SELECT batch_id FROM eval_tasks WHERE answered_at IS NOT NULL "
        f"AND labeler_id = {st.sql_lit(labeler)} ORDER BY answered_at LIMIT 1"
    ).stdout.strip() or _bag(world)["batch_id"]
    deadline = time.monotonic() + 30
    done = 0
    while time.monotonic() < deadline:
        resp = s.post(sup.EVAL_ADMIN + "GetBatchReport", {"batchId": batch_id}, sup.admin_token(world))
        assert resp.status_code == 200, f"GetBatchReport {resp.status_code}: {resp.text[:300]}"
        done = int(resp.json().get("ordinaryDone", 0))
        if done >= 1:
            return
        time.sleep(1)
    raise AssertionError(f"ordinary_done stayed {done}")


# ── Thens: routing and guard ─────────────────────────────────────────────
@then(parsers.parse('the browser lands on "{path}"'))
def lands_on(world: World, path: str) -> None:
    world.page.wait_for_url(lambda url: url.split("?")[0].rstrip("/").endswith(path), timeout=timeouts.NAVIGATION)


@then("the labeler's navigation has no link to an admin page")
def nav_no_admin(world: World) -> None:
    hrefs = AdminLabelPage(world.page).nav_links.evaluate_all("els => els.map(e => e.getAttribute('href'))")
    assert [h for h in hrefs if h and "/admin" in h] == [], f"admin links in the labeler shell: {hrefs}"


@then("the admin app shows the forbidden view")
def forbidden_view(world: World) -> None:
    expect(world.page.get_by_text(FORBIDDEN_TITLE).first).to_be_visible(timeout=timeouts.NAVIGATION)
    assert world.page.get_by_role("table").count() == 0, "a table rendered next to the forbidden view"


@then("the admin app shows no forbidden view")
def no_forbidden_view(world: World) -> None:
    page = AdminModerationPage(world.page)
    expect(page.content_or_empty).to_be_visible(timeout=timeouts.NAVIGATION)
    assert world.page.get_by_text(FORBIDDEN_TITLE).count() == 0


@then(parsers.parse('the labeler requesting "{path}" gets status {status:d}'))
def api_status(world: World, path: str, status: int) -> None:
    resp = world.context.request.get(f"{_admin_base(world)}{path}")
    assert resp.status == status, f"{path} answered {resp.status}"


# ── Thens: labeler creation ──────────────────────────────────────────────
@then("the labelers page shows the username, a one-time password of 22 characters and a copy button")
def created_shown(world: World) -> None:
    page = AdminEvalLabelersPage(world.page)
    username = _bag(world)["new_username"]
    expect(world.page.get_by_text(username).first).to_be_visible(timeout=timeouts.NAVIGATION)
    expect(page.copy_button).to_be_visible()
    password = page.one_time_password.inner_text().strip()
    assert ui.ONE_TIME_PASSWORD.match(password), f"password shown has {len(password)} chars"
    _bag(world)["one_time"] = password


@then("the account exists and its first login requires a password change")
def first_login_restricted(world: World) -> None:
    result = ui.login_result(_bag(world)["new_username"], _bag(world)["one_time"])
    assert result.get("mustChangePassword") is True


@then(parsers.parse('the labeler can sign in through the gateway with "{password}" without a forced change'))
def new_password_works(world: World, password: str) -> None:
    result = ui.login_result(_bag(world)["new_username"], password)
    assert not result.get("mustChangePassword")
    assert result.get("token")


@then("the one-time password no longer signs in")
def one_time_dead(world: World) -> None:
    resp = ui.login(_bag(world)["new_username"], _bag(world)["one_time"])
    assert resp.status_code != 200, "the one-time password still signs in after the change"


def _assert_absent(world: World, with_text: bool) -> None:
    secret = _bag(world)["one_time"]
    state = ui.browser_state(world.page, world.context)
    places = {k: v for k, v in state.items() if with_text or k != "text"}
    found = [k for k, v in places.items() if secret in v]
    assert found == [], f"one-time password found in browser {found}"
    assert secret not in json.dumps(world.page.evaluate("Object.keys(window.localStorage)"))


@then("the one-time password is absent from the URL, cookies, localStorage and sessionStorage")
def absent_no_text(world: World) -> None:
    _assert_absent(world, with_text=False)


@then("the one-time password is absent from the URL, cookies, localStorage, sessionStorage and page text")
def absent_with_text(world: World) -> None:
    _assert_absent(world, with_text=True)


# ── Thens: moderation ────────────────────────────────────────────────────
@then(parsers.parse('both assistant replies are listed as "{type_name}" rows'))
def both_listed(world: World, type_name: str) -> None:
    assert type_name == REPLY_TYPE
    page = AdminModerationPage(world.page)
    for marker in _bag(world)["review_markers"]:
        row = page.find_row(marker)
        assert row is not None, f"no row for the reply {marker!r}"
        assert REPLY_TYPE in row.inner_text(), f"row of {marker!r} is not typed {REPLY_TYPE!r}"


@then("the moderation page text has no eval wording")
def no_eval_wording(world: World) -> None:
    text = page_text(world.page)
    hits = ui.whole_word_hits(text)
    assert hits == [], f"eval wording on the moderation page: {hits}"


def _leaves(world: World, index: int) -> None:
    marker = _bag(world)["review_markers"][index]
    expect(AdminModerationPage(world.page).rows_of(marker)).to_have_count(0, timeout=timeouts.NAVIGATION)


@then("the first assistant reply leaves the queue")
def first_leaves(world: World) -> None:
    _leaves(world, 0)


@then("the second assistant reply leaves the queue")
def second_leaves(world: World) -> None:
    _leaves(world, 1)


@then("the second assistant reply is still listed")
def second_listed(world: World) -> None:
    marker = _bag(world)["review_markers"][1]
    assert AdminModerationPage(world.page).rows_of(marker).count() == 1


@then("neither assistant reply is waiting for review any more")
def none_waiting(world: World) -> None:
    tok = ui.admin_token(world)
    still = [m for m in _bag(world)["review_markers"] if ui.review_item_present(tok, m)]
    assert still == [], f"still pending in ListReviewItems: {still}"
