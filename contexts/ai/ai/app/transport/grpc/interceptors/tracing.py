"""Tracing interceptor: bridge the ``x-request-id`` correlation id across the hop.

Binds ``x-request-id`` from incoming metadata (or a minted ``req_<uuid4 hex>``) into the
shared request context, the same convention as the HTTP ``RequestIdMiddleware``, and
counts every RPC (health checks included) for the autoscaling metric. With a span
starter it also opens one server span per RPC, except for health and reflection.
"""

import uuid
from collections.abc import Callable, Mapping
from typing import Any

import grpc

from app.core import grpc_metrics
from app.core.request_context import reset_request_id, set_request_id
from app.transport.grpc.interceptors._wrap import Cleanup, wrap_handler

EndSpan = Callable[[str | None], None]
SpanStarter = Callable[[str, Mapping[str, str], str], EndSpan]

_SERVER_ERRORS = frozenset(
    {
        grpc.StatusCode.UNKNOWN,
        grpc.StatusCode.DEADLINE_EXCEEDED,
        grpc.StatusCode.INTERNAL,
        grpc.StatusCode.UNAVAILABLE,
        grpc.StatusCode.DATA_LOSS,
    }
)


def _server_error(context: grpc.aio.ServicerContext) -> str | None:
    code = context.code()
    return next((c.name for c in _SERVER_ERRORS if code in (c, c.value[0])), None)


class TracingInterceptor(grpc.aio.ServerInterceptor):
    def __init__(self, start_span: SpanStarter | None = None) -> None:
        self._start_span = start_span

    async def intercept_service(
        self, continuation: Any, handler_call_details: Any
    ) -> Any:
        grpc_metrics.hit()
        handler = await continuation(handler_call_details)
        if handler is None:
            return handler
        method = handler_call_details.method.lstrip("/")
        start_span = None if method.startswith("grpc.") else self._start_span

        async def before(context: grpc.aio.ServicerContext) -> Cleanup:
            metadata = {
                key: value.decode(errors="replace")
                if isinstance(value, bytes)
                else value
                for key, value in context.invocation_metadata() or ()
            }
            request_id = metadata.get("x-request-id") or f"req_{uuid.uuid4().hex}"
            token = set_request_id(request_id)
            if start_span is None:
                return lambda: reset_request_id(token)
            end_span = start_span(method, metadata, request_id)

            def cleanup() -> None:
                end_span(_server_error(context))
                reset_request_id(token)

            return cleanup

        return wrap_handler(handler, before)
