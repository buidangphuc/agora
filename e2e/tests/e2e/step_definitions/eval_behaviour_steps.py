from __future__ import annotations

from datetime import datetime, timedelta, timezone

from pytest_bdd import parsers, step, then

from tests.e2e.support import eval_grpc as g
from tests.e2e.support import eval_stack as st

from .eval_common_steps import *  # noqa: F403
from .eval_covert_steps import *  # noqa: F403
from .eval_covert_steps import replies, send, users


def noon(ev) -> datetime:
    return datetime.combine(ev.day, datetime.min.time(), tzinfo=timezone.utc) + timedelta(hours=12)


def make_replies(ev, name, n, repeat=False):
    user = users(ev)[name]
    hmac_user = st.hmac_user_of(user["id"])
    seeds = []
    for i in range(n):
        question = None
        when = noon(ev)
        if repeat and i == n - 1:
            question = seeds[n - 2].question
            when = noon(ev) + timedelta(minutes=5)
        seeds += ev.seed(
            1,
            scenario=None,
            synthetic=False,
            hmac_user=hmac_user,
            label="BH",
            question=question,
            ts=when,
            wait=False,
        )
    ev.wait_snapshotted(seeds)
    replies(ev)[name] = seeds[0]
    ev.vars.setdefault("reply_lists", {})[name] = seeds


@step(
    parsers.re(
        r'a consenting buyer "(?P<name>[^"]+)" with (?P<n>\d+) snapshotted repl(?:y|ies)'
        r"(?P<rep> where reply \d+ repeats the question of reply \d+)?"
    )
)
def given_consenting_with_replies(ev, name, n, rep):
    user = st.register_buyer(True)
    ev.set_principal(name, g.buyer(user["id"]))
    users(ev)[name] = user
    make_replies(ev, name, int(n), bool(rep))


@step(parsers.re(r'"(?P<who>[^"]+)" has sent a thumb for reply 1'))
def given_thumb(ev, who):
    res = send(ev, who, ev.vars["reply_lists"][who][0].request_id, True)
    assert res.ok and res.body.get("stored"), f"{res.code} {res.body}"


@step(parsers.re(r'"(?P<who>[^"]+)" withdraws analytics consent'))
def when_withdraw(ev, who):
    st.analytics_consent(users(ev)[who], False)


def row(ev, name, idx, action):
    return {
        "action": action,
        "principal_id": users(ev)[name]["id"],
        "impression_id": (ev.vars.get("reply_lists", {}).get(name) or [replies(ev)[name]])[
            idx - 1
        ].request_id,
    }


@step(
    parsers.re(
        r'the export holds a card click on reply (?P<a>\d+) and a card click on reply (?P<b>\d+) of "(?P<name>[^"]+)"'
    )
)
def given_export_two_clicks(ev, a, b, name):
    st.write_export([row(ev, name, int(a), "card_click"), row(ev, name, int(b), "card_click")])


@step(parsers.re(r'the export holds a card click on reply (?P<a>\d+) of "(?P<name>[^"]+)"'))
def given_export_click(ev, a, name):
    st.write_export([row(ev, name, int(a), "card_click")])


@step(
    parsers.re(
        r"within (?P<s>\d+) seconds (?P<b>\d+) behaviour labels and (?P<t>\d+) buyer thumb are stored"
    )
)
def then_stored_counts(ev, s, b, t):
    def ok():
        return st.count("eval_labels", "source = 'behaviour'") == int(b) and st.count(
            "eval_labels", "source = 'buyer_thumb'"
        ) == int(t)

    assert st.wait_until(ok, float(s), 3), "covert labels were not stored in time"


def user_rows(ev, name) -> int:
    return st.count(
        "eval_labels", f"{st.COLS['label_user']}::text = {st.sql_lit(users(ev)[name]['id'])}"
    )


@then(parsers.re(r'within (?P<s>\d+) seconds no covert label of "(?P<name>[^"]+)" remains'))
def then_swept(ev, s, name):
    assert st.wait_until(
        lambda: user_rows(ev, name) == 0, float(s), 3
    ), f"{user_rows(ev, name)} rows remain"


@then(parsers.re(r'the covert labels of "(?P<name>[^"]+)" remain'))
def then_kept(ev, name):
    assert user_rows(ev, name) == 1
