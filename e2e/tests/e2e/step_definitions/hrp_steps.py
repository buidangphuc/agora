"""Steps for search/hybrid_retrieval.feature and search/hybrid_indexing.feature
(change add-hybrid-retrieval-platform, spec search-retrieval).

Everything the buyer sees goes through the gateway; the model server is the modelserve
router in front of the deterministic TEI fake (`compose/standing.yaml`), and the fake's
request log is where "an embedding was / was not requested" is observed. Vectors and the
`vector_pending` flag are read from the OpenSearch read-model document, the way the tombstone
scenarios read theirs.
"""

from __future__ import annotations

import os
import subprocess
import time
import uuid

import httpx
from pytest_bdd import given, parsers, then, when

from src.constants import PageName
from tests.e2e.flows import srm_events_flow as ev
from tests.e2e.flows.stack_flow import stop_container
from tests.e2e.support import hrp_support as h
from tests.e2e.support import ms_support as ms
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World

LISTING_L = "L"


# The reranker reorders the whole fused top-20, so a reversed order moves our three (the best
# lexical matches) to the END of that window: read a page wide enough to hold it.
def _kw(world: World) -> str:
    return s.ctx(world).keyword


# ── givens: listings ─────────────────────────────────────────────────────
@given("a published listing whose title carries a unique keyword is searchable")
def keyword_listing(world: World) -> None:
    h.create(world, LISTING_L, f"{_kw(world)} fixture")
    h.wait_searchable(world, LISTING_L, _kw(world))


@given("a published listing with a unique keyword is embedded and searchable")
def keyword_listing_embedded(world: World) -> None:
    h.create(world, LISTING_L, f"{_kw(world)} fixture")
    h.wait_searchable(world, LISTING_L, _kw(world))
    h.wait_embedded(world, LISTING_L)


@given(
    "an embedded listing matching a keyword lexically and an embedded listing matching its alias "
    "only semantically"
)
def lexical_and_semantic_only(world: World) -> None:
    stem = h.word()
    h.bag(world)["stem"] = stem
    h.create(world, "lex", f"{_kw(world)} lexical")
    h.create(world, "sem", f"{stem} fixture", description=stem)
    h.wait_searchable(world, "lex", _kw(world))
    h.wait_embedded(world, "lex")
    h.wait_embedded(world, "sem")


@given("the modelserve router is stopped")
def stop_router(world: World) -> None:
    restore = stop_container(ms.router_container())

    def _restart() -> None:
        restore()
        s.eventually(
            lambda: httpx.get(ms.router_url() + "/healthz", timeout=3).status_code == 200,
            "the modelserve router to come back",
            90.0,
            2.0,
        )

    world.add_cleanup(_restart)


# ── whens: searches ──────────────────────────────────────────────────────
@when("the buyer searches for the seeded listing by its title")
def search_seeded_listing(world: World) -> None:
    listing = world.state.listing
    s.eventually(
        lambda: listing.listing_id in h.ids(h.search(listing.title)),
        "the seeded listing to be searchable",
        90.0,
    )
    world.state.search_term = listing.title
    world.navigate_to(PageName.HOME).search_for(listing.title)  # type: ignore[attr-defined]


@when("a buyer searches for that keyword in SEARCH_MODE_HYBRID through the gateway")
def search_keyword_hybrid(world: World) -> None:
    h.bag(world)["resp"] = h.search(_kw(world), mode=h.HYBRID)


@when("a buyer searches for the keyword and the alias in SEARCH_MODE_HYBRID, first page")
def search_keyword_and_alias(world: World) -> None:
    alias = f"{h.bag(world)['stem']}zalias"
    query = f"{_kw(world)} {alias}"
    sem = s.listing(world, "sem").id
    h.bag(world).update(
        query=query,
        alias=alias,
        resp=s.eventually(
            lambda: (r := h.search(query, mode=h.HYBRID)) and sem in h.ids(r) and r,
            "the semantic-only listing in the hybrid hits",
            30.0,
        ),
        lexical=h.search(query, mode=h.LEXICAL),
    )


# ── thens: query side ────────────────────────────────────────────────────
@then("the lexical hit of the keyword listing has a positive score")
def lexical_positive_score(world: World) -> None:
    hit = s.hit_of(h.bag(world)["lexical"], s.listing(world, "lex").id)
    assert hit is not None, "the keyword listing is not among the lexical hits"
    assert float(hit.get("score", 0)) > 0, hit


@then("a semantic search for the alias ranks the semantic-only listing first")
def semantic_ranks_first(world: World) -> None:
    got = h.ids(h.search(h.bag(world)["alias"], mode=h.SEMANTIC))
    sem, lex = s.listing(world, "sem").id, s.listing(world, "lex").id
    assert got[:1] == [sem], f"first semantic hit {got[:1]} is not {sem}"
    assert lex not in got or got.index(lex) > 0


@then("the TEI fake received a rerank request listing both listings")
def rerank_both_seen(world: World) -> None:
    mine = {s.listing(world, label).title for label in ("lex", "sem")}
    s.eventually(
        lambda: [c for c in h.rerank_calls('"texts"') if all(t in c["body"] for t in mine)],
        "a rerank request carrying both listings' titles",
        15.0,
    )


@then("the search answers 200 with the listing among the hits")
def ok_with_listing(world: World) -> None:
    resp = h.bag(world)["resp"]
    assert resp.status_code == 200, f"{resp.status_code}: {resp.text[:300]}"
    assert s.listing(world, LISTING_L).id in h.ids(resp)


@then("the TEI fake received an embedding request for that query")
def embed_seen(world: World) -> None:
    query = h.bag(world)["query"]
    assert h.embed_calls(query), f"the TEI fake never saw an embedding of {query!r}"


