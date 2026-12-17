import hashlib
import hmac
import json
from typing import Any, cast

import pytest
from pydantic import ValidationError

from app.modules.ai.llm.langfuse import (
    LangfuseLLMTracker,
    LLMTraceContext,
    build_langfuse_tracker,
)
from tests.factories import build_test_settings


def _pseudonym(key: str, value: str) -> str:
    return hmac.new(key.encode(), value.encode(), hashlib.sha256).hexdigest()


def _fake(client: object) -> Any:
    return cast(Any, client)


class FakeLangfuseClient:
    def __init__(self) -> None:
        self.prompts = []
        self.scores = []
        self.flushed = False

    def get_prompt(self, name: str, **kwargs):
        self.prompts.append((name, kwargs))
        return {"name": name, "kwargs": kwargs}

    def create_score(self, **kwargs):
        self.scores.append(kwargs)
        return {"score_id": "score-1", **kwargs}

    def flush(self) -> None:
        self.flushed = True


def test_langfuse_tracker_builds_isolated_callback_config_per_llm_instance():
    callbacks = []

    def callback_factory():
        callback = object()
        callbacks.append(callback)
        return callback

    support_tracker = LangfuseLLMTracker(
        instance_id="support-answer",
        service_name="support",
        client=_fake(FakeLangfuseClient()),
        callback_handler_factory=callback_factory,
        user_id_hmac_key="hmac-key",  # pragma: allowlist secret
    )
    finance_tracker = LangfuseLLMTracker(
        instance_id="finance-audit",
        service_name="finance",
        client=_fake(FakeLangfuseClient()),
        callback_handler_factory=callback_factory,
    )

    support_config = support_tracker.trace_config(
        LLMTraceContext(
            run_name="support.answer",
            session_id="session-1",
            user_id="user-1",
            request_id="request-1",
            tags=("rag",),
            metadata={"tenant": "tenant-a"},
        )
    )
    finance_config = finance_tracker.trace_config(
        LLMTraceContext(run_name="finance.audit")
    )

    assert support_config["callbacks"] == [callbacks[0]]
    assert finance_config["callbacks"] == [callbacks[1]]
    assert support_config["callbacks"][0] is not finance_config["callbacks"][0]
    assert support_config["run_name"] == "support.answer"
    assert support_config["metadata"]["llm_instance_id"] == "support-answer"
    assert support_config["metadata"]["service_name"] == "support"
    assert support_config["metadata"]["request_id"] == "request-1"
    assert support_config["metadata"]["langfuse_session_id"] == "session-1"
    assert support_config["metadata"]["langfuse_user_id"] == _pseudonym(
        "hmac-key", "user-1"
    )
    assert support_config["metadata"]["tenant"] == "tenant-a"
    assert "llm_instance:support-answer" in support_config["tags"]
    assert "service:support" in support_config["tags"]
    assert "rag" in support_config["tags"]
    assert finance_config["metadata"]["llm_instance_id"] == "finance-audit"
    assert finance_config["metadata"]["service_name"] == "finance"


def test_disabled_langfuse_tracker_keeps_instance_metadata_without_callbacks():
    tracker = LangfuseLLMTracker(
        instance_id="local-dev",
        service_name="sandbox",
    )

    config = tracker.trace_config(LLMTraceContext(run_name="local.run"))

    assert "callbacks" not in config
    assert config["run_name"] == "local.run"
    assert config["metadata"]["llm_instance_id"] == "local-dev"
    assert config["metadata"]["service_name"] == "sandbox"


def test_langfuse_tracker_fetches_prompts_with_cache_and_label_controls():
    client = FakeLangfuseClient()
    tracker = LangfuseLLMTracker(
        instance_id="planner",
        service_name="research",
        client=_fake(client),
        prompt_cache_ttl_seconds=300,
    )

    prompt = tracker.get_prompt("agent-planner", label="staging")

    assert prompt == {
        "name": "agent-planner",
        "kwargs": {"label": "staging", "cache_ttl_seconds": 300},
    }
    assert client.prompts == [
        ("agent-planner", {"label": "staging", "cache_ttl_seconds": 300})
    ]


