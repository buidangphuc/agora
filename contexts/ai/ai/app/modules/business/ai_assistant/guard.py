import asyncio
import json
import time
from collections.abc import Awaitable, Callable, Mapping
from dataclasses import dataclass, field
from enum import StrEnum
from typing import TYPE_CHECKING, Any, Final

from loguru import logger

from app.modules.business.ai_assistant import metrics
from app.modules.business.ai_assistant.schemas import ProductCard
from app.modules.business.ai_assistant.texts.catalog import text
from app.modules.business.ai_assistant.texts.keys import TextKey
from app.modules.business.ai_assistant.untrusted import (
    listing_block,
    tagged,
    with_data_rule,
)

if TYPE_CHECKING:
    from app.modules.business.ai_assistant.shopping import AssistantReply

GUARD_FAIL_TAG: Final = "guard_fail"
GUARD_ERROR_TAG: Final = "guard_error"

_JUDGE_PROMPT: Final = (
    "Bạn là giám khảo kiểm tra câu trả lời của trợ lý mua sắm. "
    "Dữ kiện chỉ gồm tên và giá của các sản phẩm; chỉ đánh giá câu trả lời có đúng về tên và giá không. "
    "Nếu câu trả lời khẳng định về tình trạng còn hàng, COD hoặc đổi trả, "
    'những điều dữ kiện không có, thì verdict phải là "fail" '
    "và critique nêu rõ khẳng định không kiểm chứng được. "
    'Trả lời duy nhất một JSON: {"verdict": "pass" | "fail", "critique": "<lý do ngắn>"}.'
)


class GuardMode(StrEnum):
    HOLD = "hold"
    FLAG = "flag"


class GuardVerdict(StrEnum):
    PASS = "pass"
    FAIL = "fail"
    ERROR = "error"
    NONE = "none"


@dataclass(frozen=True, slots=True)
class FeatureGuard:
    mode: GuardMode
    safe_answer: str = ""


DEFAULT_GUARD_CONFIG: Final[dict[str, FeatureGuard]] = {
    "price": FeatureGuard(GuardMode.HOLD, text(TextKey.SAFE_PRICE)),
    "stock": FeatureGuard(GuardMode.HOLD, text(TextKey.SAFE_STOCK)),
    "returns": FeatureGuard(GuardMode.HOLD, text(TextKey.SAFE_RETURNS)),
    "cod": FeatureGuard(GuardMode.HOLD, text(TextKey.SAFE_COD)),
    "general": FeatureGuard(GuardMode.FLAG, ""),
}


@dataclass(frozen=True, slots=True)
class GuardOutcome:
    reply: "AssistantReply"
    verdict: GuardVerdict
    tags: tuple[str, ...] = field(default_factory=tuple)


class _JudgeError(Exception):
    pass


