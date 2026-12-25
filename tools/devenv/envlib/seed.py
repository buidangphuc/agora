import json
import sys
import time
import urllib.error
import urllib.request
import uuid

from envlib import builds, compose, core

RECSYS_SEED_CLUSTERS = 6
RECSYS_SEED_ITEMS = 40
RECSYS_SEED_USERS = 120
RECSYS_SEED_PER_USER = 8
RECSYS_SEED_ROUND_GAP = 1.2
RECSYS_EXPORT_WAIT = 420
RECSYS_EXPORT_FILE = "/data/tracking_events.parquet"
PUBLISHED_LISTINGS = "select id from listings where status = 'published' order by created_at, id limit {n}"


def recsys_seed_listings(real, n=RECSYS_SEED_CLUSTERS * RECSYS_SEED_ITEMS):
    picked = list(real[:n])
    return picked + [str(uuid.uuid5(uuid.NAMESPACE_URL, f"agora-env/recsys-seed/{i}")) for i in range(n - len(picked))]


def recsys_seed_rounds(listings, run_id, users=RECSYS_SEED_USERS):
    clusters = [listings[i::RECSYS_SEED_CLUSTERS] for i in range(RECSYS_SEED_CLUSTERS)]
    rounds = [[] for _ in range(RECSYS_SEED_PER_USER)]
    for u in range(users):
        c = clusters[u % RECSYS_SEED_CLUSTERS]
        step = max(1, len(c) * RECSYS_SEED_CLUSTERS // users)
        shift = (u // RECSYS_SEED_CLUSTERS) * step % len(c)
        anon = f"envseed-{run_id}-{u}"
        for j, lid in enumerate((c[shift:] + c[:shift])[:RECSYS_SEED_PER_USER]):
            kinds = ["view"] + (["click"] if j < 3 else []) + (["add_to_cart"] if j == 0 else [])
            rounds[j] += [{"type": k, "listingId": lid, "sessionId": f"{anon}-s", "anonymousId": anon,
                           "path": f"/listing/{lid}"} for k in kinds]
    return rounds


def recsys_seed_beacons(listings, run_id, users=RECSYS_SEED_USERS):
    return [b for r in recsys_seed_rounds(listings, run_id, users) for b in r]


def post_track(url, beacons):
    req = urllib.request.Request(f"{url}/api/track", data=json.dumps(beacons).encode(), method="POST", headers={
        "Content-Type": "application/json", "Cookie": f"agora_consent=v=1&a=1&m=0&p=1&ts={int(time.time())}"})
    with urllib.request.urlopen(req, timeout=15) as r:
        return json.loads(r.read() or b"{}").get("accepted", 0)


def seed_recsys(st):
    url = f"http://127.0.0.1:{st['ports'].get('8080', 8080)}"
    if not core.wait_http(f"{url}/healthz"):
        print(f"agora-env: recsys seed skipped: gateway {url} not healthy", file=sys.stderr)
        return None
    db = core.unit_map().unit("listing").db
    res = compose.compose(st, "exec", "-T", "postgres", "psql", "-U", f"{db.removesuffix('_db')}_svc", "-d", db, "-tAc",
                  PUBLISHED_LISTINGS.format(n=RECSYS_SEED_CLUSTERS * RECSYS_SEED_ITEMS), check=False, capture=True)
    real = [x.strip() for x in res.stdout.splitlines() if x.strip()] if res.returncode == 0 else []
    listings = recsys_seed_listings(real)
    run_id = uuid.uuid4().hex[:8]
    rounds = recsys_seed_rounds(listings, run_id)
    total = sum(len(r) for r in rounds)
    accepted = 0
    try:
        for n, beacons in enumerate(rounds):
            if n:
                time.sleep(RECSYS_SEED_ROUND_GAP)
            for i in range(0, len(beacons), 60):
                accepted += post_track(url, beacons[i:i + 60])
    except (urllib.error.URLError, OSError) as e:
        print(f"agora-env: recsys seed failed after {accepted} events: {e}", file=sys.stderr)
        return None
    pub = min(len(real), len(listings))
    print(f"recsys seed: {accepted}/{total} consented interaction events from {RECSYS_SEED_USERS} visitors on {len(listings)} listings ({pub} published, {len(listings) - pub} synthetic)")
    return run_id if accepted == total else None


def seeded_in_export(st, services, run_id):
    img = builds.unit_image(st, services, "featurestore")
    q = (f"import duckdb; print(duckdb.execute(\"select count(distinct anonymous_id) from read_parquet('{RECSYS_EXPORT_FILE}') "
         f"where anonymous_id like 'envseed-{run_id}-%'\").fetchone()[0])")
    res = core.run(["docker", "run", "--rm", "-v", f"{st['project']}_analytics_data:/data:ro", "--entrypoint", "python", img, "-c", q],
              check=False, capture=True)
    if res.returncode != 0:
        return None
    try:
        return int(res.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        return None


def wait_recsys_export(st, services, run_id, timeout=RECSYS_EXPORT_WAIT, poll=5):
    end = time.time() + timeout
    print(f"waiting up to {timeout}s for the analytics Parquet export to hold the recsys seed ...")
    while True:
        n = seeded_in_export(st, services, run_id)
        if n is not None and n >= RECSYS_SEED_USERS:
            print(f"recsys seed exported: {n} visitors in {RECSYS_EXPORT_FILE}")
            return True
        if time.time() >= end:
            print(f"agora-env: recsys seed not in the analytics export after {timeout}s (seen {n}); "
                  f"retry later with `agora_env.py wait-seed {st['env']}`", file=sys.stderr)
            return False
        time.sleep(poll)
