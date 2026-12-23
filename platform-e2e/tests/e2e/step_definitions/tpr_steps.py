"""Steps for serve-trained-recs-locally (area tpr).

Black box. The Parquet export scenarios run the real analytics image as a throwaway container
on the stack network (own warehouse directory, own Kafka consumer groups) and observe the files it
writes the way a reader would. The serving scenarios read Recommend through the gateway and the
trained collection in the stack's Qdrant. The evaluation scenarios run the real platform-recsys image
(recsys_job_flow) and assert on what the job reports and leaves in the registry.
"""

from __future__ import annotations

import re

from playwright.sync_api import expect
from pytest_bdd import given, then, when

from src.api.services.recommendation_service import CONTEXT_HOMEPAGE
from src.constants import PageName, timeouts
from tests.e2e.flows.recsys_job_flow import JobRun, run_recsys_job
from tests.e2e.step_definitions.ssa_steps import ssa_qdrant
from tests.e2e.support.world import World


# ── throwaway the analytics service ──────────────────────────────────────────────
# ── serving ───────────────────────────────────────────────────────────────
def _serving_collection(world: World) -> tuple[str, str]:
    """(model_version, item collection) of the generation the gateway currently serves."""
    data = world.service_factory.recommendation.recommend(context=CONTEXT_HOMEPAGE, limit=5)
    version = data.get("modelVersion", "").split("/")[0]
    assert re.fullmatch(r"als-.+", version), f"no trained generation is serving: {data}"
    return version, f"item_als_vectors__{version}"


def _payload_ids(collection: str) -> dict[str, str]:
    """point id -> payload listing_id of every point in the collection."""
    out: dict[str, str] = {}
    offset = None
    while True:
        body = {"limit": 1000, "with_payload": True, "with_vector": False}
        if offset is not None:
            body["offset"] = offset
        res = ssa_qdrant("POST", f"/collections/{collection}/points/scroll", body)["result"]
        for point in res["points"]:
            out[str(point["id"])] = (point.get("payload") or {}).get("listing_id", "")
        offset = res.get("next_page_offset")
        if offset is None:
            return out


@given("the training job has published a generation from the stack's tracking events")
def trained_generation_serving(world: World) -> None:
    version, collection = _serving_collection(world)
    points = _payload_ids(collection)
    assert points, f"{collection} holds no points"
    world.state.extra["tpr_trained"] = {"version": version, "listing_ids": set(points.values())}


@then('the "Gợi ý cho bạn" row shows cards for listings of that trained generation')
def row_cards_are_trained_listings(world: World) -> None:
    ctx = world.state.extra["tpr_trained"]
    row = world.get_page(PageName.HOME).recommendations  # type: ignore[attr-defined]
    expect(row.heading).to_be_visible(timeout=timeouts.LONG)
    expect(row.cards.first).to_be_visible(timeout=timeouts.LONG)
    hrefs = row.cards.evaluate_all("els => els.map(e => e.getAttribute('href') || '')")
    shown = {h.rsplit("/", 1)[-1] for h in hrefs if "/listing/" in h}
    assert shown, f"the row rendered no listing cards: {hrefs}"
    assert (
        shown <= ctx["listing_ids"]
    ), f"cards outside the trained generation: {shown - ctx['listing_ids']}"
    served = world.service_factory.recommendation.recommend(context=CONTEXT_HOMEPAGE, limit=10)
    assert served.get("modelVersion", "").split("/")[0] == ctx["version"], served


# ── evaluation protocol ───────────────────────────────────────────────────
def _runs(world: World) -> list[JobRun]:
    return world.state.extra["tpr_runs"]


@when("the pipeline evaluates and trains over those interactions")
@when("the pipeline completes a run under the current protocol")
def run_job(world: World) -> None:
    events, runs = world.state.extra["tpr_plan"]
    result = run_recsys_job(events, runs)
    for run in result:
        assert run.exit_code == 0, f"the job signalled failure: {run.summary}\n{run.log}"
    world.state.extra["tpr_runs"] = result
