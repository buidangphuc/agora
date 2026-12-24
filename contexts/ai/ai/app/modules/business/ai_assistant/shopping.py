import asyncio
import math
import re
import time
import unicodedata
import uuid
from dataclasses import dataclass, replace
from typing import Any, Final, Protocol

from loguru import logger

from app.core.redaction import RedactionPolicy
from app.modules.ai.llm.langfuse import LLMTraceContext
from app.modules.ai.llm.runtime import ANSWERING_TARGET
from app.modules.business.ai_assistant import metrics
from app.modules.business.ai_assistant.arms import (
    ArmAssigner,
    ArmAssignment,
    guard_overrides,
)
from app.modules.business.ai_assistant.classifier import classify_feature
from app.modules.business.ai_assistant.grounding import (
    ListingGrounding,
    amount_in_dong,
)
from app.modules.business.ai_assistant.guard import AnswerGuard
from app.modules.business.ai_assistant.schemas import (
    ProductCard,
    ShoppingAssistantRequest,
    ShoppingAssistantResponse,
)
from app.modules.business.ai_assistant.text import strip_accents
from app.modules.business.ai_assistant.untrusted import (
    listing_block,
    tagged,
    with_data_rule,
)

MOCK_BACKEND: Final = "mock"
LLM_BACKEND: Final = "llm_router"
MODEL_NAME: Final = "assistant-v1"
SYNTHETIC_PRINCIPAL_ID: Final = "service-eval-synth"
SYNTHETIC_PRINCIPAL_TYPE: Final = "service"

SEARCH_UNAVAILABLE_REPLY: Final = (
    "Dạ xin lỗi bạn, hiện mình chưa tra cứu được kho sản phẩm nên chưa gợi ý được "
    "sản phẩm cụ thể. Bạn thử lại sau ít phút hoặc mô tả thêm nhu cầu để mình tư vấn nhé!"
)


@dataclass(frozen=True, slots=True)
class TokenUsage:
    input_tokens: int
    output_tokens: int
    target: str


@dataclass(frozen=True, slots=True)
class TokenPrices:
    target: str
    input_per_million: float
    output_per_million: float


@dataclass(frozen=True, slots=True)
class AssistantReply:
    text: str
    backend: str
    usage: TokenUsage | None = None


class AssistantReplier(Protocol):
    async def compose(
        self,
        message: str,
        cards: list[ProductCard],
        *,
        model_target: str | None = None,
        prompt_version: int | None = None,
        fallback_message: str | None = None,
    ) -> AssistantReply: ...


class MockAssistantReplier:
    async def compose(
        self,
        message: str,
        cards: list[ProductCard],
        *,
        model_target: str | None = None,
        prompt_version: int | None = None,
        fallback_message: str | None = None,
    ) -> AssistantReply:
        text = message if fallback_message is None else fallback_message
        return AssistantReply(_build_assistant_reply(text, cards), MOCK_BACKEND)


ASSISTANT_SYSTEM_PROMPT_NAME: Final = "ai/assistant-system"
ASSISTANT_SYSTEM_PROMPT: Final = (
    "Bạn là trợ lý mua sắm. Chỉ giới thiệu các sản phẩm trong danh sách, "
    "giữ nguyên tên và giá, in đậm tên sản phẩm bằng **tên**. "
    "Không bịa sản phẩm hay giá."
)
_BOLD = re.compile(r"\*\*(.+?)\*\*")
_THOUSAND: Final = r"k|nghìn|nghin|ngàn|ngan"
_MILLION: Final = r"triệu|trieu|tr"
_PRICE_WORD: Final = (
    r"\b(?:gi[áa](?:[\s:]+(?:ch[ỉi]|c[òo]n|c[óo]|l[àa]))*|ch[ỉi]|c[òo]n)"
    r"(?:[\s:]+(?:kho[ảa]ng|t[ừu]|t[ầa]m))?[\s:]*"
)
_MILLION_AND_THOUSAND = re.compile(
    rf"(\d+)\s*(?:{_MILLION})\s*(\d{{1,3}})\s*(?:{_THOUSAND})(?!\w)"
)
_MILLION_AND_FRACTION = re.compile(r"(\d+)tr(\d{1,3})(?:đ|₫)?(?!\w)")
_PRICE_MENTION = re.compile(
    r"(\d+(?:[.,]\d+)*)\s*"
    rf"(?:({_THOUSAND}|{_MILLION})|đ|₫|đồng(?!\s+hồ)|vnđ|vnd|(?<=[.,]\d{{3}})\s*dong)(?!\w)"
)
_BARE_PRICE = re.compile(
    rf"(?=\bgi[áa]\b){_PRICE_WORD}(\d{{1,3}}(?:[.,]\d{{3}})+)"
    rf"(?!\w|[.,]\d|\s*(?:{_THOUSAND}|{_MILLION})(?!\w))"
)
_RESOLUTION = re.compile(rf"({_PRICE_WORD})?(?<![\w.,])[2458]k(?!\w)")


