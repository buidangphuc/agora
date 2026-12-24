"""Faults and reply shapes of the embedding upstream behind /embed."""

from __future__ import annotations

import asyncio
import json
from collections.abc import Callable

import httpx
import pytest
from httpx import ASGITransport

from tests.test_router import get_test_app

Reply = Callable[[], httpx.Response]
TEXTS = ["a", "bb"]
VECTORS = [[1.0, 0.5], [2.0, 0.5]]


def answer(status: int, body: object) -> Reply:
    return lambda: httpx.Response(status, json=body)


def refuse() -> httpx.Response:
    raise httpx.ConnectError("connection refused")


class ScriptedUpstream(httpx.AsyncBaseTransport):
    def __init__(self, embed: Reply, fallback: Reply = refuse) -> None:
        self.replies = {"/embed": embed, "/v1/embeddings": fallback}
        self.calls: list[tuple[str, dict]] = []

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        self.calls.append((request.url.path, json.loads(request.content)))
        return self.replies[request.url.path]()


def embed_each_time(upstream: ScriptedUpstream, times: int = 1) -> list[httpx.Response]:
    async def _run() -> list[httpx.Response]:
        transport = ASGITransport(app=get_test_app(upstream))
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            return [await client.post("/embed", json={"texts": TEXTS}) for _ in range(times)]

    return asyncio.run(_run())


@pytest.mark.parametrize(
    ("embed", "fallback", "status"),
    [
        pytest.param(refuse, refuse, 503, id="upstream unreachable"),
        pytest.param(answer(404, {}), answer(500, {}), 502, id="both paths refuse"),
        pytest.param(answer(500, {}), refuse, 502, id="fallback unreachable"),
        pytest.param(answer(200, {"foo": 1}), refuse, 502, id="unknown reply shape"),
        pytest.param(answer(200, VECTORS[:1]), refuse, 502, id="a vector is missing"),
        pytest.param(answer(200, [*VECTORS, [3.0, 0.5]]), refuse, 502, id="a vector too many"),
    ],
)
def test_an_upstream_fault_has_its_status_and_is_not_cached(
    embed: Reply, fallback: Reply, status: int
) -> None:
    upstream = ScriptedUpstream(embed, fallback)
    replies = embed_each_time(upstream, times=2)
    assert [r.status_code for r in replies] == [status, status]
    first_path_calls = [body for path, body in upstream.calls if path == "/embed"]
    assert first_path_calls == [{"inputs": TEXTS}] * 2


@pytest.mark.parametrize(
    "body",
    [
        pytest.param(VECTORS, id="list"),
        pytest.param({"embeddings": VECTORS}, id="embeddings"),
        pytest.param({"data": [{"embedding": v} for v in VECTORS]}, id="data"),
    ],
)
def test_each_reply_shape_gives_the_vectors_in_request_order(body: object) -> None:
    (reply,) = embed_each_time(ScriptedUpstream(answer(200, body)))
    assert reply.status_code == 200
    assert reply.json() == {"embeddings": VECTORS}


def test_a_refused_embed_path_falls_back_to_the_openai_path() -> None:
    upstream = ScriptedUpstream(answer(500, {}), answer(200, {"data": [{"embedding": v} for v in VECTORS]}))
    (reply,) = embed_each_time(upstream)
    assert reply.status_code == 200
    assert reply.json() == {"embeddings": VECTORS}
    assert upstream.calls == [
        ("/embed", {"inputs": TEXTS}),
        ("/v1/embeddings", {"input": TEXTS}),
    ]
