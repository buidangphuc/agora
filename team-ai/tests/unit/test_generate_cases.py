from __future__ import annotations

import hashlib
import json
import re
import threading
import time
from collections.abc import Callable
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from typing import Any

import pytest
from langchain_core.language_models.chat_models import BaseChatModel
from langchain_core.messages import AIMessage
from langchain_core.outputs import ChatGeneration, ChatResult

from app.core.config import get_settings
from app.modules.ai.llm.router import ModelRouter

FEATURES = ["price", "stock", "returns", "cod", "general"]
SCENARIOS = ["one_match", "many_matches", "no_match", "out_of_scope"]
CELLS = [(f, s) for f in FEATURES for s in SCENARIOS]
PUBLIC_KEY = "pk-lf-PUBLICSENTINEL123"
SECRET_KEY = "sk-lf-SECRETSENTINEL456"
EMAIL = "nguyen.van.a@example.com"
PHONE = "0912345678"
UUID = "123e4567-e89b-12d3-a456-426614174000"


class FakeLangfuse:
    def __init__(self) -> None:
        self.lock = threading.Lock()
        self.datasets: dict[str, dict] = {}
        self.items: dict[str, dict[str, dict]] = {}
        self.requests: list[tuple[str, str]] = []

    def names(self) -> set[str]:
        return set(self.items)

    def count(self, name: str) -> int:
        return len(self.items.get(name, {}))

    def ids(self, name: str) -> set[str]:
        return set(self.items.get(name, {}))

    def items_of(self, name: str) -> list[dict]:
        return list(self.items.get(name, {}).values())


def _dataset_body(name: str) -> dict:
    return {
        "id": f"ds-{name}",
        "name": name,
        "description": None,
        "metadata": None,
        "projectId": "proj",
        "createdAt": "2026-01-01T00:00:00.000Z",
        "updatedAt": "2026-01-01T00:00:00.000Z",
    }


def _item_body(dataset: str, body: dict) -> dict:
    return {
        "id": body.get("id") or f"gen-{time.monotonic_ns()}",
        "status": "ACTIVE",
        "datasetId": f"ds-{dataset}",
        "datasetName": dataset,
        "input": body.get("input"),
        "expectedOutput": body.get("expectedOutput"),
        "metadata": body.get("metadata"),
        "sourceTraceId": None,
        "sourceObservationId": None,
        "createdAt": "2026-01-01T00:00:00.000Z",
        "updatedAt": "2026-01-01T00:00:00.000Z",
    }


def _make_handler(state: FakeLangfuse):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args: Any) -> None:
            return

        def _send(self, code: int, payload: Any) -> None:
            raw = json.dumps(payload).encode()
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def _body(self) -> dict:
            length = int(self.headers.get("Content-Length") or 0)
            raw = self.rfile.read(length) if length else b""
            try:
                return json.loads(raw) if raw else {}
            except ValueError:
                return {}

        def do_POST(self) -> None:
            body = self._body()
            path = self.path.split("?")[0]
            with state.lock:
                state.requests.append(("POST", path))
                if path.endswith("/dataset-items"):
                    dataset = body.get("datasetName", "")
                    state.datasets.setdefault(dataset, _dataset_body(dataset))
                    item = _item_body(dataset, body)
                    state.items.setdefault(dataset, {})[item["id"]] = item
                    self._send(200, item)
                    return
                if path.endswith("/datasets"):
                    name = body.get("name", "")
                    state.datasets[name] = _dataset_body(name)
                    self._send(200, state.datasets[name])
                    return
            self._send(200, {})

        def do_GET(self) -> None:
            path = self.path.split("?")[0]
            query = self.path.partition("?")[2]
            with state.lock:
                state.requests.append(("GET", path))
                if path.endswith("/dataset-items"):
                    match = re.search(r"datasetName=([^&]+)", query)
                    from urllib.parse import unquote

                    name = unquote(match.group(1)) if match else ""
                    data = list(state.items.get(name, {}).values())
                    self._send(
                        200,
                        {
                            "data": data,
                            "meta": {
                                "page": 1,
                                "limit": max(len(data), 50),
                                "totalItems": len(data),
                                "totalPages": 1,
                            },
                        },
                    )
                    return
                match = re.search(r"/datasets/([^/]+)$", path)
                if match:
                    from urllib.parse import unquote

                    name = unquote(match.group(1))
                    if name in state.datasets:
                        self._send(200, state.datasets[name])
                    else:
                        self._send(404, {"message": "not found"})
                    return
            self._send(200, {})

    return Handler


@pytest.fixture
def langfuse(monkeypatch: pytest.MonkeyPatch):
    state = FakeLangfuse()
    server = ThreadingHTTPServer(("127.0.0.1", 0), _make_handler(state))
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    url = f"http://127.0.0.1:{server.server_address[1]}"
    _env(monkeypatch, url)
    yield state
    server.shutdown()
    server.server_close()


