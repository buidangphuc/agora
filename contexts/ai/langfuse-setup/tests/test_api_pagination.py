import httpx
import pytest

from langfuse_setup.api import LangfuseApi


class PagedLangfuse:
    def __init__(self, pages):
        self.pages = pages
        self.queries = []

    def handle(self, request: httpx.Request) -> httpx.Response:
        self.queries.append(dict(request.url.params))
        return httpx.Response(200, json=self.pages[len(self.queries) - 1])

    def api(self):
        return LangfuseApi("http://langfuse.test", "pk", "sk", transport=httpx.MockTransport(self.handle))


def _page(ids, meta):
    return {"data": [{"id": i} for i in ids], "meta": meta}


def test_cursor_list_is_read_until_there_is_no_cursor():
    fake = PagedLangfuse([_page("ab", {"cursor": "c1"}), _page("c", {"cursor": "c2"}), _page("d", {})])
    params = {"fields": "subject"}

    items = fake.api().paginate_cursor("scores", "/list", params)

    assert [i["id"] for i in items] == ["a", "b", "c", "d"]
    assert fake.queries == [
        {"fields": "subject", "limit": "100"},
        {"fields": "subject", "limit": "100", "cursor": "c1"},
        {"fields": "subject", "limit": "100", "cursor": "c2"},
    ]
    assert params == {"fields": "subject"}


def test_cursor_list_without_meta_is_one_page():
    fake = PagedLangfuse([_page("a", None)])
    assert fake.api().paginate_cursor("scores", "/list") == [{"id": "a"}]
    assert len(fake.queries) == 1


@pytest.mark.parametrize(
    ("pages", "ids", "requested"),
    [
        pytest.param(["ab", "c", "d"], ["a", "b", "c", "d"], ["1", "2", "3"], id="every page"),
        pytest.param(["ab", "", "d"], ["a", "b"], ["1", "2"], id="an empty page ends the list"),
    ],
)
def test_numbered_list_is_read_until_the_last_or_an_empty_page(pages, ids, requested):
    fake = PagedLangfuse([_page(p, {"totalPages": 3}) for p in pages])
    params = {"datasetName": "golden"}

    items = fake.api().paginate_pages("items", "/list", params)

    assert [i["id"] for i in items] == ids
    assert [q["page"] for q in fake.queries] == requested
    assert {q["datasetName"] for q in fake.queries} == {"golden"}
    assert params == {"datasetName": "golden"}
