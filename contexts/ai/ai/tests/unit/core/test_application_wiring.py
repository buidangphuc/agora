from fastapi import Request

from app.bootstrap import application as application_module
from app.bootstrap.application import create_app
from app.bootstrap.resources import ApplicationResources
from app.bootstrap.state import get_app_resources
from app.core.config import Settings
from tests.factories import api_client_for


async def test_completion_routes_are_not_served(test_settings: Settings):
    app = create_app(settings=test_settings, init_resources=False)

    async with api_client_for(app) as client:
        for path in ("/api/v1/completions", "/api/v1/completions/stream"):
            response = await client.post(
                path,
                headers={"Authorization": "Bearer test-token"},
                json={"messages": [{"role": "user", "content": "hello"}]},
            )

            assert response.status_code == 404


def test_auth_endpoint_is_not_registered(test_settings: Settings):
    app = create_app(settings=test_settings, init_resources=False)

    paths = {getattr(route, "path", "") for route in app.routes}
    assert "/api/v1/auth/me" not in paths


def test_app_wiring_bootstraps_basic_runtime_only(test_settings: Settings):
    app = create_app(settings=test_settings, init_resources=False)

    resources = app.state.resources
    assert resources.redis is None
    assert resources.principal_rate_limiter is None
    assert app.state.health_service is not None


async def test_a_route_reads_the_services_composed_in_lifespan(
    test_settings: Settings,
):
    app = create_app(settings=test_settings, init_resources=False)
    seen: list[ApplicationResources] = []

    @app.get("/test/resources")
    async def resources_route(request: Request) -> None:
        seen.append(get_app_resources(request.app))

    async with api_client_for(app) as client:
        response = await client.get("/test/resources")

        assert response.status_code == 200
        assert seen == [app.state.resources]
        assert seen[0].ai_assistant.shopping is not None


def test_create_app_delegates_middleware_installation(
    monkeypatch,
    test_settings: Settings,
):
    calls = []

    def install_core_middlewares(app, settings):
        calls.append((app, settings))

    monkeypatch.setattr(
        application_module,
        "install_core_middlewares",
        install_core_middlewares,
    )

    app = create_app(settings=test_settings, init_resources=False)

    assert calls == [(app, test_settings)]
