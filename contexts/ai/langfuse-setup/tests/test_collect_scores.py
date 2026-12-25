from datetime import UTC, datetime

import httpx
import pytest

from langfuse_setup import definitions as d
from langfuse_setup.api import LangfuseApi
from langfuse_setup.experiment import collect_scores, summarize

SINCE = datetime(2026, 12, 1, tzinfo=UTC)
ALL_PASS = dict.fromkeys(d.EVALUATOR_NAMES, "pass")


def _scores(trace_id, verdicts):
    return [
        {"name": name, "value": verdict, "subject": {"kind": "observation", "id": "o1", "traceId": trace_id}}
        for name, verdict in verdicts.items()
    ]


class Polls:
    def __init__(self, *polls):
        self.polls = polls
        self.count = 0
        self.now = 0.0
        self.waits = []

    def handle(self, request: httpx.Request) -> httpx.Response:
        rows = self.polls[min(self.count, len(self.polls) - 1)]
        self.count += 1
        return httpx.Response(200, json={"data": rows, "meta": {}})

    def sleep(self, seconds):
        self.waits.append(seconds)
        self.now += seconds

    def collect(self, timeout=0.0):
        api = LangfuseApi("http://langfuse.test", "pk", "sk", transport=httpx.MockTransport(self.handle))
        return collect_scores(api, {"t1"}, SINCE, timeout, sleep=self.sleep, clock=lambda: self.now)


def test_scores_of_other_traces_stay_out_of_the_pass_rate():
    foreign = _scores("t9", dict.fromkeys(d.EVALUATOR_NAMES, "fail"))
    scores = Polls(_scores("t1", ALL_PASS) + foreign).collect()
    assert scores == {"t1": ALL_PASS}
    assert summarize(1, scores)["pass_rates"] == dict.fromkeys(d.EVALUATOR_NAMES, 1.0)


def test_an_unknown_evaluator_is_ignored_and_completes_no_trace():
    three = dict(list(ALL_PASS.items())[:3])
    polls = Polls(_scores("t1", {**three, "custom_check": "pass"}), _scores("t1", ALL_PASS))
    assert polls.collect(timeout=60) == {"t1": ALL_PASS}
    assert polls.count == 2


def test_collector_polls_until_every_verdict_is_there():
    two = dict(list(ALL_PASS.items())[:2])
    polls = Polls(_scores("t1", two), _scores("t1", ALL_PASS))
    assert polls.collect(timeout=60) == {"t1": ALL_PASS}
    assert polls.waits == [5.0]


def test_collector_returns_what_it_has_at_the_deadline():
    two = dict(list(ALL_PASS.items())[:2])
    polls = Polls(_scores("t1", two))
    assert polls.collect(timeout=10) == {"t1": two}
    assert polls.waits == [5.0, 5.0]


@pytest.mark.parametrize(
    ("owner", "matched"),
    [
        pytest.param({"subject": {"kind": "trace", "id": "t1"}}, True, id="score of the trace"),
        pytest.param({"traceId": "t1"}, True, id="old top-level trace id"),
        pytest.param({"subject": {"kind": "observation", "id": "t1"}}, False, id="observation id alone"),
    ],
)
def test_a_score_belongs_to_the_trace_it_names(owner, matched):
    rows = [{"name": name, "value": "pass", **owner} for name in d.EVALUATOR_NAMES]
    assert Polls(rows).collect() == ({"t1": ALL_PASS} if matched else {})
