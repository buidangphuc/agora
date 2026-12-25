"""Tag routes: scopes on every route, ai bodies."""

import base64

import pytest

from app.bootstrap.application import create_app
from tests.factories import api_client_for, api_key_entry, build_test_settings

ADMIN = {"Authorization": "Bearer admin-token"}
SERVICE = {"Authorization": "Bearer service-token"}
BASE = "/api/v1/ai"

_EXPLORE = {
    "batch_listings": [
        {"listing_id": "a", "title": "Sạc GaN công suất 77W"},
        {"listing_id": "b", "title": "Củ sạc laptop 77W"},
    ],
    "min_frequency": 2,
    "min_confidence": 0.8,
}
_CLASSIFY = {"title": "Tai nghe Bluetooth 5.3 chống ồn chủ động, sạc nhanh 65W"}
_SKU = {
    "spu_title": "Điện thoại Titan",
    "variants": [{"variant_id": "v1", "name": "Xanh Titan / 512GB"}],
}

# (method, path, json, required scope)
ROUTES = [
    ("POST", "/tags/classify", _CLASSIFY, "ai.classify"),
    ("POST", "/tags/classify-sku-hierarchy", _SKU, "ai.classify"),
    ("GET", "/tags", None, "ai.classify"),
    ("POST", "/tags/explore", _EXPLORE, "admin"),
    ("POST", "/tags/promote", {"tag_slugs": ["bluetooth-5-3"]}, "admin"),
]


def _app():
    return create_app(
        settings=build_test_settings(
            AUTH_API_KEYS=", ".join(
                (
                    api_key_entry("admin", "admin-token", "admin", "ai.classify"),
                    api_key_entry("svc", "service-token", "ai.classify"),
                )
            )
        ),
        init_resources=False,
    )


@pytest.mark.parametrize(("method", "path", "body", "scope"), ROUTES)
async def test_missing_token_is_401(method, path, body, scope):
    async with api_client_for(_app()) as client:
        response = await client.request(method, BASE + path, json=body)

    assert response.status_code == 401


@pytest.mark.parametrize(("method", "path", "body", "scope"), ROUTES)
async def test_service_key_gets_only_the_read_routes(method, path, body, scope):
    async with api_client_for(_app()) as client:
        response = await client.request(method, BASE + path, json=body, headers=SERVICE)

    assert response.status_code == (403 if scope == "admin" else 200)


@pytest.mark.parametrize(("method", "path", "body", "scope"), ROUTES)
async def test_admin_key_gets_all_routes(method, path, body, scope):
    async with api_client_for(_app()) as client:
        response = await client.request(method, BASE + path, json=body, headers=ADMIN)

    assert response.status_code == 200


async def test_classify_returns_expected_slugs():
    async with api_client_for(_app()) as client:
        response = await client.post(
            f"{BASE}/tags/classify", json=_CLASSIFY, headers=SERVICE
        )

    slugs = {t["slug"] for t in response.json()["canonical_tags"]}
    assert {"bluetooth-5-3", "chong-on-chu-dong-anc", "sac-nhanh-65w-gan"} <= slugs


async def test_list_filters_by_query():
    async with api_client_for(_app()) as client:
        response = await client.get(
            f"{BASE}/tags", params={"facet_group": "connectivity"}, headers=SERVICE
        )

    tags = response.json()["tags"]
    assert tags
    assert {t["facet_group"] for t in tags} == {"connectivity"}


async def test_explore_then_promote_then_list():
    async with api_client_for(_app()) as client:
        explored = await client.post(
            f"{BASE}/tags/explore", json=_EXPLORE, headers=ADMIN
        )
        promoted = await client.post(
            f"{BASE}/tags/promote",
            json={"tag_slugs": ["cong-suat-77w"], "add_synonyms": ["77 w"]},
            headers=ADMIN,
        )
        listed = await client.get(
            f"{BASE}/tags", params={"status": "promoted"}, headers=SERVICE
        )

    assert explored.json()["new_candidate_count"] == 1
    assert promoted.json()["total_promoted"] == 1
    assert [
        (tag["slug"], tag["is_canonical"]) for tag in promoted.json()["promoted_tags"]
    ] == [("cong-suat-77w", True)]
    by_slug = {t["slug"]: t for t in listed.json()["tags"]}
    assert "77 w" in by_slug["cong-suat-77w"]["synonyms"]


async def test_promote_refuses_an_unknown_slug():
    async with api_client_for(_app()) as client:
        refused = await client.post(
            f"{BASE}/tags/promote",
            json={"tag_slugs": ["bluetoth-5-3"]},
            headers=ADMIN,
        )
        listed = await client.get(f"{BASE}/tags", headers=ADMIN)

    assert refused.status_code == 422
    assert refused.json()["error"]["code"] == "unknown_tag"
    assert "bluetoth-5-3" not in {t["slug"] for t in listed.json()["tags"]}


def _segment(claims: str) -> str:
    return base64.urlsafe_b64encode(claims.encode()).decode().rstrip("=")


async def test_session_jwt_is_refused_and_leaves_the_taxonomy_unchanged():
    session = {
        "Authorization": f"Bearer {_segment('{"alg":"RS256"}')}.{_segment('{"sub":"buyer-1"}')}.c2lnbmF0dXJl"
    }
    async with api_client_for(_app()) as client:
        await client.post(f"{BASE}/tags/explore", json=_EXPLORE, headers=ADMIN)
        before = await client.get(f"{BASE}/tags", headers=ADMIN)
        read = await client.get(f"{BASE}/tags", headers=session)
        promote = await client.post(
            f"{BASE}/tags/promote",
            json={"tag_slugs": ["cong-suat-77w"]},
            headers=session,
        )
        after = await client.get(f"{BASE}/tags", headers=ADMIN)

    assert (read.status_code, promote.status_code) == (401, 401)
    assert after.json()["tags"] == before.json()["tags"]


@pytest.mark.parametrize("group", ["color", "size"])
async def test_a_colour_or_size_tag_cannot_be_promoted(group):
    async with api_client_for(_app()) as client:
        before = await client.get(f"{BASE}/tags", headers=ADMIN)
        response = await client.post(
            f"{BASE}/tags/promote",
            json={"tag_slugs": ["bluetooth-5-3"], "target_facet_group": group},
            headers=ADMIN,
        )
        after = await client.get(f"{BASE}/tags", headers=ADMIN)

    assert response.status_code == 422
    assert after.json()["tags"] == before.json()["tags"]