def _prices_in(text: str) -> list[int | None]:
    text = unicodedata.normalize("NFKC", text).lower()
    text = _MILLION_AND_THOUSAND.sub(lambda m: f"{m[1]}.{int(m[2]):03d}tr", text)
    text = _MILLION_AND_FRACTION.sub(r"\1.\2tr", text)
    text = _RESOLUTION.sub(lambda m: m[0] if m[1] else " ", text)
    mentions = _PRICE_MENTION.findall(text)
    mentions += [(digits, "") for digits in _BARE_PRICE.findall(text)]
    return [amount_in_dong(digits, strip_accents(unit)) for digits, unit in mentions]


def _reply_matches_cards(text: str, cards: list[ProductCard]) -> bool:
    titles = {card.title.casefold() for card in cards}
    prices = {card.price for card in cards}
    bold = [b.strip().casefold() for b in _BOLD.findall(text)]
    if not bold or any(b not in titles for b in bold):
        return False
    return all(price in prices for price in _prices_in(_BOLD.sub(" ", text)))


def _reported_usage(result: Any) -> TokenUsage | None:
    usage = getattr(result, "usage_metadata", None)
    if not usage or not usage.get("input_tokens"):
        return None
    metadata = getattr(result, "response_metadata", None) or {}
    return TokenUsage(
        int(usage["input_tokens"]),
        int(usage.get("output_tokens") or 0),
        str(metadata.get(ANSWERING_TARGET, "")),
    )


class LLMAssistantReplier:
    def __init__(
        self, llm: Any, *, timeout_seconds: float, prompts: Any = None
    ) -> None:
        self._llm = llm
        self._prompts = prompts
        self._timeout_seconds = timeout_seconds
        self._fallback = MockAssistantReplier()

    async def compose(
        self,
        message: str,
        cards: list[ProductCard],
        *,
        model_target: str | None = None,
        prompt_version: int | None = None,
        fallback_message: str | None = None,
    ) -> AssistantReply:
        fallback = message if fallback_message is None else fallback_message
        facts = "\n".join(
            "- "
            + listing_block(
                c.title,
                f" | giá {c.price} {c.currency}"
                + (f" | đánh giá {c.rating_text}" if c.rating_text else ""),
            )
            for c in cards
        )
        system = ASSISTANT_SYSTEM_PROMPT
        if prompt_version is not None and self._prompts is not None:
            system = await self._prompts.system_prompt(version=prompt_version)
        messages = [
            ("system", with_data_rule(system)),
            ("human", f"{tagged('question', message)}\nSản phẩm:\n{facts}"),
        ]
        llm_kwargs: dict[str, Any] = {"target": model_target} if model_target else {}
        try:
            result = await self._llm.ainvoke(
                messages, timeout=self._timeout_seconds, **llm_kwargs
            )
            text = str(result.content).strip()
        except Exception as exc:
            logger.warning("shopping_assistant.llm_failed error={}", type(exc).__name__)
            return await self._fallback.compose(fallback, cards)
        usage = _reported_usage(result)
        if not _reply_matches_cards(text, cards):
            logger.warning("shopping_assistant.llm_reply_rejected")
            return replace(await self._fallback.compose(fallback, cards), usage=usage)
        return AssistantReply(text, LLM_BACKEND, usage)


