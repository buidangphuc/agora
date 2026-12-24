from __future__ import annotations

import dataclasses
import re
from collections.abc import Mapping
from typing import Any, Final

from loguru import logger
from pydantic import BaseModel

from app.core.redaction import RedactionPolicy

DROPPED: Final = "[redacted]"
_POLICY: Final = RedactionPolicy(mode="redacted", mask_national_id=True)
_DECIMAL: Final = re.compile(r"-?(?:0|[1-9]\d*)\.\d+")
_ID: Final = re.compile(
    r"(?<![0-9A-Za-z])("
    r"[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}"
    r"|[0-9a-fA-F]{64}|[0-9a-fA-F]{32}"
    r")(?![0-9A-Za-z])"
)


def mask_trace_content(*, data: Any, **_: Any) -> Any:
    try:
        return _mask(data)
    except Exception as exc:
        logger.warning("langfuse.mask_failed error={}", type(exc).__name__)
        return DROPPED


def _mask(value: Any) -> Any:
    if value is None or isinstance(value, bool | int | float):
        return value
    if isinstance(value, str):
        return _mask_text(value)
    if isinstance(value, Mapping):
        return {key: _mask(item) for key, item in value.items()}
    if isinstance(value, list | tuple | set | frozenset):
        return [_mask(item) for item in value]
    if isinstance(value, BaseModel):
        return _mask(value.model_dump())
    if dataclasses.is_dataclass(value) and not isinstance(value, type):
        return _mask(dataclasses.asdict(value))
    return _mask_text(str(value))


def _mask_text(value: str) -> str:
    if _DECIMAL.fullmatch(value):
        return value
    parts = _ID.split(value)
    parts[::2] = [_POLICY.redact_text(part) for part in parts[::2]]
    return "".join(parts)
