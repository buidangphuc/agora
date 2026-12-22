from __future__ import annotations

import importlib.util
import json
import threading
import urllib.parse
import urllib.request
from pathlib import Path

import pytest

_PATH = Path(__file__).resolve().parents[1] / "server.py"
_spec = importlib.util.spec_from_file_location("llm_fake_server_otlp", _PATH)
fake = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(fake)


def _varint(n: int) -> bytes:
    out = bytearray()
    while True:
        b = n & 0x7F
        n >>= 7
        if n:
            out.append(b | 0x80)
        else:
            out.append(b)
            return bytes(out)


def _field(num: int, payload: bytes) -> bytes:
    return _varint(num << 3 | 2) + _varint(len(payload)) + payload


def _str_value(s: str) -> bytes:
    return _field(1, s.encode())


def _kv(key: str, any_value: bytes) -> bytes:
    return _field(1, key.encode()) + _field(2, any_value)


def _otlp(trace_id: bytes, span_id: bytes, attrs: list[bytes]) -> bytes:
    span = _field(1, trace_id) + _field(2, span_id) + _field(5, b"shopping_assistant")
    span += b"".join(_field(9, a) for a in attrs)
    scope_spans = _field(2, span)
    resource_spans = _field(2, scope_spans)
    return _field(1, resource_spans)


@pytest.fixture
def base():
    srv, state = fake.make_server("127.0.0.1", 0)
    thread = threading.Thread(target=srv.serve_forever, daemon=True)
    thread.start()
    yield f"http://127.0.0.1:{srv.server_address[1]}"
    state.stop.set()
    srv.shutdown()
    srv.server_close()


def test_otlp_trace_is_recorded_as_a_langfuse_style_batch(base):
    tags = _field(5, _field(1, _str_value("feature:price")) + _field(1, _str_value("arm:a")))
    body = _otlp(
        bytes(range(16)),
        bytes(range(8)),
        [
            _kv("langfuse.trace.tags", tags),
            _kv("langfuse.trace.metadata.request_id", _str_value("req-otlp-1")),
            _kv("langfuse.trace.metadata.guard", _str_value('{"verdict": "pass"}')),
        ],
    )
    req = urllib.request.Request(
        base + "/api/public/otel/v1/traces",
        data=body,
        headers={"Content-Type": "application/x-protobuf"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        assert resp.status == 200
    q = urllib.parse.urlencode({"contains": "req-otlp-1"})
    with urllib.request.urlopen(f"{base}/_ingested?{q}", timeout=10) as resp:
        rows = json.loads(resp.read().decode())["ingested"]
    assert len(rows) == 1
    events = [e["body"] for e in json.loads(rows[0]["body"])["batch"]]
    assert events == [
        {
            "id": bytes(range(8)).hex(),
            "traceId": bytes(range(16)).hex(),
            "name": "shopping_assistant",
            "tags": ["feature:price", "arm:a"],
            "metadata": {"request_id": "req-otlp-1", "guard": {"verdict": "pass"}},
        }
    ]


def test_a_gid_reply_names_the_offered_product_in_bold(base):
    body = {
        "model": "primary",
        "stream": False,
        "messages": [
            {
                "role": "user",
                "content": "Câu hỏi: x [[fake gid=g1]]\nSản phẩm:\n- <listing><title>Áo khoác xanh</title> | giá 250000 VND</listing>",
            }
        ],
    }
    req = urllib.request.Request(
        base + "/v1/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        content = json.loads(resp.read().decode())["choices"][0]["message"]["content"]
    assert content.startswith("[primary] ")
    assert "**Áo khoác xanh**" in content
    assert content.endswith("#1")


def test_otlp_observation_output_is_recorded_as_parsed_output(base):
    output = {
        "answer": "Áo khoác 250000 VND",
        "cards": [{"listing_id": "l-1", "title": "Áo khoác"}],
    }
    body = _otlp(
        bytes(range(16, 32)),
        bytes(range(8, 16)),
        [
            _kv("langfuse.trace.metadata.request_id", _str_value("req-otlp-2")),
            _kv("langfuse.observation.output", _str_value(json.dumps(output))),
        ],
    )
    req = urllib.request.Request(
        base + "/api/public/otel/v1/traces",
        data=body,
        headers={"Content-Type": "application/x-protobuf"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        assert resp.status == 200
    q = urllib.parse.urlencode({"contains": "req-otlp-2"})
    with urllib.request.urlopen(f"{base}/_ingested?{q}", timeout=10) as resp:
        rows = json.loads(resp.read().decode())["ingested"]
    events = [e["body"] for e in json.loads(rows[0]["body"])["batch"]]
    assert events[0]["output"] == output


def test_otlp_user_id_and_observation_metadata_are_recorded(base):
    body = _otlp(
        bytes(range(16)),
        bytes(range(8)),
        [
            _kv("user.id", _str_value("pseudonym-1")),
            _kv("langfuse.observation.metadata.request_id", _str_value("req-otlp-3")),
        ],
    )
    req = urllib.request.Request(
        base + "/api/public/otel/v1/traces",
        data=body,
        headers={"Content-Type": "application/x-protobuf"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        assert resp.status == 200
    q = urllib.parse.urlencode({"contains": "req-otlp-3"})
    with urllib.request.urlopen(f"{base}/_ingested?{q}", timeout=10) as resp:
        rows = json.loads(resp.read().decode())["ingested"]
    events = [e["body"] for e in json.loads(rows[0]["body"])["batch"]]
    assert events[0]["userId"] == "pseudonym-1"
    assert events[0]["observationMetadata"] == {"request_id": "req-otlp-3"}
