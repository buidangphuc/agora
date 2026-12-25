"""Read `ListingStockChanged` envelopes from the `listing.events` topic.

listing's outbox relayer publishes a binary-protobuf `platform.events.v1.EventEnvelope`
(`type = platform.listing.v1.ListingStockChanged`) keyed by listing id. Decoded here without
vendored stubs (same approach as tracking_flow). confluent-kafka is imported lazily.
"""

from __future__ import annotations

from typing import Any

from .tracking_flow import _fields

STOCK_CHANGED_TYPE = "platform.listing.v1.ListingStockChanged"


def _text(value: bytes | int) -> str:
    return (
        bytes(value).decode("utf-8", errors="replace") if isinstance(value, bytes) else str(value)
    )


def decode_stock_changed(raw: bytes) -> dict[str, Any]:
    """{type, listing_id, stock} of one `listing.events` record (stock 0 when omitted)."""
    out: dict[str, Any] = {"type": "", "listing_id": "", "stock": 0}
    payload = b""
    for number, wire, value in _fields(raw):
        if number == 2 and wire == 2:
            out["type"] = _text(value)
        elif number == 7 and wire == 2:
            payload = bytes(value)  # type: ignore[arg-type]
    if out["type"] == STOCK_CHANGED_TYPE:
        for number, wire, value in _fields(payload):
            if number == 1 and wire == 2:
                out["listing_id"] = _text(value)
            elif number == 2 and wire == 0:
                out["stock"] = int(value)  # type: ignore[arg-type]
    return out