def test_langfuse_tracker_records_custom_eval_scores_not_feedback():
    client = FakeLangfuseClient()
    tracker = LangfuseLLMTracker(
        instance_id="judge",
        service_name="eval",
        client=_fake(client),
    )

    result = tracker.score_trace(
        trace_id="trace-1",
        name="correctness",
        value=0.83,
        data_type="NUMERIC",
        comment="passes custom eval threshold",
    )

    assert result["trace_id"] == "trace-1"
    assert client.scores == [
        {
            "trace_id": "trace-1",
            "name": "correctness",
            "value": 0.83,
            "data_type": "NUMERIC",
            "comment": "passes custom eval threshold",
        }
    ]


def test_build_langfuse_tracker_uses_local_env_credentials(
    monkeypatch,
    test_settings,
):
    client = FakeLangfuseClient()

    expected_public_key = "lf_pk_local_ai_platform"  # pragma: allowlist secret
    expected_secret_key = "lf_sk_local_ai_platform"  # pragma: allowlist secret

    def fake_build_langfuse_client(settings):
        assert expected_public_key == settings.LANGFUSE_PUBLIC_KEY
        assert expected_secret_key == settings.LANGFUSE_SECRET_KEY
        assert settings.LANGFUSE_BASE_URL == "http://localhost:3000"
        return client

    monkeypatch.setattr(
        "app.modules.ai.llm.langfuse._build_langfuse_client",
        fake_build_langfuse_client,
    )
    settings = test_settings.model_copy(
        update={
            "LANGFUSE_PUBLIC_KEY": "lf_pk_local_ai_platform",
            "LANGFUSE_SECRET_KEY": "lf_sk_local_ai_platform",  # pragma: allowlist secret
            "LANGFUSE_BASE_URL": "http://localhost:3000",
            "LANGFUSE_USER_ID_HMAC_KEY": "hmac-key",  # pragma: allowlist secret
        }
    )

    tracker = build_langfuse_tracker(
        settings,
        instance_id="local-instance",
        service_name="local-service",
    )

    assert tracker.client is client


def test_disabled_tracker_has_no_client_and_refuses_prompt_calls(test_settings):
    tracker = build_langfuse_tracker(
        test_settings,
        instance_id="off",
        service_name="test",
    )

    assert tracker.client is None
    tracker.flush()  # no client: nothing to flush, must not raise
    try:
        tracker.get_prompt("p")
    except RuntimeError as exc:
        assert "disabled" in str(exc)
    else:
        raise AssertionError("expected get_prompt to fail when disabled")


def test_tracker_flush_delegates_to_client():
    client = FakeLangfuseClient()
    tracker = LangfuseLLMTracker(
        instance_id="i", service_name="s", client=_fake(client)
    )

    tracker.flush()

    assert client.flushed is True


def test_trace_config_sends_hmac_pseudonym_and_no_raw_principal_id():
    tracker = LangfuseLLMTracker(
        instance_id="chat",
        service_name="team-ai",
        client=_fake(FakeLangfuseClient()),
        callback_handler_factory=object,
        user_id_hmac_key="hmac-key",  # pragma: allowlist secret
    )
    principal = "principal-raw-7f3a"

    config = tracker.trace_config(
        LLMTraceContext(
            run_name="chat.stream",
            session_id="s-1",
            user_id=principal,
            tags=("grpc", "chat"),
        )
    )

    expected = _pseudonym("hmac-key", principal)
    assert config["metadata"]["langfuse_user_id"] == expected
    assert expected == expected.lower() and len(expected) == 64
    exposed = json.dumps(
        {k: v for k, v in config.items() if k != "callbacks"}, default=str
    )
    assert principal not in exposed.replace(expected, "")


def test_enabled_without_hmac_key_fails():
    with pytest.raises(ValidationError, match="LANGFUSE_USER_ID_HMAC_KEY"):
        build_test_settings(
            LANGFUSE_PUBLIC_KEY="pk",
            LANGFUSE_SECRET_KEY="sk",  # pragma: allowlist secret
        )


def test_trace_tags_also_travel_as_langfuse_tags_metadata():
    tracker = LangfuseLLMTracker(
        instance_id="grpc-chat",
        service_name="team-ai.chat",
        client=_fake(FakeLangfuseClient()),
        callback_handler_factory=object,
        default_tags=("grpc",),
    )

    config = tracker.trace_config(LLMTraceContext(tags=("chat",)))

    assert config["metadata"]["langfuse_tags"] == config["tags"]
    assert "chat" in config["metadata"]["langfuse_tags"]
