"""Import guards for the optional ``[ai]`` extra.

The AI stack (LangChain, Langfuse) is not installed by default —
the template core boots without it. Call these at the entry points that
genuinely need the packages so a missing install fails with an actionable
message instead of a bare ImportError. Mirrors the S3 adapter's
``_require_aioboto3`` pattern.
"""

from __future__ import annotations

import importlib

_HINT = "install the AI extra: `uv sync --extra ai` (or `pip install '.[ai]'`)"


def require_langchain() -> None:
    try:
        importlib.import_module("langchain_core")
    except ImportError as exc:  # pragma: no cover - exercised via poisoned import
        raise RuntimeError(f"LangChain is required for this feature — {_HINT}") from exc
