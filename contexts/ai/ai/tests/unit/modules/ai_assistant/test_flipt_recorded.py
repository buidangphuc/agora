import json
from pathlib import Path

import httpx
import pytest
import yaml

from app.modules.business.ai_assistant.arms import ArmAssigner
from app.modules.business.recommendation.adapters.flipt import FliptExperimentAssigner

ROOT = Path(__file__).resolve().parents[7]
FIXTURE = json.loads(
    (
        Path(__file__).resolve().parents[3]
        / "fixtures"
        / "flipt_evaluation_1_54_0.json"
    ).read_text()
)
EXCHANGES = FIXTURE["exchanges"]


def _replay(name: str) -> tuple[httpx.AsyncClient, list[dict]]:
    response = EXCHANGES[name]["response"]
    sent: list[dict] = []

    def respond(request: httpx.Request) -> httpx.Response:
        assert request.url.path == "/evaluate/v1/variant"
        sent.append(json.loads(request.content))
        return httpx.Response(response["status"], json=response["body"])

    client = httpx.AsyncClient(
        transport=httpx.MockTransport(respond), base_url="http://flipt:8080"
    )
    return client, sent


async def _assign(name: str):
    client, sent = _replay(name)
    flag = EXCHANGES[name]["request"]["flagKey"]
    assigner = ArmAssigner(client, flag=flag, hmac_key="k", timeout_s=0.5)
    result = await assigner.assign("buyer-7")
    await client.aclose()
    return result, sent


def test_the_recording_is_of_the_flipt_that_the_stack_runs():
    services = yaml.safe_load((ROOT / "infra/compose/infra.yaml").read_text())
    assert (
        services["services"]["flipt"]["image"].partition("@")[0]
        == FIXTURE["flipt_image"]
    )


async def test_recorded_flipt_evaluation_response_is_parsed():
    result, sent = await _assign("treatment_with_model_target")

    assert (result.arm, result.status) == ("treatment", "assigned")
    assert result.overrides == {"model_target": "openai:fake-b"}
    recorded = EXCHANGES["treatment_with_model_target"]["request"]
    assert {**sent[0], "entityId": ""} == {**recorded, "entityId": ""}
    assert len(sent[0]["entityId"]) == len(recorded["entityId"])


@pytest.mark.parametrize(
    ("name", "arm", "status"),
    [
        ("control_without_attachment", "control", "assigned"),
        ("disabled_flag", "control", "none"),
        ("missing_flag", "control", "none"),
    ],
)
async def test_recorded_answers_without_an_attachment_override_nothing(
    name, arm, status
):
    result, _ = await _assign(name)

    assert (result.arm, result.status, result.overrides) == (arm, status, {})


@pytest.mark.parametrize(
    ("name", "variant", "status"),
    [
        ("control_without_attachment", "control", "assigned"),
        ("disabled_flag", None, "none"),
        ("missing_flag", None, "none"),
    ],
)
async def test_recorded_answers_leave_the_default_ranker(name, variant, status):
    client, _ = _replay(name)
    assigner = FliptExperimentAssigner(client, salt="s", timeout_s=0.5)
    got = await assigner.assign("recs-home-feed-ranker", "buyer-7")
    await client.aclose()

    assert (got.variant, got.ranking_model, got.status) == (variant, None, status)
