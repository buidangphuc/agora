"""Steps for search/hybrid_retrieval.feature (change add-hybrid-retrieval-platform, spec search-retrieval).

Everything the buyer sees goes through the gateway; the model server is the modelserve
router in front of the deterministic TEI fake (`compose/standing.yaml`), and the fake's
request log is where "an embedding was / was not requested" is observed.
"""

from __future__ import annotations

from pytest_bdd import given, then, when

from tests.e2e.support import hrp_support as h
from tests.e2e.support import srm_support as s
from tests.e2e.support.world import World


def _kw(world: World) -> str:
    return s.ctx(world).keyword


# ── givens: listings ─────────────────────────────────────────────────────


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


# ── whens: searches ──────────────────────────────────────────────────────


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