class ShoppingAssistantService:
    def __init__(
        self,
        grounding: ListingGrounding,
        replier: AssistantReplier,
        *,
        redaction: RedactionPolicy,
        guard: AnswerGuard | None = None,
        arms: ArmAssigner | None = None,
        tracker: Any = None,
        token_prices: TokenPrices | None = None,
    ) -> None:
        self._tracker = tracker
        self._token_prices = token_prices
        self._arms = arms
        self._guard = guard
        self._grounding = grounding
        self._replier = replier
        self._redaction = redaction
        self._deferred_exports: set[asyncio.Task[None]] = set()

    async def answer(
        self,
        request: ShoppingAssistantRequest,
        *,
        principal_id: str = "",
        principal_type: str = "",
        trace: dict[str, Any] | None = None,
    ) -> ShoppingAssistantResponse:
        started = time.perf_counter()
        if self._arms is not None:
            assignment = await self._arms.assign(principal_id)
        else:
            assignment = ArmAssignment("control", "none", "")
        overrides = assignment.overrides
        retrieval = overrides.get("retrieval", {})
        guard = self._guard
        applied = {
            key for key in overrides if key != "guard_config" or guard is not None
        }
        if trace is not None:
            metadata = trace.setdefault("metadata", {})
            metadata["arm"] = assignment.arm
            metadata["arm_status"] = assignment.status
            metadata["arm_flag"] = assignment.flag
            if applied:
                metadata["arm_overrides"] = sorted(applied)
            tags = trace.setdefault("tags", [])
            tags.append(f"arm:{assignment.arm}")
            if (
                principal_type == SYNTHETIC_PRINCIPAL_TYPE
                and principal_id == SYNTHETIC_PRINCIPAL_ID
            ):
                tags.append("synthetic")
        if guard is not None and "guard_config" in overrides:
            guard = guard.with_config(guard_overrides(overrides["guard_config"]))
        compose_kwargs = {
            key: overrides[key]
            for key in ("model_target", "prompt_version")
            if key in overrides
        }
        query = request.message.strip()
        safe_query = self._redaction.redact_text(query)
        logger.info("shopping_assistant.query message={}", safe_query)

        ground_kwargs = (
            {"page_size": retrieval["page_size"]} if "page_size" in retrieval else {}
        )
        grounded = await self._grounding.ground(query, **ground_kwargs)
        if "max_cards" in retrieval and len(grounded.cards) > retrieval["max_cards"]:
            grounded = replace(grounded, cards=grounded.cards[: retrieval["max_cards"]])
        feature = classify_feature(query, grounded)
        guard_verdict = "none"
        guard_tags: tuple[str, ...] = ()
        flag_task = None
        usages: list[TokenUsage | None] = []

        async def compose(message: str, **kwargs: Any) -> AssistantReply:
            usages.append(None)
            composed = await self._replier.compose(
                message, grounded.cards, **kwargs, **compose_kwargs
            )
            usages[-1] = composed.usage
            return composed

        if grounded.failed:
            reply = AssistantReply(SEARCH_UNAVAILABLE_REPLY, MOCK_BACKEND)
        elif not grounded.cards:
            reply = AssistantReply(_build_assistant_reply(safe_query, []), MOCK_BACKEND)
        else:
            reply = await compose(safe_query)
            if guard is not None:
                cards = grounded.cards

                async def regenerate(critique: str) -> AssistantReply:
                    return await compose(
                        f"{safe_query}\n\nGiám khảo phản hồi: {critique}",
                        fallback_message=safe_query,
                    )

                flag_task = await guard.flag(
                    feature=feature,
                    question=safe_query,
                    reply=reply,
                    cards=cards,
                )
                outcome = await guard.hold(
                    feature=feature,
                    question=safe_query,
                    reply=reply,
                    cards=cards,
                    regenerate=regenerate,
                )
                reply = outcome.reply
                guard_verdict = outcome.verdict
                guard_tags = outcome.tags

        metrics.record_reply(assignment.arm)
        model_version = f"{reply.backend}:{MODEL_NAME}"
        if grounded.search_model_version:
            model_version += f"|{grounded.search_model_version}"
        request_id = uuid.uuid4().hex
        export = {
            "question": safe_query,
            "answer": self._redaction.redact_text(reply.text),
            "cards": self._card_facts(grounded.cards),
            "request_id": request_id,
            "principal_id": principal_id,
            "feature": feature,
            "guard_verdict": guard_verdict,
            "guard_tags": guard_tags,
            "latency_ms": math.ceil((time.perf_counter() - started) * 1000),
            "token_cost": self._token_cost(usages),
        }
        if flag_task is None:
            self._export_trace(trace, **export)
        else:
            deferred = asyncio.ensure_future(
                self._export_after_flag(flag_task, trace, export)
            )
            self._deferred_exports.add(deferred)
            deferred.add_done_callback(self._deferred_exports.discard)
        return ShoppingAssistantResponse(
            reply_text=reply.text,
            product_cards=grounded.cards,
            suggested_followups=_build_suggested_followups(query),
            request_id=request_id,
            model_version=model_version,
        )

    async def flush_traces(self, *, timeout_seconds: float) -> None:
        if self._deferred_exports:
            await asyncio.wait(self._deferred_exports, timeout=timeout_seconds)
        if self._tracker is None:
            return
        try:
            await asyncio.to_thread(self._tracker.flush)
        except Exception as exc:
            logger.warning(
                "shopping_assistant.trace_flush_failed error={}", type(exc).__name__
            )

    def _token_cost(self, usages: list[TokenUsage | None]) -> float | None:
        reported = [usage for usage in usages if usage is not None]
        prices = self._token_prices
        if prices is None or not reported or len(reported) < len(usages):
            return None
        if any(usage.target != prices.target for usage in reported):
            return None
        cost = sum(
            usage.input_tokens * prices.input_per_million
            + usage.output_tokens * prices.output_per_million
            for usage in reported
        )
        return round(cost / 1_000_000, 6)

    async def _export_after_flag(
        self,
        flag_task: "asyncio.Task[Any]",
        trace: dict[str, Any] | None,
        export: dict[str, Any],
    ) -> None:
        try:
            outcome = await flag_task
            export = {
                **export,
                "guard_verdict": outcome.verdict,
                "guard_tags": (*export["guard_tags"], *outcome.tags),
            }
        except Exception as exc:
            logger.warning("assistant_guard.flag_failed error={}", type(exc).__name__)
        self._export_trace(trace, **export)

    def _card_facts(self, cards: list[ProductCard]) -> list[dict[str, Any]]:
        return [
            {
                "listing_id": card.listing_id,
                "title": self._redaction.redact_text(card.title),
                "price": card.price,
                "currency": card.currency,
                "image_url": card.image_url,
            }
            for card in cards
        ]

    def _export_trace(
        self,
        trace: dict[str, Any] | None,
        *,
        question: str,
        answer: str,
        cards: list[dict[str, Any]],
        request_id: str,
        principal_id: str,
        feature: str,
        guard_verdict: str,
        guard_tags: tuple[str, ...],
        latency_ms: int,
        token_cost: float | None,
    ) -> None:
        if self._tracker is None:
            return
        try:
            trace = trace or {}
            metadata = {
                key: value
                for key, value in trace.get("metadata", {}).items()
                if key not in ("scenario", "gold_verdict")
            }
            metadata.update(
                feature=feature,
                guard_verdict=guard_verdict,
                request_id=request_id,
                latency_ms=latency_ms,
            )
            if token_cost is not None:
                metadata["token_cost"] = token_cost
            tags = [
                tag
                for tag in trace.get("tags", [])
                if tag != "assistant" and not tag.startswith("feature:")
            ]
            tags = ["assistant", f"feature:{feature}", *tags, *guard_tags]
            self._tracker.export_trace(
                LLMTraceContext(
                    run_name="shopping_assistant",
                    user_id=principal_id or None,
                    request_id=request_id,
                    tags=tuple(dict.fromkeys(tags)),
                    metadata=metadata,
                    input=question,
                    output={"answer": answer, "cards": cards},
                )
            )
        except Exception as exc:
            logger.warning(
                "shopping_assistant.trace_failed error={}", type(exc).__name__
            )


