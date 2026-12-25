from __future__ import annotations

from tests.e2e.support import eval_grpc as g

from .eval_common_steps import *  # noqa: F403


def replies(ev):
    return ev.vars.setdefault("replies", {})


def users(ev):
    return ev.vars.setdefault("users", {})


def send(ev, who, request_id, helpful):
    return ev.call(
        g.FEEDBACK, "RecordAssistantFeedback", {"requestId": request_id, "helpful": helpful}, who
    )
