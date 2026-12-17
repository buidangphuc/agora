"""Judge replies: structured-output and tool-calling judge requests get a score back."""

from __future__ import annotations

import importlib.util
import json
import threading
import urllib.error
import urllib.request
from pathlib import Path

import pytest

_PATH = Path(__file__).resolve().parents[1] / "server.py"
_spec = importlib.util.spec_from_file_location("llm_fake_server_judge", _PATH)
fake = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(fake)

TOOL = {
    "type": "function",
    "function": {
        "name": "submit_score",
        "description": "Submit the score",
        "parameters": {"type": "object", "properties": {"score": {"type": "number"}}},
    },
}


@pytest.fixture
def base():
    srv, state = fake.make_server("127.0.0.1", 0)
    thread = threading.Thread(target=srv.serve_forever, daemon=True)
    thread.start()
    yield f"http://127.0.0.1:{srv.server_address[1]}"
    state.stop.set()
    srv.shutdown()
    srv.server_close()


def post(base, path, payload):
    req = urllib.request.Request(
        base + path,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, resp.read().decode()
    except urllib.error.HTTPError as err:
        return err.code, err.read().decode()


def judge_body(text="grade this", stream=False, tools=(TOOL,), model="judge"):
    body = {
        "model": model,
        "messages": [
            {"role": "system", "content": "you are a judge"},
            {"role": "user", "content": text},
        ],
        "stream": stream,
    }
    if tools is not None:
        body["tools"] = list(tools)
    return body


def tool_call(message):
    calls = message["tool_calls"]
    assert len(calls) == 1
    return calls[0]


def test_default_score(base):
    status, text = post(base, "/v1/chat/completions", judge_body())
    assert status == 200
    choice = json.loads(text)["choices"][0]
    assert choice["finish_reason"] == "tool_calls"
    call = tool_call(choice["message"])
    assert call["function"]["name"] == "submit_score"
    args = json.loads(call["function"]["arguments"])
    assert args["score"] == 0.8
    assert args["reasoning"]


def test_directive_score(base):
    body = judge_body()
    body["messages"].insert(0, {"role": "system", "content": "[[fake judge_score=0.2]]"})
    status, text = post(base, "/v1/chat/completions", body)
    assert status == 200
    call = tool_call(json.loads(text)["choices"][0]["message"])
    assert json.loads(call["function"]["arguments"])["score"] == 0.2


def test_out_of_range_rejected(base):
    status, text = post(base, "/v1/chat/completions", judge_body("[[fake judge_score=1.5]]"))
    assert status == 400
    assert "error" in json.loads(text)


def test_non_numeric_rejected(base):
    status, text = post(base, "/v1/chat/completions", judge_body("[[fake judge_score=high]]"))
    assert status == 400
    assert "error" in json.loads(text)


def test_streaming_tool_call(base):
    status, text = post(
        base, "/v1/chat/completions", judge_body("[[fake judge_score=0.4]]", stream=True)
    )
    assert status == 200
    events = [line[6:] for line in text.splitlines() if line.startswith("data: ")]
    assert events[-1] == "[DONE]"
    chunks = [json.loads(e) for e in events[:-1]]
    name = ""
    arguments = ""
    finish = None
    for chunk in chunks:
        for choice in chunk["choices"]:
            for delta_call in choice["delta"].get("tool_calls") or []:
                fn = delta_call.get("function", {})
                name += fn.get("name") or ""
                arguments += fn.get("arguments") or ""
            finish = choice["finish_reason"] or finish
    assert name == "submit_score"
    assert json.loads(arguments)["score"] == 0.4
    assert finish == "tool_calls"


def test_judge_mode_500(base):
    assert post(base, "/_mode", {"judge": "500"})[0] == 200
    status, _ = post(base, "/v1/chat/completions", judge_body())
    assert status == 500


def test_no_tools_unchanged(base):
    status, text = post(base, "/v1/chat/completions", judge_body(tools=None, model="primary"))
    assert status == 200
    message = json.loads(text)["choices"][0]["message"]
    assert message["content"].startswith("[primary] ")
    assert "tool_calls" not in message


SCHEMA_FORMAT = {
    "type": "json_schema",
    "json_schema": {
        "name": "response",
        "strict": True,
        "schema": {
            "type": "object",
            "properties": {"reasoning": {"type": "string"}, "score": {"type": "number"}},
            "required": ["reasoning", "score"],
        },
    },
}


def structured_body(text="grade this"):
    return {
        "model": "judge",
        "messages": [{"role": "user", "content": text}],
        "response_format": SCHEMA_FORMAT,
    }


def test_structured_output_default_score(base):
    status, raw = post(base, "/v1/chat/completions", structured_body())
    assert status == 200
    content = json.loads(json.loads(raw)["choices"][0]["message"]["content"])
    assert content["score"] == 0.8
    assert content["reasoning"]


def test_structured_output_directive_score(base):
    status, raw = post(base, "/v1/chat/completions", structured_body("x [[fake judge_score=0.2]]"))
    assert status == 200
    assert json.loads(json.loads(raw)["choices"][0]["message"]["content"])["score"] == 0.2


def test_structured_output_invalid_directive_rejected(base):
    status, _ = post(base, "/v1/chat/completions", structured_body("[[fake judge_score=2]]"))
    assert status == 400


def test_structured_output_follows_schema_fields(base):
    body = structured_body()
    body["response_format"]["json_schema"]["schema"]["properties"] = {
        "scoreExplanation": {"type": "string"},
        "score": {"type": "number"},
    }
    status, raw = post(base, "/v1/chat/completions", body)
    assert status == 200
    content = json.loads(json.loads(raw)["choices"][0]["message"]["content"])
    assert content == {"scoreExplanation": "llm-fake fixed judgement", "score": 0.8}


def enum_body(text="grade this", score_schema=None):
    body = structured_body(text)
    body["response_format"]["json_schema"]["schema"]["properties"] = {
        "reasoning": {"type": "string"},
        "score": score_schema or {"type": "string", "enum": ["pass", "fail"]},
    }
    return body


def reply_content(raw):
    return json.loads(json.loads(raw)["choices"][0]["message"]["content"])


def test_enum_verdict_default_pass(base):
    status, raw = post(base, "/v1/chat/completions", enum_body())
    assert status == 200
    assert reply_content(raw) == {"reasoning": "llm-fake fixed judgement", "score": "pass"}


def test_verdict_directive_fail(base):
    status, raw = post(base, "/v1/chat/completions", enum_body("x [[fake judge_verdict=fail]]"))
    assert status == 200
    assert reply_content(raw) == {"reasoning": "llm-fake fixed judgement", "score": "fail"}


def test_verdict_directive_boolean(base):
    body = enum_body("x [[fake judge_verdict=fail]]", {"type": "boolean"})
    status, raw = post(base, "/v1/chat/completions", body)
    assert status == 200
    assert reply_content(raw)["score"] is False
    status, raw = post(base, "/v1/chat/completions", enum_body("x", {"type": "boolean"}))
    assert status == 200
    assert reply_content(raw)["score"] is True


def test_invalid_verdict_rejected(base):
    status, text = post(base, "/v1/chat/completions", enum_body("[[fake judge_verdict=maybe]]"))
    assert status == 400
    assert "error" in json.loads(text)
