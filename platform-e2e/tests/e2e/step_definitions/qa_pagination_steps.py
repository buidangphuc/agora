"""Steps for engagement/qa_pagination.feature (change engagement-side-integrity).

Black box through the gateway; the shared givens come from content_erasure_steps.
"""

from __future__ import annotations

from pytest_bdd import given, parsers, then, when

from tests.e2e.support import oic_order_support as s

ENG = "/platform.engagement.v1.EngagementService"


def _qp(oic) -> dict:
    return oic.data.setdefault("qapage", {})


@given(parsers.parse('a buyer "{name}" who asked {n:d} questions on "{listing}"'))
def qp_asked(oic, name: str, n: int, listing: str) -> None:
    buyer = oic.actors.get(name) or s.register(oic, name, "buyer")
    ids = []
    for i in range(n):
        body = {
            "listingId": oic.listings[listing]["id"],
            "questionText": f"Câu hỏi phân trang số {i:03d}",
        }
        ids.append(s.ok(s.post(oic, buyer, ENG, "AskQuestion", body))["question"]["id"])
    _qp(oic)["asked"] = ids


@when(
    parsers.parse(
        'the questions of "{listing}" are listed with page size {size:d} following the returned cursor'
    )
)
def qp_list(oic, listing: str, size: int) -> None:
    pages: list[dict] = []
    cursor = ""
    for _ in range(10):
        page = {"pageSize": size}
        if cursor:
            page["cursor"] = cursor
        body = s.ok(
            s.post(
                oic,
                None,
                ENG,
                "ListQuestionsByListing",
                {"listingId": oic.listings[listing]["id"], "page": page},
            )
        )
        pages.append(body)
        cursor = (body.get("page") or {}).get("nextCursor", "")
        if not cursor:
            break
    _qp(oic)["pages"] = pages


@then(
    parsers.parse(
        "the {n:d} pages hold {a:d}, {b:d} and {c:d} questions with no row repeated or missing"
    )
)
def qp_sizes(oic, n: int, a: int, b: int, c: int) -> None:
    pages = _qp(oic)["pages"]
    assert [len(p.get("questions", [])) for p in pages] == [a, b, c], [
        len(p.get("questions", [])) for p in pages
    ]
    got = [q["id"] for p in pages for q in p.get("questions", [])]
    assert len(got) == len(set(got)), "a question was returned twice"
    assert set(got) == set(_qp(oic)["asked"]), "a question is unreachable through the pages"


@then(
    parsers.parse(
        'the first two pages carry next cursors "{c1}" and "{c2}" and the third carries none'
    )
)
def qp_cursors(oic, c1: str, c2: str) -> None:
    nexts = [(p.get("page") or {}).get("nextCursor", "") for p in _qp(oic)["pages"]]
    assert nexts == [c1, c2, ""], nexts


@then(parsers.parse("every page reports a total of {total:d}"))
def qp_total(oic, total: int) -> None:
    totals = [int((p.get("page") or {}).get("total", 0)) for p in _qp(oic)["pages"]]
    assert totals == [total] * len(totals), totals