class AnswerGuard:
    def __init__(
        self,
        judge: Any,
        *,
        config: Mapping[str, FeatureGuard],
        timeout_seconds: float,
        enabled: bool = True,
        max_pending: int = 32,
    ) -> None:
        self._max_pending = max_pending
        self._pending: set[asyncio.Task[GuardOutcome]] = set()
        self._judge = judge
        self._config = config
        self._timeout_seconds = timeout_seconds
        self._enabled = enabled

    def with_config(self, overrides: Mapping[str, FeatureGuard]) -> "AnswerGuard":
        clone = AnswerGuard(
            self._judge,
            config={**self._config, **overrides},
            timeout_seconds=self._timeout_seconds,
            enabled=self._enabled,
            max_pending=self._max_pending,
        )
        clone._pending = self._pending
        return clone

    def is_hold(self, feature: str) -> bool:
        rule = self._config.get(feature)
        return self._enabled and rule is not None and rule.mode == GuardMode.HOLD

    async def hold(
        self,
        *,
        feature: str,
        question: str,
        reply: "AssistantReply",
        cards: list[ProductCard],
        regenerate: Callable[[str], Awaitable["AssistantReply"]],
    ) -> GuardOutcome:
        if not self.is_hold(feature):
            return GuardOutcome(reply, GuardVerdict.NONE)
        rule = self._config[feature]
        try:
            passed, critique = await self._check(
                feature, GuardMode.HOLD, question, reply, cards
            )
            if passed:
                metrics.record_decision(feature, GuardMode.HOLD, GuardVerdict.PASS)
                return GuardOutcome(reply, GuardVerdict.PASS)
            started = time.perf_counter()
            try:
                second = await regenerate(critique)
            finally:
                metrics.observe_regenerate(
                    feature, GuardMode.HOLD, time.perf_counter() - started
                )
        except Exception as exc:
            logger.warning("assistant_guard.error error={}", type(exc).__name__)
            metrics.record_decision(feature, GuardMode.HOLD, "guard_error")
            return GuardOutcome(reply, GuardVerdict.ERROR, (GUARD_ERROR_TAG,))
        try:
            passed, _ = await self._check(
                feature, GuardMode.HOLD, question, second, cards
            )
        except Exception as exc:
            logger.warning("assistant_guard.error error={}", type(exc).__name__)
            metrics.record_decision(feature, GuardMode.HOLD, "guard_error")
            return GuardOutcome(second, GuardVerdict.ERROR, (GUARD_ERROR_TAG,))
        if passed:
            metrics.record_decision(feature, GuardMode.HOLD, "regenerated_pass")
            return GuardOutcome(second, GuardVerdict.PASS)
        metrics.record_decision(feature, GuardMode.HOLD, "safe_answer")
        safe = type(second)(rule.safe_answer, second.backend)
        return GuardOutcome(safe, GuardVerdict.FAIL, (GUARD_FAIL_TAG,))

    async def flag(
        self,
        *,
        feature: str,
        question: str,
        reply: "AssistantReply",
        cards: list[ProductCard],
    ) -> "asyncio.Task[GuardOutcome] | None":
        rule = self._config.get(feature)
        if not self._enabled or rule is None or rule.mode != GuardMode.FLAG:
            return None
        if len(self._pending) >= self._max_pending:
            metrics.record_skipped(feature)
            return None
        task = asyncio.ensure_future(self._flag_check(feature, question, reply, cards))
        self._pending.add(task)
        task.add_done_callback(self._pending.discard)
        return task

    async def _flag_check(
        self,
        feature: str,
        question: str,
        reply: "AssistantReply",
        cards: list[ProductCard],
    ) -> GuardOutcome:
        try:
            passed, _ = await self._check(
                feature, GuardMode.FLAG, question, reply, cards
            )
        except Exception as exc:
            logger.warning("assistant_guard.error error={}", type(exc).__name__)
            metrics.record_decision(feature, GuardMode.FLAG, "guard_error")
            return GuardOutcome(reply, GuardVerdict.ERROR, (GUARD_ERROR_TAG,))
        if passed:
            metrics.record_decision(feature, GuardMode.FLAG, GuardVerdict.PASS)
            return GuardOutcome(reply, GuardVerdict.PASS)
        metrics.record_decision(feature, GuardMode.FLAG, GuardVerdict.FAIL)
        return GuardOutcome(reply, GuardVerdict.FAIL, (GUARD_FAIL_TAG,))

    async def _check(
        self,
        feature: str,
        mode: GuardMode,
        question: str,
        reply: "AssistantReply",
        cards: list[ProductCard],
    ) -> tuple[bool, str]:
        facts = "\n".join(
            f"- [{c.listing_id}] "
            + listing_block(c.title, f" | giá {c.price} {c.currency}")
            for c in cards
        )
        messages = [
            ("system", with_data_rule(_JUDGE_PROMPT)),
            (
                "human",
                f"{tagged('question', question)}\n{tagged('reply', reply.text)}\n"
                f"Dữ kiện:\n{facts}",
            ),
        ]
        started = time.perf_counter()
        try:
            result = await self._judge.ainvoke(messages, timeout=self._timeout_seconds)
        finally:
            metrics.observe_judge(feature, mode, time.perf_counter() - started)
        try:
            data = json.loads(str(result.content))
        except ValueError as exc:
            raise _JudgeError("malformed") from exc
        if not isinstance(data, dict) or data.get("verdict") not in (
            GuardVerdict.PASS,
            GuardVerdict.FAIL,
        ):
            raise _JudgeError("malformed")
        critique = data.get("critique")
        return data["verdict"] == GuardVerdict.PASS, critique if isinstance(
            critique, str
        ) else ""
