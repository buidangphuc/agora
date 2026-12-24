import asyncio
from contextlib import asynccontextmanager
from types import SimpleNamespace
from typing import Any

import fakeredis.aioredis as fake_aioredis
import pytest
from fastapi import FastAPI

from app.bootstrap import (
    application as application_module,
    resources as resources_module,
)
from app.bootstrap.application import _build_lifespan, create_app
from app.bootstrap.resources import ApplicationResources
from app.bootstrap.services import (
    default_completion_guards_factory,
    default_completion_handler_factory,
)
from app.core.config import Settings
from app.core.health import HealthService
from app.core.middleware import InFlightTracker
from app.modules.ai.llm.langfuse import LLMTraceContext
from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.ai_assistant.grounding import GroundedCards
from app.modules.business.ai_assistant.guard import AnswerGuard, FeatureGuard
from app.modules.business.ai_assistant.schemas import (
    ProductCard,
    ShoppingAssistantRequest,
)

LANGFUSE_KEYS = {
    "LANGFUSE_PUBLIC_KEY": "pk",
    "LANGFUSE_SECRET_KEY": "sk",  # pragma: allowlist secret
    "LANGFUSE_USER_ID_HMAC_KEY": "hk",  # pragma: allowlist secret
}


class _Tracker:
    def __init__(self, events: list[str], *, fail: bool = False) -> None:
        self.events = events
        self.fail = fail

    def export_trace(self, context: LLMTraceContext) -> None:
        self.events.append(f"export {context.metadata['guard_verdict']}")

    def flush(self) -> None:
        self.events.append("flush")
        if self.fail:
            raise ConnectionError("langfuse is down")


class _Grounding:
    async def ground(self, query: str, **kwargs: Any) -> GroundedCards:
        return GroundedCards(
            cards=[ProductCard(listing_id="l-1", title="Áo A", price=1000)]
        )


class _HeldJudge:
    def __init__(self) -> None:
        self.release = asyncio.Event()

    async def ainvoke(self, messages: Any, **kwargs: Any) -> Any:
        await self.release.wait()
        return SimpleNamespace(content='{"verdict": "pass", "critique": ""}')


def _resources(tracker: _Tracker, judge: Any) -> ApplicationResources:
    guard = AnswerGuard(
        judge, config={"general": FeatureGuard("flag")}, timeout_seconds=5
    )
    resources = ApplicationResources()
    resources.ai_assistant = build_ai_assistant_services(
        grounding=_Grounding(),  # type: ignore[arg-type]
        tracker=tracker,
        guard=guard,
    )
    return resources


def _bare_app() -> FastAPI:
    app = FastAPI()
    app.state.resources = ApplicationResources()
    app.state.in_flight_tracker = InFlightTracker()
    app.state.health_service = HealthService(check_external_dependencies=False)
    return app


def _lifespan(
    monkeypatch: pytest.MonkeyPatch,
    settings: Settings,
    resources: ApplicationResources,
    events: list[str],
    *,
    init_resources: bool = True,
):
    @asynccontextmanager
    async def _runtime(settings, **_kwargs):
        yield resources
        events.append("runtime closed")

    @asynccontextmanager
    async def _grpc(resources, settings, *, services_factory):
        yield 0
        events.append("grpc stopped")

    monkeypatch.setattr(application_module, "open_runtime", _runtime)
    monkeypatch.setattr(application_module, "serve_grpc", _grpc)
    return _build_lifespan(
        settings,
        init_resources=init_resources,
        addons=(),
        completion_handler_factory=default_completion_handler_factory,
        completion_guards_factory=default_completion_guards_factory,
    )


