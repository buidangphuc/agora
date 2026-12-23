from __future__ import annotations

import importlib.util
import json
import threading
import urllib.request
from pathlib import Path

import pytest

_PATH = Path(__file__).resolve().parents[1] / "server.py"
_spec = importlib.util.spec_from_file_location("llm_fake_server_guard", _PATH)
fake = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(fake)


@pytest.fixture
def base():
    srv, state = fake.make_server("127.0.0.1", 0)
    thread = threading.Thread(target=srv.serve_forever, daemon=True)
    thread.start()
    yield f"http://127.0.0.1:{srv.server_address[1]}"
    state.stop.set()
    srv.shutdown()
    srv.server_close()


def chat(base, model, text):
    payload = {"model": model, "messages": [{"role": "user", "content": text}]}
    req = urllib.request.Request(
        base + "/v1/chat/completions",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, json.loads(resp.read())
    except urllib.error.HTTPError as err:
        return err.code, None


def content(body):
    return body["choices"][0]["message"]["content"]


def test_script_steps_follow_calls_per_gid(base):
    text = "q [[fake gid=a script=fail+pass crit=price_not_in_grounding]]"
    first = json.loads(content(chat(base, "guard-judge", text)[1]))
    second = json.loads(content(chat(base, "guard-judge", text)[1]))
    other = json.loads(content(chat(base, "guard-judge", "q [[fake gid=b script=fail]]")[1]))
    assert first == {"verdict": "fail", "critique": "price not in grounding"}
    assert second == {"verdict": "pass", "critique": ""}
    assert other["verdict"] == "fail"


def test_last_step_repeats(base):
    text = "[[fake gid=c script=fail]]"
    for _ in range(3):
        assert json.loads(content(chat(base, "guard-judge", text)[1]))["verdict"] == "fail"


def test_error_and_malformed(base):
    assert chat(base, "guard-judge", "[[fake gid=d script=error]]")[0] == 500
    status, body = chat(base, "guard-judge", "[[fake gid=e script=malformed]]")
    assert status == 200
    with pytest.raises(ValueError):
        json.loads(content(body))


def test_replier_replies_are_numbered_per_gid(base):
    text = "[[fake gid=f]]"
    first = content(chat(base, "primary", text)[1])
    second = content(chat(base, "primary", text)[1])
    assert first.endswith("#1") and second.endswith("#2")
    recorded = json.loads(
        urllib.request.urlopen(base + "/_requests?contains=gid%3Df", timeout=10).read()
    )["requests"]
    assert [r["reply"] for r in recorded] == [first, second]


def test_prompt_gets_are_recorded_with_their_version(base):
    body = json.loads(
        urllib.request.urlopen(
            base + "/api/public/v2/prompts/assistant?version=3", timeout=10
        ).read()
    )
    assert body["version"] == 3 and body["type"] == "text"
    gets = json.loads(urllib.request.urlopen(base + "/_prompt_gets", timeout=10).read())["gets"]
    assert gets == [{"path": "/api/public/v2/prompts/assistant", "query": {"version": "3"}}]