def _env(monkeypatch: pytest.MonkeyPatch, url: str) -> None:
    monkeypatch.setenv("LANGFUSE_PUBLIC_KEY", PUBLIC_KEY)
    monkeypatch.setenv("LANGFUSE_SECRET_KEY", SECRET_KEY)
    monkeypatch.setenv("LANGFUSE_BASE_URL", url)
    monkeypatch.setenv("LANGFUSE_HOST", url)
    monkeypatch.delenv("CHAT_MODEL", raising=False)
    clear = getattr(get_settings, "cache_clear", None)
    if clear:
        clear()


class _ScriptedModel(BaseChatModel):
    responder: Callable[[str, int], list[str]]
    record: Callable[[str], int]

    @property
    def _llm_type(self) -> str:
        return "scripted-fake"

    def _generate(self, messages, stop=None, run_manager=None, **kwargs) -> ChatResult:
        prompt = "\n".join(str(m.content) for m in messages)
        texts = self.responder(prompt, self.record(prompt))
        return ChatResult(
            generations=[
                ChatGeneration(
                    message=AIMessage(content=json.dumps(texts, ensure_ascii=False))
                )
            ]
        )


def _install(
    monkeypatch: pytest.MonkeyPatch, responder: Callable[[str, int], list[str]]
) -> list[str]:
    prompts: list[str] = []

    def record(prompt: str) -> int:
        prompts.append(prompt)
        return len(prompts) - 1

    model = _ScriptedModel(responder=responder, record=record)
    monkeypatch.setattr(ModelRouter, "chat_model", lambda self, role="default": model)
    return prompts


def _hashed_questions(prompt: str, count: int = 50) -> list[str]:
    tag = hashlib.sha1(prompt.encode()).hexdigest()[:8]
    return [f"câu hỏi mẫu {tag} số {i}" for i in range(count)]


def _run(argv: list[str] | None = None) -> int:
    import importlib

    generate_cases = importlib.import_module("scripts.generate_cases")
    try:
        generate_cases.main(argv or [])
    except SystemExit as exc:
        code = exc.code
        return 0 if code is None else int(code)
    return 0


def _text_of(item: dict) -> str:
    value = item["input"]
    if isinstance(value, str):
        return value
    if isinstance(value, dict):
        for key in ("message", "text", "question", "query"):
            if isinstance(value.get(key), str):
                return value[key]
    return json.dumps(value, ensure_ascii=False)


def _norm(text: str) -> str:
    return " ".join(text.lower().split())


def test_item_id_is_stable_and_upserts(monkeypatch, langfuse):
    _install(monkeypatch, lambda prompt, n: _hashed_questions(prompt))
    assert _run() == 0
    first = {name: langfuse.ids(name) for name in langfuse.names()}
    assert len(first) == 20
    for feature, scenario in CELLS:
        assert f"assistant-{feature}-{scenario}" in first
    for name, ids in first.items():
        assert 45 <= len(ids) <= 50, name
        for item in langfuse.items_of(name):
            assert item["metadata"]["source"] == "synthetic", name
            assert not item.get("expectedOutput"), name
    assert _run(["--seed", "0"]) == 0
    second = {name: langfuse.ids(name) for name in langfuse.names()}
    assert second == first


def test_item_id_is_stable_and_upserts_id_format_and_metadata(monkeypatch, langfuse):
    _install(monkeypatch, lambda prompt, n: [f"câu hỏi mẫu số {i}" for i in range(50)])
    assert _run() == 0
    name = "assistant-price-one_match"
    items = langfuse.items_of(name)
    assert len(items) == 50
    for item in items:
        assert re.fullmatch(r"[0-9a-f]{32}", item["id"])
        expected = hashlib.sha256(
            f"price|one_match|{_norm(_text_of(item))}".encode()
        ).hexdigest()[:32]
        assert item["id"] == expected
        meta = item["metadata"]
        assert meta["source"] == "synthetic"
        assert meta["feature"] == "price"
        assert meta["scenario"] == "one_match"
        assert meta["lang"]
        assert meta["generator_model"]
        assert not item.get("expectedOutput")


def test_item_id_is_stable_and_upserts_same_text_in_two_cells_differ(
    monkeypatch, langfuse
):
    _install(monkeypatch, lambda prompt, n: [f"câu hỏi mẫu số {i}" for i in range(50)])
    assert _run() == 0
    a = langfuse.ids("assistant-price-one_match")
    b = langfuse.ids("assistant-price-no_match")
    assert a and b and a.isdisjoint(b)


def test_seed_reaches_varied_list_directive(monkeypatch, langfuse):
    prompts = _install(monkeypatch, lambda prompt, n: _hashed_questions(prompt))
    assert _run() == 0
    assert any("[[varied-list:50:0]]" in p for p in prompts)
    assert all("[[varied-list:50:0]]" in p for p in prompts[:20])
    prompts.clear()
    assert _run(["--seed", "7"]) == 0
    assert all("[[varied-list:50:7]]" in p for p in prompts[:20])


