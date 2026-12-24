"""A client disconnect in the middle of a stream, through the whole app."""

import asyncio

from fastapi import Request
from starlette.types import Message, Scope

from app.api.sse import ServerSentEvent, event_stream_response
from app.bootstrap.application import create_app
from tests.factories import build_test_settings


async def test_client_disconnect_closes_the_stream_source() -> None:
    app = create_app(settings=build_test_settings(), init_resources=False)
    first_frame = asyncio.Event()
    closed = asyncio.Event()

    async def source():
        try:
            yield ServerSentEvent({"n": 1})
            await asyncio.sleep(30)
            yield ServerSentEvent({"n": 2})
        finally:
            await asyncio.sleep(0)
            closed.set()

    @app.get("/test/stream")
    async def stream(request: Request):
        return await event_stream_response(request, source())

    requests = iter([{"type": "http.request", "body": b"", "more_body": False}])
    bodies: list[bytes] = []

    async def receive() -> Message:
        for message in requests:
            return message
        await first_frame.wait()
        return {"type": "http.disconnect"}

    async def send(message: Message) -> None:
        if message["type"] == "http.response.body" and message.get("body"):
            bodies.append(message["body"])
            first_frame.set()

    scope: Scope = {
        "type": "http",
        "asgi": {"version": "3.0", "spec_version": "2.3"},
        "http_version": "1.1",
        "method": "GET",
        "scheme": "http",
        "path": "/test/stream",
        "raw_path": b"/test/stream",
        "query_string": b"",
        "root_path": "",
        "headers": [(b"host", b"test")],
        "client": ("127.0.0.1", 1),
        "server": ("test", 80),
    }
    async with asyncio.timeout(5):
        await app(scope, receive, send)

    assert bodies == [b'data: {"n": 1}\n\n']
    assert closed.is_set()
