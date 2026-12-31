import asyncio
import hashlib
import hmac
import json
from dataclasses import dataclass, field
from typing import Any, Final

import httpx
from loguru import logger

from app.core.arm_status import ArmStatus
from app.core.guard_mode import GuardMode
from app.modules.business.ai_assistant.guard import (
    DEFAULT_GUARD_CONFIG,
    FeatureGuard,
)

CONTROL_ARM: Final = "control"
_EVALUATE_PATH: Final = "/evaluate/v1/variant"
_NAMESPACE: Final = "default"
_KEYS: Final = frozenset(
    {"prompt_version", "model_target", "guard_config", "retrieval"}
)


@dataclass(frozen=True, slots=True)
class ArmAssignment:
    arm: str
    status: ArmStatus
    flag: str
    overrides: dict[str, Any] = field(default_factory=dict)


def _is_int(value: Any) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def _valid_guard_config(value: Any) -> bool:
    if not isinstance(value, dict) or not set(value) <= set(DEFAULT_GUARD_CONFIG):
        return False
    for rule in value.values():
        if not isinstance(rule, dict):
            return False
        mode = rule.get("mode")
        safe = rule.get("safe_answer", "")
        if mode not in tuple(GuardMode) or not isinstance(safe, str):
            return False
        if mode == GuardMode.HOLD and not safe.strip():
            return False
    return True


def _valid_retrieval(value: Any) -> bool:
    if not isinstance(value, dict) or not set(value) <= {"max_cards", "page_size"}:
        return False
    cards = value.get("max_cards")
    page = value.get("page_size")
    if cards is not None and not (_is_int(cards) and 1 <= cards <= 5):
        return False
    return page is None or (_is_int(page) and 1 <= page <= 10)


def parse_overrides(raw: Any) -> dict[str, Any] | None:
    if raw in (None, ""):
        return {}
    try:
        data = json.loads(raw) if isinstance(raw, str) else raw
    except ValueError:
        return None
    if not isinstance(data, dict) or not set(data) <= _KEYS:
        return None
    checks = {
        "prompt_version": lambda v: _is_int(v) and v >= 1,
        "model_target": lambda v: isinstance(v, str) and bool(v.strip()),
        "guard_config": _valid_guard_config,
        "retrieval": _valid_retrieval,
    }
    if not all(checks[key](value) for key, value in data.items()):
        return None
    return data


def guard_overrides(raw: dict[str, Any]) -> dict[str, FeatureGuard]:
    return {
        feature: FeatureGuard(
            mode=GuardMode(rule["mode"]), safe_answer=rule.get("safe_answer", "")
        )
        for feature, rule in raw.items()
    }


class ArmAssigner:
    def __init__(
        self,
        client: httpx.AsyncClient,
        *,
        flag: str,
        hmac_key: str,
        timeout_s: float,
    ) -> None:
        self._client = client
        self._flag = flag
        self._key = hmac_key.encode()
        self._timeout_s = timeout_s

    def _result(self, status: ArmStatus) -> ArmAssignment:
        return ArmAssignment(CONTROL_ARM, status, self._flag)

    async def assign(self, principal_id: str) -> ArmAssignment:
        if not principal_id:
            return self._result(ArmStatus.NONE)
        entity = hmac.new(self._key, principal_id.encode(), hashlib.sha256).hexdigest()
        try:
            response = await asyncio.wait_for(
                self._client.post(
                    _EVALUATE_PATH,
                    json={
                        "namespaceKey": _NAMESPACE,
                        "flagKey": self._flag,
                        "entityId": entity,
                        "context": {},
                    },
                ),
                timeout=self._timeout_s,
            )
        except Exception as exc:
            logger.warning("assistant_arm.flipt_failed error={}", type(exc).__name__)
            return self._result(ArmStatus.UNASSIGNED)
        if response.status_code == 404:
            return self._result(ArmStatus.NONE)
        if response.status_code != 200:
            return self._result(ArmStatus.UNASSIGNED)
        try:
            body = response.json()
        except ValueError:
            return self._result(ArmStatus.UNASSIGNED)
        if not isinstance(body, dict):
            return self._result(ArmStatus.UNASSIGNED)
        variant = body.get("variantKey")
        if not body.get("match") or not isinstance(variant, str) or not variant:
            return self._result(ArmStatus.NONE)
        overrides = parse_overrides(body.get("variantAttachment"))
        if overrides is None:
            logger.warning("assistant_arm.attachment_rejected")
            return self._result(ArmStatus.UNASSIGNED)
        return ArmAssignment(variant, ArmStatus.ASSIGNED, self._flag, overrides)