def test_shortfall_exits_1_and_keeps_other_cells(monkeypatch, langfuse, capsys):
    counter = {"n": 0}

    def responder(prompt: str, call: int) -> list[str]:
        short = call in (2, 3, 4)
        size = 10 if short else 50
        base = counter["n"]
        counter["n"] += size
        return [f"câu hỏi duy nhất {base + i}" for i in range(size)]

    prompts = _install(monkeypatch, responder)
    assert _run() == 1
    assert len(prompts) == 2 + 3 + 17
    sizes = {name: langfuse.count(name) for name in langfuse.names()}
    short = [name for name, n in sizes.items() if n < 45]
    assert len(short) == 1
    assert sizes[short[0]] == 30
    assert sum(1 for n in sizes.values() if 45 <= n <= 50) == 19
    out = capsys.readouterr()
    text = out.out + out.err
    _, feature, scenario = short[0].split("-", 2)
    assert feature in text and scenario in text
    assert "30" in text
    assert PUBLIC_KEY not in text and SECRET_KEY not in text


def test_pii_shaped_inputs_dropped(monkeypatch, langfuse):
    def responder(prompt: str, call: int) -> list[str]:
        clean = [f"câu hỏi sạch {call} số {i}" for i in range(40)]
        pii = [
            f"liên hệ {EMAIL} giúp tôi {call}",
            f"gọi số {PHONE} nhé {call}",
            f"mã đơn {UUID} {call}",
            f"gọi +84 912 345 678 nhé {call}",
            f"gửi tới a_b{call}@mail.vn ngay",
            f"điện thoại 0987 654 321 {call}",
            f"mã 9f8e7d6c-5b4a-3210-fedc-ba9876543210 số {call}",
            f"phone 090-123-4567 số {call}",
            f"email Test.User{call}@Example.org",
        ]
        return clean + pii

    _install(monkeypatch, responder)
    assert _run() == 0
    assert len(langfuse.names()) == 20
    for name in langfuse.names():
        items = langfuse.items_of(name)
        assert 45 <= len(items) <= 50, name
        for item in items:
            text = json.dumps(item["input"], ensure_ascii=False)
            assert "@" not in text
            assert PHONE not in text and "912 345 678" not in text
            assert re.search(r"[0-9a-f]{8}-[0-9a-f]{4}-", text) is None
            assert "654 321" not in text and "090-123" not in text


def test_langfuse_down_exits_1(monkeypatch, capsys):
    _install(monkeypatch, lambda prompt, n: _hashed_questions(prompt))
    _env(monkeypatch, "http://127.0.0.1:1")
    started = time.monotonic()
    assert _run() == 1
    assert time.monotonic() - started < 30
    out = capsys.readouterr()
    assert "langfuse" in out.err
    assert PUBLIC_KEY not in out.out + out.err
    assert SECRET_KEY not in out.out + out.err


def test_prompt_contains_only_labels(monkeypatch, langfuse):
    prompts = _install(
        monkeypatch,
        lambda prompt, n: _hashed_questions(prompt, 30)
        if n == 0
        else _hashed_questions(prompt),
    )
    assert _run() == 0
    first_round = [prompts[0], prompts[1]]
    assert "50" in prompts[0]
    for prompt in prompts:
        assert re.search(r"@|https?://", prompt) is None
        assert re.search(r"\b0\d{9,10}\b", prompt) is None
        assert re.search(r"[0-9a-f]{8}-[0-9a-f]{4}-", prompt) is None
        assert PUBLIC_KEY not in prompt and SECRET_KEY not in prompt
        assert "127.0.0.1" not in prompt
        assert "câu hỏi mẫu" not in prompt
    assert first_round[0] != first_round[1]
    assert len(set(prompts)) >= 20


@pytest.mark.parametrize(
    ("public", "secret"),
    [("", SECRET_KEY), (PUBLIC_KEY, ""), ("", "")],
)
def test_missing_langfuse_keys_exit_1_without_printing_keys(
    monkeypatch, langfuse, capsys, public, secret
):
    prompts = _install(monkeypatch, lambda prompt, n: _hashed_questions(prompt))
    monkeypatch.setenv("LANGFUSE_PUBLIC_KEY", public)
    monkeypatch.setenv("LANGFUSE_SECRET_KEY", secret)
    clear = getattr(get_settings, "cache_clear", None)
    if clear:
        clear()
    assert _run() == 1
    out = capsys.readouterr()
    assert "langfuse-config" in out.err
    text = out.out + out.err
    assert PUBLIC_KEY not in text and SECRET_KEY not in text
    assert langfuse.requests == []
    assert langfuse.names() == set()
    assert prompts == []


def test_missing_langfuse_keys_unset_exit_1(monkeypatch, langfuse, capsys):
    _install(monkeypatch, lambda prompt, n: _hashed_questions(prompt))
    monkeypatch.delenv("LANGFUSE_PUBLIC_KEY", raising=False)
    monkeypatch.delenv("LANGFUSE_SECRET_KEY", raising=False)
    clear = getattr(get_settings, "cache_clear", None)
    if clear:
        clear()
    assert _run() == 1
    assert "langfuse-config" in capsys.readouterr().err
    assert langfuse.requests == []
