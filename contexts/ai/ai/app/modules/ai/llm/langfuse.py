"""Per-instance Langfuse tracker: trace config, prompt registry, eval scores."""

from __future__ import annotations

import hashlib
import hmac
import json
from collections.abc import Callable
from dataclasses import dataclass, field
from typing import TYPE_CHECKING, Any, Literal

from loguru import logger

from app.core.config import Settings
from app.modules.ai.llm.trace_mask import mask_trace_content

if TYPE_CHECKING:
    from langfuse import Langfuse

LangfuseScoreDataType = Literal["NUMERIC", "CATEGORICAL", "BOOLEAN", "TEXT"]


@dataclass(frozen=True)
class LLMTraceContext:
    run_name: str | None = None
    session_id: str | None = None
    user_id: str | None = None
    request_id: str | None = None
    tags: tuple[str, ...] = ()
    metadata: dict[str, object] = field(default_factory=dict)
    input: str | None = None
    output: str | dict[str, object] | None = None


@dataclass
class LangfuseLLMTracker:
    instance_id: str
    service_name: str
    client: Langfuse | None = None  # None = tracing disabled
    callback_handler_factory: Callable[[], Any] | None = None
    default_tags: tuple[str, ...] = ()
    prompt_cache_ttl_seconds: int = 60
    user_id_hmac_key: str = ""

    def trace_config(self, context: LLMTraceContext | None = None) -> dict[str, Any]:
        context = context or LLMTraceContext()
        tags = self._tags(context)
        config: dict[str, Any] = {
            "metadata": {**self._metadata(context), "langfuse_tags": tags},
            "tags": tags,
        }
        if context.run_name:
            config["run_name"] = context.run_name
        if self.client is not None:
            config["callbacks"] = [self._new_callback_handler()]
        return config

    def export_trace(self, context: LLMTraceContext) -> None:
        if self.client is None:
            return
        try:
            from langfuse import propagate_attributes

            tags = self._tags(context)
            metadata = self._metadata(context)
            name = context.run_name or "shopping_assistant"
            user_id = metadata.get("langfuse_user_id")
            session_id = metadata.get("langfuse_session_id")
            with self.client.start_as_current_observation(
                name=name, as_type="span", input=context.input, output=context.output
            ):
                with propagate_attributes(
                    user_id=str(user_id) if user_id else None,
                    session_id=str(session_id) if session_id else None,
                    tags=tags,
                    metadata={
                        key: value if isinstance(value, str) else json.dumps(value)
                        for key, value in metadata.items()
                    },
                    trace_name=name,
                ):
                    pass
        except Exception as exc:
            logger.warning("langfuse.export_failed error={}", type(exc).__name__)

    def get_prompt(
        self,
        name: str,
        *,
        label: str | None = None,
        version: int | None = None,
        cache_ttl_seconds: int | None = None,
        fallback: str | None = None,
        max_retries: int | None = None,
    ) -> Any:
        client = self._require_client()
        kwargs: dict[str, Any] = {
            "cache_ttl_seconds": (
                self.prompt_cache_ttl_seconds
                if cache_ttl_seconds is None
                else cache_ttl_seconds
            )
        }
        if label is not None:
            kwargs["label"] = label
        if version is not None:
            kwargs["version"] = version
        if fallback is not None:
            kwargs["fallback"] = fallback
        if max_retries is not None:
            kwargs["max_retries"] = max_retries
        return client.get_prompt(name, **kwargs)

    def score_trace(
        self,
        *,
        trace_id: str,
        name: str,
        value: float | str | bool,
        data_type: LangfuseScoreDataType,
        comment: str | None = None,
        observation_id: str | None = None,
    ) -> Any:
        client = self._require_client()
        payload: dict[str, Any] = {
            "trace_id": trace_id,
            "name": name,
            "value": value,
            "data_type": data_type,
        }
        if comment is not None:
            payload["comment"] = comment
        if observation_id is not None:
            payload["observation_id"] = observation_id
        return client.create_score(**payload)

    def flush(self) -> None:
        if self.client is not None:
            self.client.flush()

    def _metadata(self, context: LLMTraceContext) -> dict[str, object]:
        metadata = {
            "llm_instance_id": self.instance_id,
            "service_name": self.service_name,
            **context.metadata,
        }
        if context.request_id:
            metadata["request_id"] = context.request_id
        if context.session_id:
            metadata["langfuse_session_id"] = context.session_id
        if context.user_id and self.user_id_hmac_key:
            metadata["langfuse_user_id"] = self._pseudonym(context.user_id)
        return {key: mask_trace_content(data=item) for key, item in metadata.items()}

    def _pseudonym(self, user_id: str) -> str:
        return hmac.new(
            self.user_id_hmac_key.encode(), user_id.encode(), hashlib.sha256
        ).hexdigest()

    def _tags(self, context: LLMTraceContext) -> list[str]:
        return [
            f"llm_instance:{self.instance_id}",
            f"service:{self.service_name}",
            *self.default_tags,
            *(str(mask_trace_content(data=tag)) for tag in context.tags),
        ]

    def _new_callback_handler(self) -> Any:
        if self.callback_handler_factory is not None:
            return self.callback_handler_factory()

        try:
            from app.modules.ai.llm.callback import MaskedCallbackHandler
        except ImportError as exc:
            raise RuntimeError(
                "langfuse is required when the Langfuse keys are set"
            ) from exc
        return MaskedCallbackHandler()

    def _require_client(self) -> Langfuse:
        if self.client is None:
            raise RuntimeError("Langfuse is disabled for this LLM instance")
        return self.client


def build_langfuse_tracker(
    settings: Settings,
    *,
    instance_id: str,
    service_name: str,
    tags: tuple[str, ...] = (),
) -> LangfuseLLMTracker:
    if not settings.langfuse_enabled:
        return LangfuseLLMTracker(
            instance_id=instance_id,
            service_name=service_name,
            default_tags=tags,
            prompt_cache_ttl_seconds=settings.LANGFUSE_PROMPT_CACHE_TTL_SECONDS,
        )

    return LangfuseLLMTracker(
        instance_id=instance_id,
        service_name=service_name,
        client=_build_langfuse_client(settings),
        default_tags=tags,
        prompt_cache_ttl_seconds=settings.LANGFUSE_PROMPT_CACHE_TTL_SECONDS,
        user_id_hmac_key=settings.LANGFUSE_USER_ID_HMAC_KEY,
    )


def _build_langfuse_client(settings: Settings) -> Langfuse:
    try:
        from langfuse import Langfuse
    except ImportError as exc:
        raise RuntimeError(
            "langfuse package is required for Langfuse tracking"
        ) from exc

    return Langfuse(
        public_key=settings.LANGFUSE_PUBLIC_KEY,
        secret_key=settings.LANGFUSE_SECRET_KEY,
        base_url=settings.LANGFUSE_BASE_URL,
        environment=settings.ENVIRONMENT,
        release=settings.VERSION,
        mask=mask_trace_content,
    )
