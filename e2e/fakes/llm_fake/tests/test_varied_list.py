"""Varied-list directive: [[varied-list:N:seed]] yields N distinct Vietnamese questions."""

from __future__ import annotations

import importlib.util
import json
import threading
import urllib.request
from pathlib import Path

import pytest

_PATH = Path(__file__).resolve().parents[1] / "server.py"
_spec = importlib.util.spec_from_file_location("llm_fake_server_varied", _PATH)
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


def ask(base, text, model="default"):
    body = {"model": model, "messages": [{"role": "user", "content": text}], "stream": False}
    req = urllib.request.Request(
        base + "/v1/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        payload = json.loads(resp.read().decode())
    return json.loads(payload["choices"][0]["message"]["content"])


def prompt(n, seed, feature="price", scenario="one_match"):
    return f"Sinh câu hỏi. feature: {feature}, scenario: {scenario}. [[varied-list:{n}:{seed}]]"


def test_varied_list_returns_n_distinct_vietnamese_questions(base):
    for n in (1, 5, 50):
        items = ask(base, prompt(n, 0))
        assert isinstance(items, list)
        assert len(items) == n
        assert len(set(items)) == n
        assert all(isinstance(q, str) and q.strip() for q in items)
    assert any(ord(ch) > 127 for q in ask(base, prompt(50, 0)) for ch in q)


def test_varied_list_is_deterministic(base):
    assert ask(base, prompt(20, 3)) == ask(base, prompt(20, 3))


def test_varied_list_depends_on_seed(base):
    assert ask(base, prompt(20, 0)) != ask(base, prompt(20, 1))


def test_varied_list_depends_on_feature_and_scenario(base):
    a = ask(base, prompt(20, 0, "price", "one_match"))
    b = ask(base, prompt(20, 0, "stock", "one_match"))
    c = ask(base, prompt(20, 0, "price", "no_match"))
    assert a != b and a != c and b != c
    assert set(a).isdisjoint(b)


def test_varied_list_survives_in_system_message(base):
    body = {
        "model": "default",
        "messages": [
            {"role": "system", "content": "[[varied-list:4:0]]"},
            {"role": "user", "content": "feature: cod, scenario: no_match"},
        ],
        "stream": False,
    }
    req = urllib.request.Request(
        base + "/v1/chat/completions",
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=10) as resp:
        payload = json.loads(resp.read().decode())
    assert len(json.loads(payload["choices"][0]["message"]["content"])) == 4
