"""System prompt, session history, redaction and assistant logs (spec requirements 6 and 7).

What the model actually received is read from the fake provider's record of the request
(`GET /_requests?contains=<tag>`), so the assertions are on the real wire payload.
"""

from __future__ import annotations

import re
import time

from pytest_bdd import parsers, then, when

from tests.e2e.support import apr_support as apr
from tests.e2e.support.world import World

# Any of the usual shapes of a redaction marker: [REDACTED_PHONE], <PHONE>, ***, "redacted"...
MARKER = re.compile(r"(?i)redact|masked|\*{2,}|\[[A-Z_]{3,}\]|<[A-Z_]{3,}>|█")


def _x(world: World) -> dict:
    return world.state.extra


def _first_request(tag: str) -> dict:
    rows = apr.fake_requests(tag)
    assert rows, f"the fake provider received no request containing {tag!r}"
    return rows[0]


def _messages(row: dict) -> list[dict]:
    return row["body"]["messages"]


# ── system prompt ────────────────────────────────────────────────────────
# ── history ──────────────────────────────────────────────────────────────
# ── redaction ────────────────────────────────────────────────────────────
@when(parsers.parse('the buyer streams "{text}"'))
def stream_text(world: World, text: str) -> None:
    x = _x(world)
    x["apr_tag"] = apr.tag()
    x["apr_reply"] = apr.stream(x["apr_token"], text, tagged=x["apr_tag"])
    assert x["apr_reply"].ok, x["apr_reply"].describe()


def _user_text(world: World) -> str:
    row = _first_request(_x(world)["apr_tag"])
    users = [m["content"] for m in _messages(row) if m["role"] == "user"]
    assert users, _messages(row)
    return users[-1]


@then(
    'the request the fake provider received contains redaction markers and neither "0912 345 678" nor "079123456789"'
)
def phone_and_id_masked(world: World) -> None:
    row = _first_request(_x(world)["apr_tag"])
    wire = str(_messages(row))
    user = _user_text(world)
    assert "0912 345 678" not in wire and "079123456789" not in wire, user
    assert MARKER.search(user), f"no redaction marker in the model input: {user!r}"


# ── assistant logs ───────────────────────────────────────────────────────
@when(
    'the buyer asks the Shopping Assistant through the gateway a question containing "a.b@example.com"'
)
def ask_assistant(world: World) -> None:
    x = _x(world)
    x["apr_since"] = apr.log_start()
    resp = apr.assistant_call(x["apr_token"], "Please email me at a.b@example.com about a laptop")
    assert resp.status_code == 200, (resp.status_code, resp.text[:300])
    time.sleep(2)  # let team-ai flush its log line


@then('no team-ai log line contains "a.b@example.com"')
def log_has_no_email(world: World) -> None:
    logs = apr.ai_logs(_x(world)["apr_since"])
    offending = [line for line in logs.splitlines() if "a.b@example.com" in line]
    assert logs.strip(), "team-ai wrote no log at all since the call, so the check proves nothing"
    assert not offending, offending[:3]
