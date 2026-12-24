"""Integration tests for router endpoints."""

from __future__ import annotations

import asyncio
import json

import httpx
import pytest
from httpx import ASGITransport
from prometheus_client import REGISTRY

from modelserve.cache import EmbeddingCache
from modelserve.config import Settings
from modelserve.router import create_app
from tests.test_cache import FakeRedis


class MockUpstreamTransport(httpx.AsyncBaseTransport):
    """Mocks upstream TEI and vLLM responses."""

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        url_str = str(request.url)
        if "/embed" in url_str:
            import json

            body = json.loads(request.content.decode("utf-8"))
            inputs = body.get("inputs", [])
            # Return dummy vectors of dim 3
            vectors = [[0.1, 0.2, 0.3] for _ in inputs]
            return httpx.Response(200, json=vectors)
        elif "/rerank" in url_str:
            import json

            body = json.loads(request.content.decode("utf-8"))
            texts = body.get("texts", [])
            results = [{"index": i, "score": 0.9 - (0.1 * i)} for i in range(len(texts))]
            return httpx.Response(200, json=results)
        elif "/v1/chat/completions" in url_str or "/generate" in url_str:
            return httpx.Response(
                200,
                json={
                    "id": "chatcmpl-test",
                    "choices": [{"message": {"role": "assistant", "content": "mock answer"}}],
                },
            )
        return httpx.Response(404, json={"error": "not found"})


class RecordingUpstream(httpx.AsyncBaseTransport):
    def __init__(self, reply=None) -> None:
        self.bodies: list[dict] = []
        self.reply = reply

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content.decode("utf-8"))
        self.bodies.append(body)
        if self.reply is not None:
            return httpx.Response(200, json=self.reply)
        return httpx.Response(200, json=[[float(len(t)), 1.0] for t in body["inputs"]])


def get_test_app(upstream: httpx.AsyncBaseTransport | None = None, **overrides):
    fake_redis = FakeRedis()
    settings = Settings(
        embed_cache_enabled=True,
        model_version="test-v1",
        tei_embed_url="http://mock-tei:8101",
        tei_rerank_url="http://mock-tei:8102",
        vllm_url="http://mock-vllm:8103",
        **overrides,
    )
    cache = EmbeddingCache(settings, redis_client=fake_redis)
    mock_upstream_client = httpx.AsyncClient(transport=upstream or MockUpstreamTransport())
    app = create_app(
        custom_settings=settings,
        custom_cache=cache,
        http_client=mock_upstream_client,
    )
    return app


def test_healthz() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            res = await client.get("/healthz")
            assert res.status_code == 200
            assert res.json() == {"status": "ok"}

    asyncio.run(_run())


def test_metrics() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            res = await client.get("/metrics")
            assert res.status_code == 200
            assert b"modelserve_in_flight_requests" in res.content

    asyncio.run(_run())


def test_embed_endpoint() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            # First request -> computed from upstream
            res1 = await client.post("/embed", json={"texts": ["foo", "bar"]})
            assert res1.status_code == 200
            data1 = res1.json()
            assert "embeddings" in data1
            assert len(data1["embeddings"]) == 2
            assert len(data1["embeddings"][0]) == 3

            # Second request with same inputs -> served from cache
            res2 = await client.post("/embed", json={"texts": ["foo", "bar"]})
            assert res2.status_code == 200
            assert res2.json() == data1

    asyncio.run(_run())


def test_v1_embeddings_openai_format() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            res = await client.post("/v1/embeddings", json={"input": ["test sentence"]})
            assert res.status_code == 200
            data = res.json()
            assert "data" in data
            assert len(data["data"]) == 1
            assert "embedding" in data["data"][0]

    asyncio.run(_run())


def test_rerank_endpoint() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            res = await client.post(
                "/rerank",
                json={"query": "shoes", "texts": ["red sneaker", "blue hat"]},
            )
            assert res.status_code == 200
            results = res.json()
            assert len(results) == 2
            assert results[0]["score"] >= results[1]["score"]

    asyncio.run(_run())


def test_generate_endpoint() -> None:
    async def _run():
        app = get_test_app()
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            res = await client.post(
                "/v1/chat/completions",
                json={"messages": [{"role": "user", "content": "hello"}]},
            )
            assert res.status_code == 200
            data = res.json()
            assert data["choices"][0]["message"]["content"] == "mock answer"

    asyncio.run(_run())


def _serve(app, run):
    async def _run():
        transport = ASGITransport(app=app)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            await run(client)

    asyncio.run(_run())


def test_cache_hit_does_not_call_the_upstream_again() -> None:
    upstream = RecordingUpstream()

    async def run(client):
        first = await client.post("/embed", json={"texts": ["unique text"]})
        second = await client.post("/embed", json={"texts": ["unique text"]})
        assert second.status_code == 200
        assert second.json() == first.json()

    _serve(get_test_app(upstream), run)
    assert upstream.bodies == [{"inputs": ["unique text"]}]


