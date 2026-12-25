import json
from datetime import datetime

import httpx
import pytest

from langfuse_setup.ai import LangfuseTraces
from langfuse_setup.api import LangfuseApi


class TraceStore:
    def __init__(self, reply):
        self.reply = reply
        self.reads = []
        self.batches = []

    def handle(self, request: httpx.Request) -> httpx.Response:
        if request.method == "POST":
            assert request.url.path == "/api/public/ingestion"
            self.batches.append(json.loads(request.content)["batch"])
            return httpx.Response(207, json={"successes": [], "errors": []})
        self.reads.append(request.url)
        return httpx.Response(200, json=self.reply)

    def traces(self):
        transport = httpx.MockTransport(self.handle)
        return LangfuseTraces(LangfuseApi("http://langfuse.test", "pk", "sk", transport=transport))


@pytest.mark.parametrize(
    ("trace", "tags", "metadata"),
    [
        pytest.param(
            {"tags": ["assistant", "synthetic"], "metadata": {"request_id": "r1", "gold_verdict": "old"}},
            ["assistant", "synthetic", "scenario:one_match"],
            {"request_id": "r1", "gold_verdict": "pass"},
            id="kept and joined",
        ),
        pytest.param(
            {"tags": ["scenario:one_match", "assistant"], "metadata": {}},
            ["scenario:one_match", "assistant"],
            {"gold_verdict": "pass"},
            id="known tag not repeated",
        ),
        pytest.param(
            {"tags": None, "metadata": None},
            ["scenario:one_match"],
            {"gold_verdict": "pass"},
            id="empty trace",
        ),
    ],
)
def test_patch_keeps_what_the_trace_has_and_the_new_value_wins(trace, tags, metadata):
    store = TraceStore({"id": "t1", **trace})

    store.traces().patch("t1", add_tags=["scenario:one_match"], metadata={"gold_verdict": "pass"})

    assert [url.path for url in store.reads] == ["/api/public/traces/t1"]
    ((event,),) = store.batches
    assert event["type"] == "trace-create"
    assert event["body"] == {"id": "t1", "tags": tags, "metadata": metadata}
    assert event["timestamp"].endswith("Z")
    assert datetime.fromisoformat(event["timestamp"]).tzinfo is not None


@pytest.mark.parametrize(
    ("reply", "found"),
    [({"data": [{"id": "t1"}]}, "t1"), ({"data": []}, None), ({"data": None}, None), (None, None)],
)
def test_find_looks_up_one_trace_by_its_request_id(reply, found):
    store = TraceStore(reply)

    assert store.traces().find("r1") == found

    (url,) = store.reads
    assert (url.path, url.params["limit"]) == ("/api/public/traces", "1")
    (condition,) = json.loads(url.params["filter"])
    assert condition == {
        "type": "stringObject",
        "column": "metadata",
        "key": "request_id",
        "operator": "=",
        "value": "r1",
    }
