"""Seeds the stack's own ranking events so that clicks depend on item price (RAT-34 fixture).

The nightly chain trains on `rank_training`, which the featurestore builds from the impression and
click events the stack received. Real traffic carries no learnable signal beyond popularity, so a GBDT
trained on it only ties the fixed-weight baseline. The fixture therefore posts, through the gateway
edge like any browser, impression lists whose clicks depend on item price (cheap items are clicked),
so the model genuinely learns something the baseline does not know. Nothing is forced or faked: the
gate still decides, on events the pipeline reads end to end.

Every seeded event carries the impression id prefix `rat34-` so the data is identifiable in the
event log (an append-only log: it cannot be deleted, only recognised).

    FEATURESTORE_IMAGE   image used to read the latest feature snapshots, default agora-featurestore:local
"""

from __future__ import annotations

import os
import random
import subprocess
import time
import uuid

from src.api.services import AuthService, ListingService
from src.models import Listing
from src.utils import data as fake
from tests.e2e.support import tii_support as tii

IMPRESSION_PREFIX = "rat34-"
VIEW_PREFIX = "rat34v-"
N_ITEMS = 24
SHOWN = 10
N_LISTS = 500
N_USERS = 40
_BATCH = 60
_PER_SELLER = 6
_PRICE_STEP = 50_000


def featurestore_image() -> str:
    return os.getenv("FEATURESTORE_IMAGE", "agora-featurestore:local")


def post_listings(n: int = N_ITEMS) -> list[tuple[str, int]]:
    """Sellers post `n` listings of rising price and every listing is viewed, cheapest first."""
    listings: list[tuple[str, int]] = []
    service = ListingService()
    for k in range(n):
        if k % _PER_SELLER == 0:
            service.set_token(
                AuthService().register(fake.unique_username("rat_seller"), tii.PASSWORD, "seller")
            )
        price = _PRICE_STEP * (k + 1)
        listing = Listing(title=f"rat34 {uuid.uuid4().hex[:10]}", price=price, stock=10)
        listings.append((service.create_listing(listing), price))
    service.close()
    run = uuid.uuid4().hex[:8]
    views = [
        tii.view(f"rat34-view-{run}-{k}", listingId=listing, impressionId=f"{VIEW_PREFIX}{run}-{k}")
        for k, (listing, _price) in enumerate(listings)
    ]
    before = exported_count(VIEW_PREFIX)
    _post(views)
    wait_exported(before + len(views), prefix=VIEW_PREFIX)
    return listings


def _post(beacons: list[dict]) -> int:
    accepted = 0
    for i in range(0, len(beacons), _BATCH):
        resp = tii.post_track(beacons[i : i + _BATCH], personalised=True)
        assert resp.status_code == 202, (resp.status_code, resp.text[:300])
        accepted += int(resp.json().get("accepted", 0))
    assert accepted == len(beacons), f"{accepted} of {len(beacons)} beacons accepted"
    return accepted


def _beacon(kind: str, listing: str, impression: str, anon: str, position: int) -> dict:
    return {
        "type": kind,
        "listingId": listing,
        "sessionId": f"rat34-sess-{impression}",
        "anonymousId": anon,
        "path": "/e2e/rat34",
        "position": position,
        "placementId": "rat34",
        "impressionId": impression,
        "modelVersion": "rat34",
        "eventId": str(uuid.uuid4()),
    }


def build_beacons(listings: list[tuple[str, int]], seed: int = 34) -> list[dict]:
    """N_LISTS impression lists over the listings; the click probability falls with the price."""
    rng = random.Random(seed)
    run = uuid.uuid4().hex[:8]
    out: list[dict] = []
    for n in range(N_LISTS):
        impression = f"{IMPRESSION_PREFIX}{run}-{n:04d}"
        anon = f"rat34-anon-{run}-{n % N_USERS}"
        for pos, k in enumerate(rng.sample(range(len(listings)), SHOWN), start=1):
            listing = listings[k][0]
            out.append(_beacon("impression", listing, impression, anon, pos))
            if rng.random() < 0.9 * 0.82**k:  # the cheaper the listing, the likelier the click
                out.append(_beacon("click", listing, impression, anon, pos))
    return out


def seed_price_dependent_events(listings: list[tuple[str, int]]) -> int:
    """Post the beacons through the gateway; returns how many were accepted."""
    return _post(build_beacons(listings))


# Runs inside the featurestore image: how many exported events carry the fixture's impression prefix.
_COUNT = """
import sys
import duckdb
print(duckdb.connect(":memory:").execute(
    "select count(*) from read_parquet('/data/tracking_events.parquet') where impression_id like ?", [sys.argv[1] + "%"]
).fetchone()[0])
"""


def exported_count(prefix: str = IMPRESSION_PREFIX) -> int:
    volume = os.getenv("ANALYTICS_VOLUME", "agora_analytics_data")
    proc = subprocess.run(
        ["docker", "run", "--rm", "-v", f"{volume}:/data:ro", "--entrypoint", "python",
         featurestore_image(), "-c", _COUNT, prefix],
        capture_output=True, text=True, timeout=180, check=False,
    )  # fmt: skip
    return int(proc.stdout.strip().splitlines()[-1]) if proc.returncode == 0 else 0


def wait_exported(expected: int, timeout_s: float = 480.0, prefix: str = IMPRESSION_PREFIX) -> None:
    """The analytics worker exports its Parquet every 15 s in an env; the featurestore reads that file."""
    deadline = time.monotonic() + timeout_s
    seen = 0
    while time.monotonic() < deadline:
        seen = exported_count(prefix)
        if seen >= expected:
            return
        time.sleep(5)
    raise AssertionError(f"only {seen} of {expected} seeded events reached the Parquet export")


def materialize_now(wrapper: str) -> None:
    """A feature snapshot taken BEFORE the seeded impressions (the trainer joins point in time)."""
    proc = subprocess.run(
        [wrapper, "--profile", "featurestore", "run", "--rm", "featurestore"],
        capture_output=True, text=True, timeout=900, check=False,
        env={**os.environ, "AS_OF": ""},
    )  # fmt: skip
    assert proc.returncode == 0, f"featurestore failed:\n{(proc.stdout + proc.stderr)[-2000:]}"
