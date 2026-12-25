from pathlib import Path

import pytest
import yaml
from pydantic import ValidationError

from scripts.check_env_example import ENV_EXAMPLE_PATH, parse_env_keys
from tests.factories import build_test_settings

_COMPOSE = Path(__file__).parents[6] / "infra/compose/services.yaml"

ASSISTANT_KEYS = (
    "ASSISTANT_BACKEND",
    "ASSISTANT_TIMEOUT_SECONDS",
    "ASSISTANT_SEARCH_TIMEOUT_SECONDS",
    "ASSISTANT_LISTING_TIMEOUT_SECONDS",
    "ASSISTANT_LISTING_ADDR",
    "ASSISTANT_LISTING_PRINCIPAL_ID",
    "ASSISTANT_LISTING_PRINCIPAL_SCOPES",
)


def test_assistant_defaults():
    """Scenario: Invalid backend value is rejected at boot (defaults)."""
    settings = build_test_settings()

    assert settings.ASSISTANT_BACKEND == "mock"
    assert settings.ASSISTANT_TIMEOUT_SECONDS == 8.0
    assert settings.ASSISTANT_SEARCH_TIMEOUT_SECONDS == 0.8
    assert settings.ASSISTANT_LISTING_TIMEOUT_SECONDS == 0.5
    assert settings.ASSISTANT_LISTING_PRINCIPAL_ID == "service-ai"
    assert settings.ASSISTANT_LISTING_PRINCIPAL_SCOPES == "listing.read"


def test_llm_router_backend_is_accepted():
    """Scenario: Invalid backend value is rejected at boot (valid value)."""
    assert (
        build_test_settings(ASSISTANT_BACKEND="llm_router").ASSISTANT_BACKEND
        == "llm_router"
    )


def test_invalid_backend_value_is_rejected_at_boot():
    """Scenario: Invalid backend value is rejected at boot."""
    with pytest.raises(ValidationError, match="ASSISTANT_BACKEND"):
        build_test_settings(ASSISTANT_BACKEND="other")


@pytest.mark.parametrize(
    "field",
    [
        "ASSISTANT_TIMEOUT_SECONDS",
        "ASSISTANT_SEARCH_TIMEOUT_SECONDS",
        "ASSISTANT_LISTING_TIMEOUT_SECONDS",
    ],
)
def test_timeouts_must_be_positive(field):
    """Scenario: Invalid backend value is rejected at boot (bounds)."""
    with pytest.raises(ValidationError, match=field):
        build_test_settings(**{field: 0})


def test_assistant_rag_min_score_is_removed():
    """Scenario: Invalid backend value is rejected at boot (RAG min score retired)."""
    assert "ASSISTANT_RAG_MIN_SCORE" not in type(build_test_settings()).model_fields


def test_env_example_lists_assistant_keys_and_drops_rag_min_score():
    """Scenario: Invalid backend value is rejected at boot (env example)."""
    keys = parse_env_keys(ENV_EXAMPLE_PATH.read_text(encoding="utf-8"))

    assert set(ASSISTANT_KEYS) <= keys
    assert "ASSISTANT_RAG_MIN_SCORE" not in keys


def _ai_service() -> dict:
    return yaml.safe_load(_COMPOSE.read_text())["services"]["ai"]


def test_compose_points_the_assistant_at_domain_with_the_mock_backend():
    """Scenario: Published in-stock listing becomes a card (compose wiring)."""
    env = _ai_service()["environment"]
    pairs = dict(item.split("=", 1) for item in env if isinstance(item, str))

    assert pairs["ASSISTANT_LISTING_ADDR"] == "listing:50051"
    assert pairs["ASSISTANT_BACKEND"] == "mock"


def test_compose_ai_waits_for_search_and_domain():
    """Scenario: Search is down (compose depends_on)."""
    depends = _ai_service()["depends_on"]

    assert {"search", "listing"} <= set(depends)


def test_compose_gives_ai_no_listing_index():
    """Scenario: The ai container needs no listing index."""
    service = _ai_service()
    keys = {item.split("=", 1)[0] for item in service["environment"]}

    assert [k for k in keys if k.startswith("RAG_")] == []
    assert "modelserve" not in service["depends_on"]


COPILOT_KEYS = ("COPILOT_BACKEND", "COPILOT_TIMEOUT_SECONDS")


def test_copilot_backend_accepts_only_known_values():
    """Scenario: Unknown backend value is rejected at boot (settings)"""
    assert build_test_settings(COPILOT_BACKEND="llm_router").COPILOT_BACKEND == (
        "llm_router"
    )
    with pytest.raises(ValidationError, match="COPILOT_BACKEND"):
        build_test_settings(COPILOT_BACKEND="gpt")


def test_copilot_timeout_must_be_positive():
    """Scenario: Unknown backend value is rejected at boot (timeout bound)"""
    with pytest.raises(ValidationError, match="COPILOT_TIMEOUT_SECONDS"):
        build_test_settings(COPILOT_TIMEOUT_SECONDS=0)


