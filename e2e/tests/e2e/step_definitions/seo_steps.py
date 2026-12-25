"""Steps for frontend/seo.feature (change: frontend-seo, initiative discovery-seo).

Black-box: pages are fetched over HTTP as a crawler and the raw HTML is parsed for the tags a
crawler reads. Listings, shops, categories and moderation state are seeded through the gateway.
Only the favicon-independent brand scenario (SEO-27) drives a browser.
"""

from __future__ import annotations

import json
import re
import time
import uuid
from html.parser import HTMLParser

import httpx
from pytest_bdd import given, parsers, then, when

from config.settings import get_settings
from src.api.services import AuthService, ListingService
from src.models import Listing
from src.utils import data as fake
from tests.e2e.support import user_enforcement_support as ues
from tests.e2e.support.world import World

SETTINGS = get_settings()
SITE = SETTINGS.base_url.rstrip("/")
APPS = {
    "storefront": (SITE, "session"),
    "seller app": (SETTINGS.seller_base_url.rstrip("/"), "seller_session"),
    "admin app": (SETTINGS.admin_base_url.rstrip("/"), "admin_session"),
}
CRAWLER_UA = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
LISTING_RPC = "/platform.listing.v1.ListingService/"
SITEMAP_WAIT_S = 90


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


def _new_seller(prefix: str = "seo_seller") -> tuple[str, str]:
    token = AuthService().register(fake.unique_username(prefix), SETTINGS.seed_password, "seller")
    return token, ues.user_id_of(token)


def _create_listing(
    token: str,
    *,
    title: str | None = None,
    description: str = "Sản phẩm seed tự động cho SEO E2E.",
    status: str = "published",
    image_keys: list[str] | None = None,
) -> tuple[str, str]:
    svc = ListingService(token=token)
    title = title or f"SEO {uuid.uuid4().hex[:10]}"
    listing = Listing(title=title, price=250_000, stock=10, status=status, description=description)
    listing_id = svc.create_listing(listing)
    if image_keys:
        current = svc.get_listing(listing_id)
        current["imageKeys"] = image_keys
        svc.post(f"{LISTING_RPC}UpdateListing", {"listing": current})
    return listing_id, title


def _remember_listing(world: World, listing_id: str, title: str, seller_id: str) -> None:
    _x(world).update(listing_id=listing_id, listing_title=title, seller_id=seller_id)


@given("a published listing with an image")
def listing_with_image(world: World) -> None:
    token, seller_id = _new_seller()
    keys = [f"seo/{uuid.uuid4().hex[:8]}-{i}.png" for i in range(2)]
    listing_id, title = _create_listing(token, image_keys=keys)
    _remember_listing(world, listing_id, title, seller_id)
    _x(world)["image_keys"] = keys


@given("4 published listings of 2 sellers created one after another")
def four_listings_two_sellers(world: World) -> None:
    sellers = [_new_seller(), _new_seller()]
    ids: list[str] = []
    for i in range(4):
        token, _ = sellers[i % 2]
        listing_id, _title = _create_listing(token)
        ids.append(listing_id)
        time.sleep(1.2)
    _x(world).update(listing_ids=ids, shop_ids=[s[1] for s in sellers])


@when(parsers.parse('an anonymous crawler fetches "{path}" on the {app}'))
def anonymous_fetch(world: World, path: str, app: str) -> None:
    _store(world, [_fetch(world, app, path)])


def _locs(xml: str) -> list[str]:
    return re.findall(r"<loc>\s*([^<]+?)\s*</loc>", xml)


def _fetch_sitemap_until(world: World, ready, limit_s: float) -> None:
    deadline = time.time() + limit_s
    last: Fetched | None = None
    started = time.monotonic()
    while time.time() < deadline:
        started = time.monotonic()
        last = _fetch(world, "storefront", "/sitemap.xml")
        locs = _locs(last.resp.text) if last.resp.status_code == 200 else []
        if ready(locs):
            _x(world)["sitemap_seconds"] = time.monotonic() - started
            _store(world, [last])
            return
        time.sleep(2)
    _store(world, [last] if last else [])
    raise AssertionError("the sitemap never listed the seeded listings")


@when('the crawler fetches "/sitemap.xml" once the four listings appear')
def sitemap_four(world: World) -> None:
    wanted = {f"{SITE}/listing/{i}" for i in _x(world)["listing_ids"]}
    _fetch_sitemap_until(world, lambda locs: wanted <= set(locs), SITEMAP_WAIT_S)


