"""Slots of the admission controller after failed, cancelled and refused requests."""

from __future__ import annotations

import asyncio

import httpx
import pytest
from fastapi import HTTPException
from httpx import ASGITransport
from prometheus_client import REGISTRY

from modelserve.admission import AdmissionController
from tests.test_router import get_test_app


def _in_flight(endpoint: str) -> float | None:
    return REGISTRY.get_sample_value("modelserve_in_flight_requests", {"endpoint": endpoint})


def _rejections(endpoint: str) -> float:
    name = "modelserve_admission_rejections_total"
    return REGISTRY.get_sample_value(name, {"endpoint": endpoint}) or 0.0


def test_a_request_that_raises_gives_its_slot_back() -> None:
    async def _run() -> None:
        controller = AdmissionController(max_queue_depth=1)
        with pytest.raises(ValueError, match="boom"):
            async with controller.track("raises"):
                assert _in_flight("raises") == 1
                raise ValueError("boom")
        assert controller.in_flight_count == 0
        assert _in_flight("raises") == 0

    asyncio.run(_run())


def test_a_cancelled_request_gives_its_slot_back() -> None:
    async def _run() -> None:
        controller = AdmissionController(max_queue_depth=1)
        entered = asyncio.Event()

        async def hold() -> None:
            async with controller.track("cancelled"):
                entered.set()
                await asyncio.Event().wait()

        task = asyncio.create_task(hold())
        await asyncio.wait_for(entered.wait(), 5)
        assert controller.in_flight_count == 1
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task
        assert controller.in_flight_count == 0

    asyncio.run(_run())


def test_a_refused_request_takes_no_slot_and_is_counted_for_its_endpoint() -> None:
    async def _run() -> None:
        controller = AdmissionController(max_queue_depth=1)
        refused, other = _rejections("refused"), _rejections("other")
        async with controller.track("other"):
            for _ in range(3):
                with pytest.raises(HTTPException) as exc_info:
                    async with controller.track("refused"):
                        pass
                assert exc_info.value.status_code == 429
            assert controller.in_flight_count == 1
        assert _rejections("refused") == refused + 3
        assert _rejections("other") == other
        assert controller.in_flight_count == 0
        async with controller.track("refused"):
            assert controller.in_flight_count == 1

    asyncio.run(_run())


class RecoveringUpstream(httpx.AsyncBaseTransport):
    def __init__(self) -> None:
        self.healthy = False

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        if self.healthy:
            return httpx.Response(200, json=[[1.0]])
        if request.url.path == "/embed":
            raise httpx.ConnectError("connection refused")
        return httpx.Response(500, json={})


def test_failed_requests_do_not_block_the_router() -> None:
    async def _run() -> None:
        upstream = RecoveringUpstream()
        app = get_test_app(upstream, max_queue_depth=1)
        transport = ASGITransport(app=app, raise_app_exceptions=False)
        async with httpx.AsyncClient(transport=transport, base_url="http://test") as client:
            failures = [
                await client.post("/embed", json={"texts": ["a"]}),
                await client.post("/rerank", json={"query": "q", "texts": ["a"]}),
                await client.post("/generate", content=b"{not json"),
            ]
            assert [r.status_code for r in failures] == [503, 502, 500]
            upstream.healthy = True
            served = await client.post("/embed", json={"texts": ["a"]})
            assert served.status_code == 200
            assert served.json() == {"embeddings": [[1.0]]}

    asyncio.run(_run())
