"""Steps for frontend/seo.feature (change: frontend-seo, initiative discovery-seo).

Black-box: pages are fetched over HTTP as a crawler and the raw HTML is parsed for the tags a
crawler reads.
"""

from __future__ import annotations

from html.parser import HTMLParser

import httpx
from pytest_bdd import parsers, then, when

from config.settings import get_settings
from tests.e2e.flows.auth_flow import (
    ADMIN_SESSION_COOKIE,
    SELLER_SESSION_COOKIE,
    SESSION_COOKIE,
    host_cookie,
)
from tests.e2e.support.world import World

SETTINGS = get_settings()
SITE = SETTINGS.base_url.rstrip("/")
SELLER = SETTINGS.seller_base_url.rstrip("/")
ADMIN = SETTINGS.admin_base_url.rstrip("/")
APPS = {
    "storefront": (SITE, SESSION_COOKIE),
    "seller app": (SELLER, host_cookie(SELLER, SELLER_SESSION_COOKIE)),
    "admin app": (ADMIN, host_cookie(ADMIN, ADMIN_SESSION_COOKIE)),
}
CRAWLER_UA = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"


class Doc(HTMLParser):
    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.titles: list[str] = []
        self.metas: list[dict[str, str]] = []
        self.links: list[dict[str, str]] = []
        self.json_ld: list[str] = []
        self._in_title = False
        self._in_json_ld = False
        self._svg_depth = 0

    def handle_starttag(self, tag: str, attrs: list) -> None:
        a = {k: (v or "") for k, v in attrs}
        if tag == "svg":
            self._svg_depth += 1
        elif tag == "title" and self._svg_depth == 0:
            self._in_title = True
            self.titles.append("")
        elif tag == "script" and a.get("type") == "application/ld+json":
            self._in_json_ld = True
            self.json_ld.append("")
        elif tag == "meta":
            self.metas.append(a)
        elif tag == "link":
            self.links.append(a)

    def handle_endtag(self, tag: str) -> None:
        if tag == "svg" and self._svg_depth:
            self._svg_depth -= 1
        elif tag == "title":
            self._in_title = False
        elif tag == "script":
            self._in_json_ld = False

    def handle_data(self, data: str) -> None:
        if self._in_json_ld:
            self.json_ld[-1] += data
        if self._in_title:
            self.titles[-1] += data

    def meta(self, key: str) -> list[str]:
        return [
            m.get("content", "")
            for m in self.metas
            if m.get("name") == key or m.get("property") == key
        ]

    def og(self) -> list[dict[str, str]]:
        return [m for m in self.metas if m.get("property", "").startswith("og:")]

    def canonicals(self) -> list[str]:
        return [lk.get("href", "") for lk in self.links if lk.get("rel", "") == "canonical"]


class Fetched:
    def __init__(self, path: str, resp: httpx.Response) -> None:
        self.path = path
        self.resp = resp
        self.doc = Doc()
        self.doc.feed(resp.text)


def _x(world: World) -> dict:
    return world.state.extra.setdefault("seo", {})


def _sub(world: World, text: str) -> str:
    x = _x(world)
    tokens = {
        "[site]": SITE,
        "[listing]": x.get("listing_id", ""),
        "[listing title]": x.get("listing_title", ""),
        "[shop]": x.get("shop_id", ""),
        "[category]": x.get("category_id", ""),
        "[category name]": x.get("category_name", ""),
    }
    for token, value in tokens.items():
        text = text.replace(token, value)
    return text


def _fetch(
    world: World,
    app: str,
    path: str,
    *,
    token: str | None = None,
    host: str | None = None,
) -> Fetched:
    base, cookie = APPS[app]
    headers = {"User-Agent": CRAWLER_UA}
    if token:
        headers["Cookie"] = f"{cookie}={token}"
    if host:
        headers["Host"] = host
    with httpx.Client(follow_redirects=False, timeout=60) as client:
        resp = client.get(f"{base}{_sub(world, path)}", headers=headers)
    return Fetched(path, resp)


def _store(world: World, fetched: list[Fetched]) -> None:
    _x(world)["fetched"] = fetched


def _all(world: World) -> list[Fetched]:
    fetched = _x(world).get("fetched")
    assert fetched, "no page was fetched"
    return fetched


@when(parsers.parse('an anonymous crawler fetches "{path}" on the {app}'))
def anonymous_fetch(world: World, path: str, app: str) -> None:
    _store(world, [_fetch(world, app, path)])


@then(parsers.parse("the response status is {status:d}"))
@then(parsers.parse("each response status is {status:d}"))
def status_is(world: World, status: int) -> None:
    for f in _all(world):
        assert f.resp.status_code == status, f"{f.path}: HTTP {f.resp.status_code}"


@then("the page has no og meta tag and no canonical link")
def no_og_no_canonical(world: World) -> None:
    for f in _all(world):
        assert f.resp.text.strip(), f"{f.path}: empty body"
        assert f.doc.titles, f"{f.path}: positive control failed, no <title> in the 404 page"
        assert not f.doc.og(), f"{f.path}: og tags {f.doc.og()}"
        assert not f.doc.canonicals(), f"{f.path}: canonical {f.doc.canonicals()}"