async def test_shutdown_sends_deferred_and_buffered_traces(
    monkeypatch: pytest.MonkeyPatch,
    test_settings: Settings,
):
    events: list[str] = []
    judge = _HeldJudge()
    resources = _resources(_Tracker(events), judge)
    settings = test_settings.model_copy(update=LANGFUSE_KEYS)

    async with _lifespan(monkeypatch, settings, resources, events)(_bare_app()):
        await resources.ai_assistant.shopping.answer(
            ShoppingAssistantRequest(message="tư vấn áo")
        )
        assert events == []
        asyncio.get_running_loop().call_later(0.05, judge.release.set)

    assert events == ["grpc stopped", "export pass", "flush", "runtime closed"]


@pytest.mark.parametrize(
    ("keys", "init_resources"), [(LANGFUSE_KEYS, False), ({}, True)]
)
async def test_shutdown_skips_the_flush_without_langfuse_or_resources(
    monkeypatch: pytest.MonkeyPatch,
    test_settings: Settings,
    keys: dict[str, str],
    init_resources: bool,
):
    events: list[str] = []
    resources = _resources(_Tracker(events), _HeldJudge())
    settings = test_settings.model_copy(update=keys)

    async with _lifespan(
        monkeypatch, settings, resources, events, init_resources=init_resources
    )(_bare_app()):
        pass

    assert "flush" not in events


async def test_shutdown_survives_a_failing_flush(
    monkeypatch: pytest.MonkeyPatch,
    test_settings: Settings,
):
    events: list[str] = []
    resources = _resources(_Tracker(events, fail=True), _HeldJudge())
    settings = test_settings.model_copy(update=LANGFUSE_KEYS)

    async with _lifespan(monkeypatch, settings, resources, events)(_bare_app()):
        pass

    assert events == ["grpc stopped", "flush", "runtime closed"]


async def test_a_stuck_deferred_export_does_not_block_the_flush(
    test_settings: Settings,
):
    events: list[str] = []
    resources = _resources(_Tracker(events), _HeldJudge())
    shopping = resources.ai_assistant.shopping
    await shopping.answer(ShoppingAssistantRequest(message="tư vấn áo"))

    await shopping.flush_traces(timeout_seconds=0.01)

    assert events == ["flush"]


class _TrackedRedis(fake_aioredis.FakeRedis):
    closed = False

    async def aclose(self, *args, **kwargs) -> None:
        self.closed = True
        await super().aclose(*args, **kwargs)


async def test_app_lifespan_owns_the_redis_resource(
    monkeypatch: pytest.MonkeyPatch,
    test_settings: Settings,
):
    redis = _TrackedRedis(decode_responses=True)
    monkeypatch.setattr(resources_module, "build_redis_client", lambda s: redis)
    app = create_app(settings=test_settings, init_resources=True)

    assert app.state.resources.redis is None

    async with app.router.lifespan_context(app):
        assert app.state.resources.redis is redis
        assert redis.closed is False

    assert redis.closed is True
    assert app.state.resources.redis is None


async def test_redis_opens_even_when_init_resources_is_false(
    monkeypatch: pytest.MonkeyPatch,
    test_settings: Settings,
):
    redis = _TrackedRedis(decode_responses=True)
    monkeypatch.setattr(resources_module, "build_redis_client", lambda s: redis)
    app = create_app(settings=test_settings, init_resources=False)

    async with app.router.lifespan_context(app):
        assert app.state.resources.redis is redis
        assert app.state.resources.recommendation is not None

    assert redis.closed is True


def test_resource_lifecycle_uses_named_open_steps():
    for name in ("_open_redis", "build_health_service"):
        assert callable(getattr(resources_module, name))


async def test_opener_registers_the_redis_readiness_check_with_the_timeout(
    test_settings: Settings,
):
    settings = test_settings.model_copy(update={"HEALTH_CHECK_TIMEOUT_SECONDS": 0.75})

    async with resources_module.open_application_resources(
        settings, init_resources=True
    ) as resources:
        service = resources_module.build_health_service(resources, init_resources=True)

        assert [name for name, _ in service.checks] == ["redis"]
        assert service.check_timeout_seconds == 0.75