def test_only_cache_misses_go_upstream_and_vectors_keep_request_order() -> None:
    upstream = RecordingUpstream()
    mixed = ["cccc", "a", "ddddd", "bb"]

    async def run(client):
        await client.post("/embed", json={"texts": ["a", "bb"]})
        first = await client.post("/embed", json={"texts": mixed})
        second = await client.post("/embed", json={"texts": mixed})
        expected = [[float(len(t)), 1.0] for t in mixed]
        assert first.json() == {"embeddings": expected}
        assert second.json() == {"embeddings": expected}

    _serve(get_test_app(upstream), run)
    assert upstream.bodies == [{"inputs": ["a", "bb"]}, {"inputs": ["cccc", "ddddd"]}]


def test_rerank_is_proxied_unchanged_in_both_directions() -> None:
    ranked = [{"index": 1, "score": 0.97}, {"index": 0, "score": 0.12}]
    upstream = RecordingUpstream(reply=ranked)
    payload = {"query": "shoes", "texts": ["blue jacket", "red sneakers"]}

    async def run(client):
        response = await client.post("/rerank", json=payload)
        assert response.status_code == 200
        assert response.json() == ranked

    _serve(get_test_app(upstream), run)
    assert upstream.bodies == [payload]


def test_chat_completion_is_proxied_unchanged_in_both_directions() -> None:
    completion = {"id": "c-1", "choices": [{"message": {"content": "xin chào"}}], "usage": {}}
    upstream = RecordingUpstream(reply=completion)
    payload = {
        "model": "m",
        "temperature": 0.3,
        "messages": [{"role": "user", "content": "unique-4711"}],
    }

    async def run(client):
        response = await client.post("/v1/chat/completions", json=payload)
        assert response.status_code == 200
        assert response.json() == completion

    _serve(get_test_app(upstream), run)
    assert upstream.bodies == [payload]


def test_requests_beyond_the_queue_depth_get_429_and_admitted_ones_finish() -> None:
    release = asyncio.Event()

    class Slow(RecordingUpstream):
        async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
            await release.wait()
            return await super().handle_async_request(request)

    async def run(client):
        pending = [
            asyncio.create_task(client.post("/embed", json={"texts": [f"text {i}"]})) for i in range(5)
        ]
        for _ in range(100):
            if sum(task.done() for task in pending) == 3:
                break
            await asyncio.sleep(0.01)
        rejected = [task.result() for task in pending if task.done()]
        assert [r.status_code for r in rejected] == [429, 429, 429]
        assert all(r.headers["Retry-After"] for r in rejected)

        release.set()
        codes = sorted(r.status_code for r in await asyncio.gather(*pending))
        assert codes == [200, 200, 429, 429, 429]
        assert (await client.post("/embed", json={"texts": ["later"]})).status_code == 200

    _serve(get_test_app(Slow(), max_queue_depth=2), run)


class AnsweringUpstream(httpx.AsyncBaseTransport):
    def __init__(self, status_code: int | None) -> None:
        self.status_code = status_code

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        if self.status_code is None:
            raise httpx.ConnectError("refused", request=request)
        return httpx.Response(self.status_code, json={"answer": "x"})


def _observed(endpoint: str) -> dict[str, float]:
    return {
        sample.labels["status_code"]: sample.value
        for metric in REGISTRY.collect()
        for sample in metric.samples
        if sample.name == "modelserve_request_duration_seconds_count"
        and sample.labels["endpoint"] == endpoint
    }


@pytest.mark.parametrize(
    ("path", "endpoint", "upstream", "status"),
    [
        ("/rerank", "rerank", 200, 200),
        ("/rerank", "rerank", 500, 502),
        ("/rerank", "rerank", None, 503),
        ("/generate", "generate", 200, 200),
        ("/generate", "generate", 502, 502),
        ("/generate", "generate", None, 503),
        ("/v1/chat/completions", "generate", 200, 200),
    ],
)
def test_rerank_and_generate_latency_is_observed(
    path: str, endpoint: str, upstream: int | None, status: int
) -> None:
    before = _observed(endpoint)

    async def run(client):
        response = await client.post(path, json={"query": "shoes", "texts": ["a"]})
        assert response.status_code == status

    _serve(get_test_app(AnsweringUpstream(upstream)), run)
    after = _observed(endpoint)
    changed = {code: after[code] - before.get(code, 0) for code in after}
    assert {code: n for code, n in changed.items() if n} == {str(status): 1}


def test_an_unexpected_error_is_observed_as_500() -> None:
    class NotJson(httpx.AsyncBaseTransport):
        async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
            return httpx.Response(200, text="not json")

    before = _observed("rerank").get("500", 0)

    async def run(client):
        with pytest.raises(ValueError, match="Expecting value"):
            await client.post("/rerank", json={"query": "shoes", "texts": ["a"]})

    _serve(get_test_app(NotJson()), run)
    assert _observed("rerank").get("500", 0) == before + 1