def test_env_example_lists_copilot_keys():
    """Scenario: Mock is the default and is deterministic (env example)"""
    keys = parse_env_keys(ENV_EXAMPLE_PATH.read_text(encoding="utf-8"))

    assert set(COPILOT_KEYS) <= keys


GUARD_KEYS = (
    "ASSISTANT_GUARD_ENABLED",
    "ASSISTANT_GUARD_CONFIG",
    "ASSISTANT_GUARD_TIMEOUT_MS",
    "ASSISTANT_GUARD_MAX_PENDING",
    "ASSISTANT_ARM_FLAG",
    "ASSISTANT_ARM_TIMEOUT_MS",
)


def test_guard_and_arm_defaults():
    """Scenario: Guard disabled bypasses the judge (defaults: enabled, bounded budgets)."""
    settings = build_test_settings()

    assert settings.ASSISTANT_GUARD_ENABLED is True
    assert settings.ASSISTANT_GUARD_TIMEOUT_MS == 800
    assert settings.ASSISTANT_GUARD_MAX_PENDING == 32
    assert settings.ASSISTANT_ARM_FLAG == "assistant-arm"
    assert settings.ASSISTANT_ARM_TIMEOUT_MS == 50


def test_guard_can_be_disabled():
    """Scenario: Guard disabled bypasses the judge."""
    assert (
        build_test_settings(ASSISTANT_GUARD_ENABLED=False).ASSISTANT_GUARD_ENABLED
        is False
    )


def test_unset_guard_config_loads():
    """Scenario: Default safe answers are the pinned texts (loads without config)."""
    build_test_settings()


@pytest.mark.parametrize(
    "value",
    [
        '{"price":{"mode":"stream","safe_answer":"x"}}',
        "not json",
        '["price"]',
    ],
)
def test_invalid_guard_config_stops_startup(value):
    """Scenario: An invalid mode stops startup."""
    with pytest.raises(ValidationError, match="ASSISTANT_GUARD_CONFIG"):
        build_test_settings(ASSISTANT_GUARD_CONFIG=value)


@pytest.mark.parametrize(
    "value",
    [
        '{"cod":{"mode":"hold","safe_answer":""}}',
        '{"price":{"mode":"hold"}}',
    ],
)
def test_hold_feature_without_safe_answer_stops_startup(value):
    """Scenario: A hold feature without a safe answer stops startup."""
    with pytest.raises(ValidationError, match="ASSISTANT_GUARD_CONFIG"):
        build_test_settings(ASSISTANT_GUARD_CONFIG=value)


def test_valid_partial_override_loads():
    """Scenario: A partial override keeps the other defaults (accepted)."""
    build_test_settings(
        ASSISTANT_GUARD_CONFIG='{"price":{"mode":"flag","safe_answer":""}}'
    )


@pytest.mark.parametrize(
    "field",
    [
        "ASSISTANT_GUARD_TIMEOUT_MS",
        "ASSISTANT_GUARD_MAX_PENDING",
        "ASSISTANT_ARM_TIMEOUT_MS",
    ],
)
def test_guard_budgets_must_be_positive(field):
    """Scenario: An invalid mode stops startup (bounds fail fast)."""
    with pytest.raises(ValidationError, match=field):
        build_test_settings(**{field: 0})


def test_env_example_lists_guard_keys():
    """Scenario: Guard disabled bypasses the judge (env example)."""
    keys = parse_env_keys(ENV_EXAMPLE_PATH.read_text(encoding="utf-8"))

    assert set(GUARD_KEYS) <= keys


PRICE_KEYS = (
    "ASSISTANT_INPUT_PRICE_PER_MILLION_TOKENS",
    "ASSISTANT_OUTPUT_PRICE_PER_MILLION_TOKENS",
)


def test_token_prices_are_unset_by_default_and_when_empty():
    for settings in (
        build_test_settings(),
        build_test_settings(**dict.fromkeys(PRICE_KEYS, "")),
    ):
        assert [getattr(settings, key) for key in PRICE_KEYS] == [None, None]


def test_token_prices_are_read_as_numbers():
    settings = build_test_settings(
        **dict(zip(PRICE_KEYS, ("0.15", "0.6"), strict=True))
    )
    assert [getattr(settings, key) for key in PRICE_KEYS] == [0.15, 0.6]


@pytest.mark.parametrize("key", PRICE_KEYS)
def test_one_token_price_alone_or_a_zero_price_stops_startup(key):
    with pytest.raises(ValidationError, match="must be set together"):
        build_test_settings(**{key: 1})
    with pytest.raises(ValidationError, match=key):
        build_test_settings(**{**dict.fromkeys(PRICE_KEYS, 1), key: 0})


def test_env_example_lists_token_price_keys():
    keys = parse_env_keys(ENV_EXAMPLE_PATH.read_text(encoding="utf-8"))
    assert set(PRICE_KEYS) <= keys
