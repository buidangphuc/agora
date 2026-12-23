from fastapi import APIRouter, Request, status
from fastapi.responses import JSONResponse, PlainTextResponse

from app.bootstrap.state import get_health_service
from app.core import grpc_metrics
from app.modules.business.ai_assistant import metrics as assistant_metrics
from app.modules.business.chat import metrics as chat_metrics

router = APIRouter(tags=["health"])


async def _liveness() -> dict[str, str]:
    return {"status": "ok"}


async def _readiness(request: Request) -> JSONResponse | dict[str, object]:
    result = await get_health_service(request.app).readiness()
    payload = {
        "status": result.status,
        "dependencies": result.dependencies,
    }
    if result.status != "ok":
        return JSONResponse(
            status_code=status.HTTP_503_SERVICE_UNAVAILABLE, content=payload
        )
    return payload


async def _metrics() -> PlainTextResponse:
    return PlainTextResponse(
        grpc_metrics.render() + assistant_metrics.render() + chat_metrics.render(),
        media_type="text/plain; version=0.0.4",
    )


router.add_api_route("/healthz", _liveness, methods=["GET"], name="liveness")
router.add_api_route(
    "/readyz", _readiness, methods=["GET"], name="readiness", response_model=None
)
router.add_api_route(
    "/metrics", _metrics, methods=["GET"], name="metrics", include_in_schema=False
)
