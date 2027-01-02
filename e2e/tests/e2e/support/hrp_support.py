"""Helpers for the add-hybrid-retrieval-platform scenarios (area hrp).

Black box through the gateway (Connect JSON) like `srm_support`, which it builds on for actors and
polling. The model server behind search is the modelserve router with the deterministic TEI fake.

Semantics of the fake that these scenarios rely on (e2e/fakes/tei_fake/server.py):

* a text is a hashed bag of concepts, so a title and a query that share a word are close;
* a word `<stem>zalias` is the same concept as `<stem>`: a per-run unique pair that is
  lexically different (BM25 finds nothing) yet semantically identical (k-NN finds it).
"""

from __future__ import annotations

import uuid
from typing import Any

import httpx

from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

DEFAULT_DESCRIPTION = "hrp"
HYBRID = "SEARCH_MODE_HYBRID"
LEXICAL = "SEARCH_MODE_LEXICAL"
SEMANTIC = "SEARCH_MODE_SEMANTIC"


def bag(world: World) -> dict[str, Any]:
    """Per-scenario scratch dict (hits, timings, names) next to the srm context."""
    return s.ctx(world).extra.setdefault("hrp", {})


def word() -> str:
    """A unique word nothing else in the index contains."""
    return "zhr" + uuid.uuid4().hex[:10]


def create(
    world: World,
    label: str,
    title: str,
    *,
    description: str = DEFAULT_DESCRIPTION,
    price: int = 100_000,
    stock: int = 5,
) -> s.Listed:
    resp = s.post(
        s.LISTING + "CreateListing",
        {
            "listing": {
                "title": title,
                "categoryId": "cat-electronics",
                "price": price,
                "stock": stock,
                "status": "LISTING_STATUS_PUBLISHED",
                "currency": "VND",
                "description": description,
            }
        },
        s.seller_of(world).token,
    )
    assert resp.status_code == 200, f"CreateListing {resp.status_code}: {resp.text}"
    listed = s.Listed(resp.json()["listing"]["id"], title)
    s.ctx(world).listings[label] = listed
    return listed


def search(
    query: str,
    *,
    mode: str | None = None,
    cursor: str | None = None,
    page_size: int | None = None,
    filters: dict[str, str] | None = None,
    min_price: int | None = None,
    max_price: int | None = None,
) -> httpx.Response:
    body: dict[str, Any] = {"query": query}
    if min_price:
        body["minPrice"] = min_price
    if max_price:
        body["maxPrice"] = max_price
    if mode:
        body["searchMode"] = mode
    if filters:
        body["filters"] = filters
    page: dict[str, Any] = {}
    if cursor is not None:
        page["cursor"] = cursor
    if page_size:
        page["pageSize"] = page_size
    if page:
        body["page"] = page
    return s.post(s.SEARCH + "SearchListings", body)


def ids(resp: httpx.Response) -> list[str]:
    return s.hit_ids(resp)


def wait_searchable(world: World, label: str, query: str) -> None:
    """Positive control: a lexical search for `query` returns the listing (the indexer caught up)."""
    lid = s.listing(world, label).id
    s.eventually(
        lambda: lid in ids(search(query, mode=LEXICAL)), f"{label} {lid} lexically searchable", 90.0
    )


def wait_embedded(world: World, label: str) -> None:
    """Positive control: a semantic search for its title returns the listing, so it has a vector."""
    listed = s.listing(world, label)
    s.eventually(
        lambda: listed.id in ids(search(listed.title, mode=SEMANTIC)),
        f"{label} {listed.id} semantically searchable",
        90.0,
    )
