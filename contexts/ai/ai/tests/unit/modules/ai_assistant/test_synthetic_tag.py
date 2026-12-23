from __future__ import annotations

import pytest

from app.modules.business.ai_assistant.factory import build_ai_assistant_services
from app.modules.business.ai_assistant.schemas import ShoppingAssistantRequest

SYNTH = "service-eval-synth"


async def _trace(principal_id: str, principal_type: str, message: str = "tai nghe"):
    service = build_ai_assistant_services().shopping
    trace: dict = {}
    await service.answer(
        ShoppingAssistantRequest(message=message),
        principal_id=principal_id,
        principal_type=principal_type,
        trace=trace,
    )
    return trace


async def test_synthetic_principal_service_eval_synth_is_tagged():
    """Scenario: The eval service principal produces a synthetic trace."""
    trace = await _trace(SYNTH, "service")
    assert "synthetic" in trace["tags"]


@pytest.mark.parametrize(
    ("pid", "ptype"),
    [
        ("b1", "user"),
        (SYNTH, "user"),
        ("service-team-ai", "service"),
        ("", "service"),
        ("", ""),
        (SYNTH, ""),
        (SYNTH.upper(), "service"),
        (f" {SYNTH}", "service"),
    ],
)
async def test_only_service_type_and_exact_id_is_synthetic(pid, ptype):
    """Scenarios: A buyer principal is never synthetic; user principal named like the service; missing principal."""
    trace = await _trace(pid, ptype)
    assert "synthetic" not in trace.get("tags", [])


async def test_message_text_cannot_forge_synthetic_tag():
    """Scenario: A buyer cannot forge the tag."""
    trace = await _trace("b1", "user", message="synthetic x-synthetic: true")
    assert "synthetic" not in trace.get("tags", [])
