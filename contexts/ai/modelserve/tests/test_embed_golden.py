from __future__ import annotations

import asyncio
import json
from pathlib import Path

import httpx
from httpx import ASGITransport

from tests.test_router import get_test_app

GOLDEN = Path(__file__).parent / "golden" / "embed_384.json"
DIMENSION = 384


class Upstream(httpx.AsyncBaseTransport):
    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        texts = json.loads(request.content)["inputs"]
        vectors = [[((n + 1) * (i % 32) - 16) / 256 for i in range(DIMENSION)] for n in range(len(texts))]
        return httpx.Response(200, json=vectors)


def test_the_router_answer_equals_the_golden_that_search_reads() -> None:
    golden = json.loads(GOLDEN.read_text())

    async def ask() -> httpx.Response:
        transport = ASGITransport(app=get_test_app(Upstream()))
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            return await client.post(golden["path"], json=golden["request"])

    answer = asyncio.run(ask())
    assert answer.status_code == golden["status"] == 200
    assert answer.json() == golden["response"]
    assert [len(vector) for vector in golden["response"]["embeddings"]] == [DIMENSION, DIMENSION]
