import json
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest
from fakeredis import FakeAsyncRedis
from langchain_core.messages import HumanMessage

from app.modules.ai.llm.runtime import build_llm_instance
from app.modules.business.chat.factory import build_chat_service
from app.modules.platform.quota.factory import (
    build_memory_quota_store,
    build_quota_service,
)
from tests.factories import build_test_settings

RATE_LIMITED = {
    "error": {
        "message": "Rate limit reached for requests",
        "type": "requests",
        "param": None,
        "code": "rate_limit_exceeded",
    }
}


def _chunk(model: str, delta: dict, finish: str | None = None) -> dict:
    return {
        "id": "chatcmpl-1",
        "object": "chat.completion.chunk",
        "created": 1766534400,
        "model": model,
        "choices": [{"index": 0, "delta": delta, "finish_reason": finish}],
    }


@pytest.fixture
def provider(monkeypatch):
    seen: list[str] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self):
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            model = body["model"]
            seen.append(model)
            if model == "primary":
                payload = json.dumps(RATE_LIMITED).encode()
                self.send_response(429)
                self.send_header("Content-Type", "application/json")
                self.send_header("Retry-After", "0")
            else:
                events = [
                    _chunk(model, {"role": "assistant", "content": ""}),
                    _chunk(model, {"content": f"{model} says "}),
                    _chunk(model, {"content": "hello"}),
                    _chunk(model, {}, "stop"),
                ]
                payload = b"".join(
                    b"data: " + json.dumps(event).encode() + b"\n\n" for event in events
                )
                payload += b"data: [DONE]\n\n"
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)

        def log_message(self, format, *args):
            pass

    server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
    thread = threading.Thread(target=server.serve_forever)
    thread.start()
    monkeypatch.setenv("OPENAI_BASE_URL", f"http://127.0.0.1:{server.server_port}/v1")
    monkeypatch.setenv("OPENAI_API_KEY", "unused")
    yield seen
    server.shutdown()
    server.server_close()
    thread.join()


async def test_http_429_from_the_real_client_falls_back_to_the_next_target(provider):
    settings = build_test_settings(
        CHAT_MODEL="openai:primary",
        CHAT_FALLBACK_MODELS="openai:fb1,openai:fb2",
        LLM_MAX_RETRIES=0,
    )
    instance = build_llm_instance(settings, instance_id="t", service_name="test")

    text = [
        str(chunk.content)
        async for chunk in instance.astream(
            [HumanMessage(content="hi")], first_token_timeout=5.0
        )
        if chunk.content
    ]

    assert "".join(text) == "fb1 says hello"
    assert provider == ["primary", "fb1"]


async def test_the_chat_service_asks_only_a_healthy_primary(provider):
    chat = build_chat_service(
        build_test_settings(
            CHAT_BACKEND="llm_router",
            CHAT_MODEL="openai:healthy",
            CHAT_FALLBACK_MODELS="openai:fb1,openai:fb2",
        ),
        quota=build_quota_service(build_memory_quota_store()),
        redis=FakeAsyncRedis(decode_responses=True),
    )

    deltas = [
        delta
        async for delta in chat.stream(
            "hello",
            session_id="s1",
            principal_id="u1",
            request_id="r1",
            deadline_seconds=None,
        )
    ]

    assert "".join(deltas) == "healthy says hello"
    assert provider == ["healthy"]
