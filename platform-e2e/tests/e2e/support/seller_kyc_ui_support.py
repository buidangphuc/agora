"""Run-time fixtures and fault toggles for the seller KYC UI scenarios (change seller-kyc-ui).

Files are generated in memory when a scenario selects them (nothing is committed): a valid PNG header
or PDF/JPEG magic, a unique marker that must never reach the seller app's own requests, and padding
up to the exact size. Faults are real container stops restored by a world cleanup.
"""

from __future__ import annotations

import uuid

MIB = 1024 * 1024
PNG_MAGIC = b"\x89PNG\r\n\x1a\n"
JPG_MAGIC = b"\xff\xd8\xff\xe0"
PDF_MAGIC = b"%PDF-1.4\n"
GIF_MAGIC = b"GIF89a"
KINDS = {
    "PNG": (PNG_MAGIC, "image/png", "png"),
    "JPG": (JPG_MAGIC, "image/jpeg", "jpg"),
    "PDF": (PDF_MAGIC, "application/pdf", "pdf"),
    "GIF": (GIF_MAGIC, "image/gif", "gif"),
}


def make_file(kind: str, name: str, size: int, marker: bytes) -> dict:
    """A Playwright set_input_files payload of exactly `size` bytes (0 gives an empty file)."""
    magic, mime, _ = KINDS[kind]
    body = (magic + marker)[:size] if size else b""
    body += b"\0" * (size - len(body))
    assert len(body) == size
    return {"name": name, "mimeType": mime, "buffer": body}


def valid_files(count: int, marker: bytes) -> list[dict]:
    order = ["PNG", "JPG", "PDF"]
    out = []
    for i in range(count):
        kind = order[i % len(order)]
        out.append(make_file(kind, f"giay-to-{i}.{KINDS[kind][2]}", 2048 + i, marker))
    return out


def new_marker() -> bytes:
    return uuid.uuid4().hex.encode() + uuid.uuid4().hex.encode()
