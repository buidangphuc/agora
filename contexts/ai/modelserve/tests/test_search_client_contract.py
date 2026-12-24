from __future__ import annotations

import asyncio
import json
from pathlib import Path

import httpx
import pytest
from httpx import ASGITransport

from tests.test_router import get_test_app

GOLDEN = json.loads((Path(__file__).parent / "golden" / "search_client.json").read_text())


class ModelServer(httpx.AsyncBaseTransport):
    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        body = json.loads(request.content)
        if request.url.path == "/rerank":
            assert body == GOLDEN["rerank"]["request"]
            return httpx.Response(200, json=GOLDEN["rerank"]["response"])
        golden = GOLDEN["embed"]
        vectors = dict(zip(golden["request"]["texts"], golden["response"]["embeddings"], strict=True))
        return httpx.Response(200, json=[vectors[text] for text in body["inputs"]])


@pytest.mark.parametrize("call", ["embed", "rerank"])
def test_the_router_gives_the_recorded_answer_to_the_request_of_search(call: str) -> None:
    golden = GOLDEN[call]

    async def ask() -> httpx.Response:
        transport = ASGITransport(app=get_test_app(ModelServer()))
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            return await client.post(golden["path"], json=golden["request"])

    answer = asyncio.run(ask())
    assert answer.status_code == 200
    assert answer.json() == golden["response"]
