import asyncio

import grpc

from app.transport.grpc.registry import GrpcServiceRegistration
from app.transport.grpc.server import build_grpc_server
from tests.factories import allow_all_limiter

_METHOD = "/test.v1.Silent/Wait"
_SILENCE_SECONDS = 40
_PRINCIPAL = (("x-principal-id", "u1"), ("x-principal-type", "user"))


async def _wait(request, context):
    await asyncio.sleep(_SILENCE_SECONDS)
    return b"ok"


def _register(server):
    handler = grpc.unary_unary_rpc_method_handler(_wait)
    server.add_generic_rpc_handlers(
        (grpc.method_handlers_generic_handler("test.v1.Silent", {"Wait": handler}),)
    )


async def test_silent_call_survives_client_keepalive_pings():
    server = build_grpc_server(
        registrations=[GrpcServiceRegistration("test.v1.Silent", _register)],
        rate_limiter=allow_all_limiter(),
    )
    port = server.add_insecure_port("127.0.0.1:0")
    await server.start()
    options = (
        ("grpc.keepalive_time_ms", 6000),
        ("grpc.http2.max_pings_without_data", 0),
    )
    try:
        async with grpc.aio.insecure_channel(
            f"127.0.0.1:{port}", options=options
        ) as channel:
            reply = await channel.unary_unary(_METHOD)(
                b"x", timeout=60, metadata=_PRINCIPAL
            )
    finally:
        await server.stop(None)
    assert reply == b"ok"