@then("both listings are among the hits although a lexical search finds only the first one")
def fused_both(world: World) -> None:
    bag = h.bag(world)
    lex, sem = s.listing(world, "lex").id, s.listing(world, "sem").id
    assert {lex, sem} <= set(h.ids(bag["resp"])), h.ids(bag["resp"])
    assert lex in h.ids(bag["lexical"]) and sem not in h.ids(bag["lexical"])
    bag["query"] = bag["alias"]


# ── indexing: givens / whens ─────────────────────────────────────────────
@given("a published listing whose read-model document is embedded")
def embedded_doc(world: World) -> None:
    h.create(world, LISTING_L, f"{_kw(world)} indexed")
    h.bag(world)["doc"] = h.wait_embedded(world, LISTING_L)


@when("a seller publishes a listing with a unique title through the gateway")
def publish_unique(world: World) -> None:
    h.create(world, LISTING_L, f"{_kw(world)} indexed")


# ── indexing: thens ──────────────────────────────────────────────────────
@then(
    "the read-model document holds a 384 dimension embedding that is the model server's vector of "
    "its text"
)
def doc_embedded(world: World) -> None:
    doc = h.wait_embedded(world, LISTING_L)
    text = f"{doc['title']} {doc.get('description', '')}".strip()
    expected = ms.fake_vectors([text])[0]
    got = doc["embedding"]
    assert len(got) == ms.EMBED_DIM
    assert max(abs(a - b) for a, b in zip(got, expected, strict=True)) < 1e-4
    h.bag(world)["doc"] = doc


@then("the document is not marked vector_pending")
def not_pending(world: World) -> None:
    assert not h.bag(world)["doc"].get("vector_pending")


# ── replay onto a new index (destructive: a second indexer, a full topic read) ──
def _docker(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["docker", *args], capture_output=True, text=True, timeout=90, check=True)


@when("a second indexer with a new consumer group replays listing.events onto a new index")
def replay(world: World) -> None:
    tag = uuid.uuid4().hex[:8]
    index, name = f"hrp-replay-{tag}", f"hrp-replay-{tag}"
    h.bag(world)["replay_index"] = index
    network = os.getenv("STACK_NETWORK", "agora_default")
    image = os.getenv("TS_IMAGE", "agora-search:local")
    env = {
        "ENV": "local",
        "GRPC_PORT": "50052",
        "KAFKA_BROKERS": os.getenv("HRP_KAFKA_INTERNAL", "redpanda:9092"),
        "KAFKA_CONSUMER_GROUP": f"hrp-replay-{tag}",
        "OPENSEARCH_URL": os.getenv("HRP_OPENSEARCH_INTERNAL", "http://opensearch:9200"),
        "DATABASE_URL": pe.container_env(
            os.getenv("SEARCH_INDEXER_CONTAINER", "agora-search-indexer-1")
        )["DATABASE_URL"],
        "OPENSEARCH_INDEX": index,
        "MODEL_SERVER_URL": "http://modelserve:8100",
        "UPSTREAM_AI_ADDR": os.getenv("HRP_AI_INTERNAL", "ai:50060"),
    }
    args = ["run", "-d", "--name", name, "--network", network, "--entrypoint", "/indexer"]
    for key, value in env.items():
        args += ["-e", f"{key}={value}"]
    _docker(*args, image)

    def _cleanup() -> None:
        subprocess.run(["docker", "rm", "-f", name], capture_output=True, timeout=60, check=False)
        httpx.delete(f"{ev.opensearch_url()}/{index}", timeout=30.0)

    world.add_cleanup(_cleanup)


REPLAY_STALL_S = 120.0  # no new document in the replay index for this long = the replay is stuck
REPLAY_CAP_S = 3600.0


def _wait_for_replay(index: str, check, what: str):  # noqa: ANN001, ANN202
    """Poll `check` while the replay makes progress.

    A replay re-reads the WHOLE listing.events topic, so its duration is the topic's size (a shared
    e2e stack holds tens of thousands of events; the listing under test is among the newest), not a
    constant. The bound is therefore on progress, not on wall time: fail when the replay index
    stops growing for REPLAY_STALL_S (or after REPLAY_CAP_S overall).
    """
    started = time.monotonic()
    best, moved_at = -1, started
    while True:
        value = check()
        if value:
            return value
        try:
            count = int(
                httpx.get(f"{ev.opensearch_url()}/{index}/_count", timeout=15.0).json()["count"]
            )
        except (httpx.HTTPError, KeyError, ValueError):
            count = best
        now = time.monotonic()
        if count > best:
            best, moved_at = count, now
        if now - moved_at > REPLAY_STALL_S or now - started > REPLAY_CAP_S:
            raise AssertionError(
                f"{what}: replay stalled at {best} documents after {now - started:.0f}s"
            )
        time.sleep(3.0)


@then("the new index holds that listing with its text and a 384 dimension embedding")
def replayed(world: World) -> None:
    lid = s.listing(world, LISTING_L).id
    index = h.bag(world)["replay_index"]

    def _doc():
        resp = httpx.get(f"{ev.opensearch_url()}/{index}/_doc/{lid}", timeout=15.0)
        if resp.status_code != 200 or not resp.json().get("found"):
            return None
        src = resp.json()["_source"]
        return src if len(src.get("embedding") or []) == ms.EMBED_DIM else None

    doc = _wait_for_replay(index, _doc, f"listing {lid} replayed with an embedding into {index}")
    assert doc["title"] == s.listing(world, LISTING_L).title
    assert not doc.get("vector_pending")


_ = (parsers, time)  # keep the imports pytest-bdd step modules conventionally carry
