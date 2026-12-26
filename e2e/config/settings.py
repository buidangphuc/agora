"""Environment + runtime configuration.

Single source of truth for config (mirrors bds `environments.ts` but collapsed
into one module — no vestigial second config file). Loads the default `.env`
first, then the env-specific `env/.env.<ENV>` on top, then reads everything into
a typed `Settings` object.
"""

from __future__ import annotations

import os
import re
from functools import lru_cache
from pathlib import Path

from dotenv import load_dotenv
from pydantic import Field
from pydantic_settings import BaseSettings, SettingsConfigDict

ROOT_DIR = Path(__file__).resolve().parent.parent
ENV_DIR = ROOT_DIR / "env"

_UNITS = {"ns": 1e-9, "us": 1e-6, "µs": 1e-6, "ms": 1e-3, "s": 1.0, "m": 60.0, "h": 3600.0}


def load_environment() -> str:
    """Load dotenv files and return the active env name.

    Order (later wins): `.env` (defaults) -> `env/.env.<ENV>`.
    `ENV` may be provided by the shell or by the default `.env` file.
    """
    load_dotenv(ROOT_DIR / ".env", override=False)
    env = os.getenv("ENV", "local").strip()
    specific = ENV_DIR / f".env.{env}"
    if specific.exists():
        load_dotenv(specific, override=False)
    return env


class Settings(BaseSettings):
    """Typed runtime settings resolved from environment variables."""

    model_config = SettingsConfigDict(extra="ignore", case_sensitive=False)

    env: str = Field(default="local")
    base_url: str = Field(default="http://localhost:3000")
    seller_base_url: str = Field(default="http://localhost:3001")
    admin_base_url: str = Field(default="http://localhost:3002")
    gateway_url: str = Field(default="http://localhost:8080")
    headless: bool = Field(default=True)
    debug: bool = Field(default=False)
    device: str | None = Field(default=None)  # e.g. "iPhone 12", "Pixel 7"
    seed_password: str = Field(default="pass123")

    # Analytics tracking (emit-tracking-events): where the gateway produces
    # TrackingEvent envelopes so the e2e can consume + assert them.
    kafka_brokers: str = Field(default="localhost:9092")
    kafka_analytics_topic: str = Field(default="analytics.events")
    # Order domain facts (ADR-0013): the order service's outbox relayer produces
    # OrderPaidEvent envelopes here.
    kafka_order_topic: str = Field(default="order.events")
    # Feature flags (wire-openfeature): Flipt REST/HTTP endpoint used to toggle
    # `checkout-enabled` per scenario (the JS provider uses :8080, not gRPC :9000).
    flipt_url: str = Field(default="http://localhost:8083")

    # Fault injection (discovery.search-states): compose container_name of the search service,
    # stopped for the "Backend failure" scenario and restarted in teardown.
    # Fault injection (session-revocation): compose container_name of the gateway service,
    # restarted for the "revocation survives a gateway restart" scenario.
    gateway_container: str = Field(default="agora-gateway-1")
    # Fault injection (notification-delivery-hardening): compose container_name of
    # the notification service, restarted for the "price drop after a restart" scenario.
    notification_container: str = Field(default="agora-notification-1")
    stack_network: str = Field(default="agora_default")

    # Windows the environment runs with, in seconds. Each is read from the variable that sets it on
    # the service, as a Go duration (`20s`, `48h`), so a runner passes on what it deployed.
    return_window_s: float = Field(default=20.0)
    referral_sweep_s: float = Field(default=60.0)
    payout_hold_s: float = Field(default=20.0)
    account_deletion_window_s: float = Field(default=48 * 3600.0)
    account_erasure_sweep_s: float = Field(default=3600.0)
    # The longest window a scenario waits out; a longer one fails at once, naming the variable.
    max_wait_s: float = Field(default=180.0)

    # A trained recommendation model is served, so an unavailable Recommend or a missing row is a failure.
    recommendations_trained: bool = Field(default=False)

    # Timeouts (ms) — keep close to Playwright defaults; do not hardcode long sleeps.
    action_timeout_ms: int = Field(default=10_000)
    navigation_timeout_ms: int = Field(default=30_000)
    expect_timeout_ms: int = Field(default=10_000)


@lru_cache(maxsize=1)
def get_settings() -> Settings:
    """Load env files once and build the cached Settings singleton."""
    load_environment()
    return Settings(
        env=os.getenv("ENV", "local"),
        base_url=os.getenv("BASE_URL", "http://localhost:3000"),
        seller_base_url=os.getenv("SELLER_BASE_URL", "http://localhost:3001"),
        admin_base_url=os.getenv("ADMIN_BASE_URL", "http://localhost:3002"),
        gateway_url=os.getenv("GATEWAY_URL", "http://localhost:8080"),
        headless=_as_bool(os.getenv("HEADLESS"), default=True),
        debug=_as_bool(os.getenv("DEBUG"), default=False),
        device=os.getenv("DEVICE") or None,
        seed_password=os.getenv("SEED_PASSWORD", "pass123"),
        kafka_brokers=os.getenv("KAFKA_BROKERS", "localhost:9092"),
        kafka_analytics_topic=os.getenv("KAFKA_ANALYTICS_TOPIC", "analytics.events"),
        kafka_order_topic=os.getenv("KAFKA_ORDER_TOPIC", "order.events"),
        flipt_url=os.getenv("FLIPT_URL", "http://localhost:8083"),
        gateway_container=os.getenv("GATEWAY_CONTAINER", "agora-gateway-1"),
        notification_container=os.getenv("NOTIFICATION_CONTAINER", "agora-notification-1"),
        stack_network=os.getenv("STACK_NETWORK", "agora_default"),
        return_window_s=_go_duration_s("RETURN_WINDOW", "20s"),
        referral_sweep_s=_go_duration_s("REFERRAL_RELEASE_SWEEP_INTERVAL", "1m"),
        payout_hold_s=_go_duration_s("PAYOUT_HOLD_WINDOW", "20s"),
        account_deletion_window_s=_go_duration_s("ACCOUNT_DELETION_CANCEL_WINDOW", "48h"),
        account_erasure_sweep_s=_go_duration_s("ACCOUNT_ERASURE_SWEEP_INTERVAL", "1h"),
        recommendations_trained=_as_bool(os.getenv("RECOMMENDATIONS_TRAINED"), default=False),
        max_wait_s=float(os.getenv("PLP_MAX_WAIT_S", "180")),
    )


def _go_duration_s(name: str, default: str) -> float:
    """Seconds of a Go duration such as `20s` or `1m30s`."""
    text = (os.getenv(name) or default).strip()
    parts = re.findall(r"(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)", text)
    if not parts or "".join(n + u for n, u in parts) != text:
        raise ValueError(f"{name}={text!r} is not a Go duration")
    return sum(float(n) * _UNITS[u] for n, u in parts)


def _as_bool(value: str | None, *, default: bool) -> bool:
    if value is None:
        return default
    return value.strip().lower() in {"1", "true", "yes", "on"}
