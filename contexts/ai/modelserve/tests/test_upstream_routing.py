"""Which upstream each route calls, and what it passes on."""

from __future__ import annotations

import asyncio
import json

import httpx
import pytest
from httpx import ASGITransport

from modelserve.cache import EmbeddingCache
from modelserve.config import Settings
from modelserve.router import create_app
from tests.test_cache import FakeRedis

EMBED, RERANK, VLLM = "http://embed-host:1", "http://rerank-host:2", "http://vllm-host:3"


class RecordingUpstreams(httpx.AsyncBaseTransport):
    def __init__(self, status: int = 200, body: object = None) -> None:
        self.status = status
        self.body = body
        self.calls: list[tuple[str, str]] = []
        self.payloads: list[dict] = []

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        payload = json.loads(request.content)
        self.calls.append((request.method, str(request.url)))
        self.payloads.append(payload)
        body = [[float(len(t))] for t in payload["inputs"]] if "inputs" in payload else self.body
        return httpx.Response(self.status, json=body)


def post(upstreams: RecordingUpstreams, path: str, body: dict, slash: str = "") -> httpx.Response:
    settings = Settings(
        tei_embed_url=EMBED + slash,
        tei_rerank_url=RERANK + slash,
        vllm_url=VLLM + slash,
        model_version="configured",
    )

    async def _run() -> httpx.Response:
        app = create_app(
            custom_settings=settings,
            custom_cache=EmbeddingCache(settings, redis_client=FakeRedis()),
            http_client=httpx.AsyncClient(transport=upstreams),
        )
        async with httpx.AsyncClient(transport=ASGITransport(app=app), base_url="http://test") as client:
            return await client.post(path, json=body)

    return asyncio.run(_run())


@pytest.mark.parametrize("slash", ["", "/"])
@pytest.mark.parametrize(
    ("path", "body", "target"),
    [
        ("/embed", {"texts": ["a"]}, f"{EMBED}/embed"),
        ("/v1/embeddings", {"input": "a"}, f"{EMBED}/embed"),
        ("/rerank", {"query": "q", "texts": ["a"]}, f"{RERANK}/rerank"),
        ("/generate", {"prompt": "p"}, f"{VLLM}/generate"),
        ("/v1/chat/completions", {"messages": []}, f"{VLLM}/v1/chat/completions"),
    ],
)
def test_each_route_calls_its_own_upstream(path: str, body: dict, target: str, slash: str) -> None:
    upstreams = RecordingUpstreams(body={})
    assert post(upstreams, path, body, slash).status_code == 200
    assert upstreams.calls == [("POST", target)]


@pytest.mark.parametrize("given", [{"top_k": 1}, {"top_k": 0}, {}])
def test_top_k_is_passed_on_only_when_the_client_gives_it(given: dict) -> None:
    upstreams = RecordingUpstreams(body=[])
    request = {"query": "q", "texts": ["a", "b"], **given}
    assert post(upstreams, "/rerank", request).status_code == 200
    assert upstreams.payloads == [request]


def test_a_refusal_of_the_generate_upstream_reaches_the_client() -> None:
    refusal = {"error": {"message": "prompt too long"}}
    reply = post(RecordingUpstreams(400, refusal), "/generate", {"prompt": "p"})
    assert (reply.status_code, reply.json()) == (400, refusal)


def test_an_empty_embed_request_calls_no_upstream() -> None:
    upstreams = RecordingUpstreams()
    reply = post(upstreams, "/embed", {"texts": []})
    assert (reply.status_code, reply.json()) == (200, {"embeddings": []})
    assert upstreams.calls == []


@pytest.mark.parametrize(("given", "model"), [({"model": "asked"}, "asked"), ({}, "configured")])
def test_the_openai_reply_numbers_the_vectors_and_names_the_model(given: dict, model: str) -> None:
    reply = post(RecordingUpstreams(), "/v1/embeddings", {"input": ["a", "bb", "ccc"], **given}).json()
    assert [(row["index"], row["embedding"]) for row in reply["data"]] == [(0, [1.0]), (1, [2.0]), (2, [3.0])]
    assert reply["model"] == model
