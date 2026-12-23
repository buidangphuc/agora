import os
import uuid
from datetime import UTC, datetime

from langfuse_setup.api import LangfuseApi
from langfuse_setup.assistant_experiment import (
    PRINCIPAL_ID,
    PRINCIPAL_TYPE,
    RPC_TIMEOUT,
    SHOPPING_ASSISTANT,
)
from langfuse_setup.errors import StepError


def _varint(value: int) -> bytes:
    out = bytearray()
    while True:
        byte = value & 0x7F
        value >>= 7
        if value:
            out.append(byte | 0x80)
        else:
            out.append(byte)
            return bytes(out)


def encode_request(message: str, user_id: str) -> bytes:
    out = b""
    for number, text in ((1, user_id), (2, message)):
        if text:
            raw = text.encode()
            out += bytes([number << 3 | 2]) + _varint(len(raw)) + raw
    return out


def _read_varint(data: bytes, pos: int) -> tuple[int, int]:
    shift = 0
    value = 0
    while True:
        byte = data[pos]
        pos += 1
        value |= (byte & 0x7F) << shift
        if not byte & 0x80:
            return value, pos
        shift += 7


def decode_request_id(data: bytes) -> str:
    pos = 0
    while pos < len(data):
        key, pos = _read_varint(data, pos)
        number, wire = key >> 3, key & 7
        if wire == 0:
            _, pos = _read_varint(data, pos)
        elif wire == 2:
            size, pos = _read_varint(data, pos)
            if number == 4:
                return data[pos : pos + size].decode()
            pos += size
        elif wire == 1:
            pos += 8
        elif wire == 5:
            pos += 4
        else:
            break
    return ""


class Response:
    def __init__(self, request_id: str):
        self.request_id = request_id


def team_ai_caller(address: str):
    if not address:
        raise StepError("team-ai", "TEAM_AI_GRPC_ADDR is not set")
    import grpc

    channel = grpc.insecure_channel(address)
    method = channel.unary_unary(
        SHOPPING_ASSISTANT, request_serializer=lambda b: b, response_deserializer=lambda b: b
    )
    metadata = (("x-principal-id", PRINCIPAL_ID), ("x-principal-type", PRINCIPAL_TYPE))

    def call(message: str, user_id: str) -> Response:
        raw = method(encode_request(message, user_id), metadata=metadata, timeout=RPC_TIMEOUT)
        return Response(decode_request_id(raw))

    return call


class LangfuseTraces:
    def __init__(self, api: LangfuseApi):
        self.api = api

    def find(self, request_id: str) -> str | None:
        flt = [
            {
                "type": "stringObject",
                "column": "metadata",
                "key": "request_id",
                "operator": "=",
                "value": request_id,
            }
        ]
        import json

        page = self.api.request(
            "trace-lookup",
            "GET",
            "/api/public/traces",
            params={"filter": json.dumps(flt), "limit": 1},
        )
        data = (page or {}).get("data") or []
        return data[0]["id"] if data else None

    def patch(self, trace_id: str, *, add_tags: list[str], metadata: dict) -> None:
        current = self.api.request("trace-patch", "GET", f"/api/public/traces/{trace_id}") or {}
        tags = list(current.get("tags") or [])
        tags.extend(t for t in add_tags if t not in tags)
        merged = {**(current.get("metadata") or {}), **metadata}
        event = {
            "id": str(uuid.uuid4()),
            "type": "trace-create",
            "timestamp": datetime.now(UTC).isoformat().replace("+00:00", "Z"),
            "body": {"id": trace_id, "tags": tags, "metadata": merged},
        }
        self.api.request("trace-patch", "POST", "/api/public/ingestion", json={"batch": [event]})


def team_ai_address() -> str:
    return os.environ.get("TEAM_AI_GRPC_ADDR", "")