@then(parsers.parse("the response status is {status:d}"))
@then(parsers.parse("each response status is {status:d}"))
def status_is(world: World, status: int) -> None:
    for f in _all(world):
        assert f.resp.status_code == status, f"{f.path}: HTTP {f.resp.status_code}"


@then(parsers.parse('the response content type is "{expected}"'))
def content_type_is(world: World, expected: str) -> None:
    for f in _all(world):
        ctype = f.resp.headers.get("content-type", "")
        assert ctype.startswith(expected), f"{f.path}: content-type {ctype!r}"


@then(parsers.parse('the title is "{expected}"'))
def title_is(world: World, expected: str) -> None:
    for f in _all(world):
        assert f.doc.titles, f"{f.path}: no <title>"
        assert f.doc.titles[0].strip() == _sub(world, expected), f.doc.titles


@then(parsers.parse('the canonical link is "{expected}"'))
def canonical_is(world: World, expected: str) -> None:
    for f in _all(world):
        assert f.doc.canonicals() == [_sub(world, expected)], f.doc.canonicals()


@then(parsers.parse('the meta tag {prop} is "{expected}"'))
def meta_is(world: World, prop: str, expected: str) -> None:
    for f in _all(world):
        assert f.doc.meta(prop) == [_sub(world, expected)], f"{prop}: {f.doc.meta(prop)}"


@then("the meta tag og:image is an absolute URL of the first image")
def og_image_first(world: World) -> None:
    first = _x(world)["image_keys"][0].rsplit("/", 1)[-1]
    second = _x(world)["image_keys"][1].rsplit("/", 1)[-1]
    for f in _all(world):
        values = f.doc.meta("og:image")
        assert len(values) == 1, f"og:image: {values}"
        assert re.match(r"^https?://", values[0]), values[0]
        assert first in values[0] and second not in values[0], values[0]


@then(
    parsers.parse('the page holds one Product block for "{url}" that is in stock and priced in VND')
)
def one_product_block(world: World, url: str) -> None:
    for f in _all(world):
        blocks = [json.loads(raw) for raw in f.doc.json_ld]
        products = [b for b in blocks if b.get("@type") == "Product"]
        assert len(products) == 1, f"{f.path}: {len(products)} Product blocks"
        product = products[0]
        assert product["url"] == _sub(world, url), product["url"]
        offer = product["offers"]
        assert offer["price"] > 0 and offer["priceCurrency"] == "VND", offer
        assert offer["availability"] == "https://schema.org/InStock", offer


@then("the page has no og meta tag and no canonical link")
def no_og_no_canonical(world: World) -> None:
    for f in _all(world):
        assert f.resp.text.strip(), f"{f.path}: empty body"
        assert f.doc.titles, f"{f.path}: positive control failed, no <title> in the 404 page"
        assert not f.doc.og(), f"{f.path}: og tags {f.doc.og()}"
        assert not f.doc.canonicals(), f"{f.path}: canonical {f.doc.canonicals()}"


def _sitemap_locs(world: World) -> list[str]:
    (f,) = _all(world)
    return _locs(f.resp.text)


@then("the sitemap holds the home URL and every category URL")
def sitemap_home_categories(world: World) -> None:
    locs = _sitemap_locs(world)
    assert locs.count(SITE) + locs.count(f"{SITE}/") >= 1, "home URL missing"
    categories = ListingService().list_categories()
    assert categories, "the stack has no category"
    missing = [c["id"] for c in categories if f"{SITE}/search?category={c['id']}" not in locs]
    assert not missing, f"category URLs missing: {missing}"


@then("the sitemap lists the four listings newest first")
def sitemap_newest_first(world: World) -> None:
    locs = _sitemap_locs(world)
    ids = _x(world)["listing_ids"]
    positions = [locs.index(f"{SITE}/listing/{i}") for i in reversed(ids)]
    assert positions == sorted(positions), f"not newest first: {positions}"


@then("the sitemap lists each of the two shops exactly once")
def sitemap_shops(world: World) -> None:
    locs = _sitemap_locs(world)
    for shop in _x(world)["shop_ids"]:
        assert locs.count(f"{SITE}/shop/{shop}") == 1, f"shop {shop}"


@then(parsers.parse('every sitemap location is absolute on "{origin}"'))
def sitemap_absolute(world: World, origin: str) -> None:
    locs = _sitemap_locs(world)
    assert locs, "empty sitemap"
    base = _sub(world, origin)
    bad = [u for u in locs if not (u == base or u.startswith(f"{base}/"))]
    assert not bad, f"not absolute on {base}: {bad[:5]}"
