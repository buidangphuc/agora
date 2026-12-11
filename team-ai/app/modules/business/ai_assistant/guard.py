import asyncio
import json
from collections.abc import Awaitable, Callable, Mapping
from dataclasses import dataclass, field
from typing import TYPE_CHECKING, Any, Final, Literal

from loguru import logger

from app.modules.business.ai_assistant.schemas import ProductCard

if TYPE_CHECKING:
    from app.modules.business.ai_assistant.shopping import AssistantReply

GUARD_FAIL_TAG: Final = "guard_fail"
GUARD_ERROR_TAG: Final = "guard_error"

_JUDGE_PROMPT: Final = (
    "Bạn là giám khảo kiểm tra câu trả lời của trợ lý mua sắm. "
    "Chỉ dựa vào dữ kiện sản phẩm được cung cấp, đánh giá câu trả lời có đúng sự thật không "
    "(giá, tình trạng hàng, COD, đổi trả). "
    'Trả lời duy nhất một JSON: {"verdict": "pass" | "fail", "critique": "<lý do ngắn>"}.'
)


@dataclass(frozen=True, slots=True)
class FeatureGuard:
    mode: Literal["hold", "flag"]
    safe_answer: str = ""


@dataclass(frozen=True, slots=True)
class GuardOutcome:
    reply: "AssistantReply"
    verdict: Literal["pass", "fail", "error", "none"]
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
    ) -> None:
        self._judge = judge
        self._config = config
        self._timeout_seconds = timeout_seconds
        self._enabled = enabled

    def is_hold(self, feature: str) -> bool:
        rule = self._config.get(feature)
        return self._enabled and rule is not None and rule.mode == "hold"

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
            return GuardOutcome(reply, "none")
        rule = self._config[feature]
        try:
            passed, critique = await self._check(question, reply, cards)
            if passed:
                return GuardOutcome(reply, "pass")
            second = await regenerate(critique)
        except Exception as exc:
            logger.warning("assistant_guard.error error={}", type(exc).__name__)
            return GuardOutcome(reply, "error", (GUARD_ERROR_TAG,))
        try:
            passed, _ = await self._check(question, second, cards)
        except Exception as exc:
            logger.warning("assistant_guard.error error={}", type(exc).__name__)
            return GuardOutcome(second, "error", (GUARD_ERROR_TAG,))
        if passed:
            return GuardOutcome(second, "pass")
        safe = type(second)(rule.safe_answer, second.backend)
        return GuardOutcome(safe, "fail", (GUARD_FAIL_TAG,))

    async def _check(
        self, question: str, reply: "AssistantReply", cards: list[ProductCard]
    ) -> tuple[bool, str]:
        facts = "\n".join(f"- {c.title} | giá {c.price} {c.currency}" for c in cards)
        messages = [
            ("system", _JUDGE_PROMPT),
            (
                "human",
                f"Câu hỏi: {question}\nCâu trả lời: {reply.text}\nDữ kiện:\n{facts}",
            ),
        ]
        result = await asyncio.wait_for(
            self._judge.ainvoke(messages), timeout=self._timeout_seconds
        )
        try:
            data = json.loads(str(result.content))
        except ValueError as exc:
            raise _JudgeError("malformed") from exc
        if not isinstance(data, dict) or data.get("verdict") not in ("pass", "fail"):
            raise _JudgeError("malformed")
        critique = data.get("critique")
        return data["verdict"] == "pass", critique if isinstance(critique, str) else ""