def _build_assistant_reply(query: str, products: list[ProductCard]) -> str:
    if not products:
        return (
            f'Dạ chào bạn! Hiện tại mình chưa tìm thấy sản phẩm chính xác cho yêu cầu "{query}". '
            "Bạn có thể thử tìm với các từ khóa phổ biến như 'áo thun', 'tai nghe', 'giày sneaker', hoặc 'bình giữ nhiệt' nha!"
        )

    top_item = products[0]
    count = len(products)
    rating = f", đánh giá {top_item.rating_text}" if top_item.rating_text else ""
    return (
        f'Dạ chào bạn! Dựa trên tìm kiếm "{query}", AI Assistant tìm thấy {count} sản phẩm phù hợp. '
        f"Nổi bật nhất là **{top_item.title}** với giá **{top_item.price:,.0f}đ**{rating}. "
        "Bạn tham khảo các thẻ sản phẩm bên dưới để xem chi tiết nhé!"
    )


def _build_suggested_followups(query: str) -> list[str]:
    norm = strip_accents(query)
    if any(k in norm for k in ["ao", "quan", "vay", "giay", "thoi trang"]):
        return [
            "Sản phẩm này có những size và màu nào?",
            "Có mã freeship hoặc giảm giá thêm không shop?",
            "Chính sách đổi trả size như thế nào?",
        ]
    if any(
        k in norm
        for k in ["tai nghe", "ban phim", "chuot", "sac", "dien thoai", "cong nghe"]
    ):
        return [
            "Sản phẩm có được bảo hành chính hãng bao lâu?",
            "Có hỗ trợ kết nối cả iOS và Android không?",
            "Giao hàng nhanh trong ngày được không shop?",
        ]
    if any(k in norm for k in ["my pham", "kem", "serum", "da"]):
        return [
            "Sản phẩm này phù hợp cho loại da nào?",
            "Cách sử dụng mang lại hiệu quả tốt nhất?",
            "Cam kết hàng chính hãng 100% không shop?",
        ]
    return [
        "Shop có sẵn hàng để giao ngay không?",
        "Có được kiểm tra hàng trước khi thanh toán không?",
        "Tư vấn thêm cho mình các sản phẩm tương tự nhé!",
    ]
