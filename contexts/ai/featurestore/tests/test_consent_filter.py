"""Personalisation-consent filter with grant boundary: als_interactions, rank_training and the user views.

Spec: openspec/changes/recsys-consent-and-context/specs/recommendations/spec.md
(Requirement: Training interactions exclude events without personalisation consent).
"""

import json
from datetime import timedelta
from pathlib import Path

import pyarrow as pa
import pyarrow.parquet as pq
from conftest import AS_OF, CONSENT_COLUMNS, d, h, write_inputs
from test_materialize import ev, fact, order, run

from featurestore import cli

STAMP = AS_OF.strftime("%Y%m%dT%H%M%SZ")
G = (True, 1)  # granted
D = (False, 1)  # denied


def add_consent(input_dir, consent):
    """Set consent_personalization / consent_version of tracking_events_resolved.parquet per event id
    (absent id -> NULL / 0)."""
    path = input_dir / "tracking_events_resolved.parquet"
    table = pq.read_table(path).drop_columns(CONSENT_COLUMNS)
    ids = table.column("event_id").to_pylist()
    table = table.append_column(
        "consent_personalization", pa.array([consent.get(i, (None, 0))[0] for i in ids], pa.bool_())
    )
    table = table.append_column(
        "consent_version", pa.array([consent.get(i, (None, 0))[1] for i in ids], pa.int32())
    )
    pq.write_table(table, path)


VERSIONS = {"als_interactions": 4, "rank_training": 2}


def build(dirs, env, name="als_interactions", key=("user_key", "listing_id")):
    assert cli.main(["dataset"], env=env) == 0
    base = dirs[1] / "datasets" / name / f"v{VERSIONS[name]}" / f"as_of={STAMP}"
    table = pq.read_table(f"{base}.parquet")
    rows = {tuple(r[k] for k in key): r for r in table.to_pylist()}
    return rows, json.loads(Path(f"{base}.manifest.json").read_text()), table


def users(rows):
    return {k[0] for k in rows}


def test_denied_buyer_has_no_interaction_rows(dirs, env):
    """Scenario: Denied buyer has no interaction rows."""
    events = [ev(f"d{i}", "view", "u-deny", f"L{i}", h(10 - i)) for i in range(10)]
    events += [ev(f"o{i}", "view", "u-ok", f"L{i}", h(5 - i)) for i in range(3)]
    write_inputs(dirs[0], events)
    add_consent(dirs[0], {**{f"d{i}": D for i in range(10)}, **{f"o{i}": G for i in range(3)}})
    rows, _, _ = build(dirs, env)
    assert "u-deny" not in users(rows)
    assert len([k for k in rows if k[0] == "u-ok"]) >= 1


def test_denied_buyer_has_no_rank_training_rows(dirs, env):
    """Scenario: Denied buyer has no interaction rows (rank_training dataset)."""
    events = [
        ev("i1", "impression", "u-deny", "L1", h(5), impression="I1", position=1),
        ev("i2", "impression", "u-ok", "L1", h(5), impression="I2", position=1),
    ]
    write_inputs(dirs[0], events)
    add_consent(dirs[0], {"i1": D, "i2": G})
    rows, _, _ = build(dirs, env, "rank_training", ("user_key", "impression_id"))
    assert users(rows) == {"u-ok"}


def test_only_post_grant_events_are_used_after_a_later_grant(dirs, env):
    """Scenario: Only post-grant events are used after a later grant."""
    events = [ev(f"t1-{i}", "view", "u-late", "L1", h(20 - i)) for i in range(4)]
    events += [ev(f"t2-{i}", "view", "u-late", "L1", h(3 - i)) for i in range(2)]
    write_inputs(dirs[0], events)
    add_consent(dirs[0], {**{f"t1-{i}": D for i in range(4)}, **{f"t2-{i}": G for i in range(2)}})
    rows, _, _ = build(dirs, env)
    r = rows[("u-late", "L1")]
    assert r["interactions"] == 2
    assert r["weight"] == 2.0
    assert r["last_occurred_at"] == h(2)


def test_grant_boundary_is_per_user_and_drops_granted_before_a_later_denial(dirs, env):
    """Scenario: Only post-grant events are used after a later grant (boundary = latest denial)."""
    events = [
        ev("a1", "view", "u1", "L1", h(10)),  # granted, then denied later -> dropped
        ev("a2", "view", "u1", "L1", h(8)),  # denied
        ev("a3", "view", "u1", "L1", h(6)),  # granted after the latest denial -> kept
        ev("b1", "view", "u2", "L1", h(9)),  # other user unaffected by u1's denial
    ]
    write_inputs(dirs[0], events)
    add_consent(dirs[0], {"a1": G, "a2": D, "a3": G, "b1": G})
    rows, _, _ = build(dirs, env)
    assert rows[("u1", "L1")]["interactions"] == 1
    assert rows[("u1", "L1")]["last_occurred_at"] == h(6)
    assert rows[("u2", "L1")]["interactions"] == 1


def test_missing_consent_is_denied(dirs, env):
    """Scenario: Missing consent is treated as denied."""
    events = [
        ev("v0", "view", "u-v0", "L1", h(3)),  # consent_version = 0 (even with personalization true)
        ev("nul", "view", "u-null", "L1", h(3)),  # null consent_personalization
        ev("ok", "view", "u-ok", "L1", h(3)),
    ]
    write_inputs(dirs[0], events)
    add_consent(dirs[0], {"v0": (True, 0), "nul": (None, 1), "ok": G})
    rows, _, _ = build(dirs, env)
    assert users(rows) == {"u-ok"}


def test_legacy_parquet_without_consent_columns_loads_and_is_denied(dirs, env):
    """Scenario: Missing consent is treated as denied (tolerant read: legacy Parquet lacks the columns)."""
    write_inputs(dirs[0], [ev("e1", "view", "u1", "L1", h(3)), ev("e2", "click", "u2", "L2", h(2))])
    path = dirs[0] / "tracking_events_resolved.parquet"
    pq.write_table(pq.read_table(path).drop_columns(CONSENT_COLUMNS), path)
    cols = pq.read_table(dirs[0] / "tracking_events_resolved.parquet").schema.names
    assert "consent_personalization" not in cols and "consent_version" not in cols
    rows, manifest, _ = build(dirs, env)  # exit 0: absent columns do not fail the build
    assert rows == {}
    assert (manifest["name"], manifest["version"], manifest["rows"]) == ("als_interactions", 4, 0)


LISTINGS = [
    {"id": "L1", "category": "cat-a", "price": 1, "at": d(40)},
    {"id": "L2", "category": "cat-b", "price": 1, "at": d(40)},
]


def user_rows(settings, redis, name):
    (rows,) = [rows for key, rows in run(settings, redis).items() if key.startswith(f"{name}@")]
    return {r["entity_id"]: r for r in rows}


def activity(user, listing, at, consent, tag=""):
    """One view, favourite, follow and paid order of `user`, an hour apart, the view first."""
    i = f"{user}{tag}"
    later = [at + timedelta(hours=n) for n in (1, 2, 3)]
    return (
        [ev(f"v-{i}", "view", user, listing, at, consent=consent)],
        [
            fact(f"f-{i}", "favorite_added", user, later[0], listing=listing),
            fact(f"s-{i}", "seller_followed", user, later[1], seller=f"S-{listing}"),
        ],
        [order(f"o-{i}", user, later[2])],
    )


def write_activity(input_dir, *batches):
    events, facts, orders = ([x for part in parts for x in part] for parts in zip(*batches, strict=True))
    write_inputs(input_dir, events, facts, orders, listings=LISTINGS)


def test_denied_buyer_has_no_user_feature_row(dirs, settings, redis):
    """Scenario: A buyer who refused personalisation has no user features."""
    write_activity(dirs[0], activity("u-deny", "L1", h(20), D), activity("u-ok", "L1", h(20), G))
    rows = user_rows(settings, redis, "user_activity")
    assert set(rows) == {"u-ok"}
    assert rows["u-ok"] == {
        "entity_id": "u-ok",
        "views_7d": 1,
        "clicks_7d": 0,
        "add_to_cart_7d": 0,
        "favorites_current": 1,
        "follows_current": 1,
        "paid_orders_30d": 1,
    }
    assert set(user_rows(settings, redis, "user_preferences")) == {"u-ok"}


def test_buyer_who_agreed_again_keeps_only_later_user_features(dirs, settings, redis):
    """Scenario: A buyer who agreed again has features from later activity only."""
    before = activity("u-late", "L1", h(40), G, tag="-before")
    denied = ([ev("deny", "view", "u-late", "L1", h(30), consent=D)], [], [])
    after = activity("u-late", "L2", h(20), G, tag="-after")
    write_activity(dirs[0], before, denied, after)
    row = user_rows(settings, redis, "user_activity")["u-late"]
    assert (row["views_7d"], row["favorites_current"], row["follows_current"], row["paid_orders_30d"]) == (
        1,
        1,
        1,
        1,
    )
    assert user_rows(settings, redis, "user_preferences")["u-late"]["preferred_categories"] == "cat-b"


def test_withdrawn_buyer_has_no_user_feature_row(dirs, settings, redis):
    """Scenario: A buyer who refused personalisation has no user features (agreed first, then refused)."""
    denied = ([ev("deny", "view", "u-gone", "L1", h(5), consent=D)], [], [order("late", "u-gone", h(2))])
    write_activity(dirs[0], activity("u-gone", "L1", h(20), G), denied)
    assert user_rows(settings, redis, "user_activity") == {}
    assert user_rows(settings, redis, "user_preferences") == {}


def test_a_cash_order_placed_while_refusing_is_left_out(dirs, settings, redis):
    """Scenario: Cash sales: A cash order placed while refusing stays out."""
    events = [
        ev("first", "view", "u1", "L1", d(9)),
        ev("deny-1", "view", "u1", "L1", d(7), consent=D),
        ev("deny-2", "view", "u1", "L1", d(5), consent=D),
        ev("again", "view", "u1", "L1", d(3)),
    ]
    refused = order("refused", "u1", d(2), ordered_at=d(6))
    write_inputs(dirs[0], events, [], [refused])
    assert user_rows(settings, redis, "user_activity")["u1"]["paid_orders_30d"] == 0

    write_inputs(dirs[0], events, [], [refused, order("later", "u1", d(1), ordered_at=d(2, 12))])
    assert user_rows(settings, redis, "user_activity")["u1"]["paid_orders_30d"] == 1


def test_activity_without_a_consented_event_gives_no_user_feature_row(dirs, settings, redis):
    """Scenario: A buyer without a consented event has no user features."""
    unknown = activity("u-null", "L1", h(20), (None, 1))
    unversioned = activity("u-v0", "L1", h(20), (True, 0))
    silent = ([], *activity("u-silent", "L1", h(20), G)[1:])
    write_activity(dirs[0], unknown, unversioned, silent)
    assert user_rows(settings, redis, "user_activity") == {}
    assert user_rows(settings, redis, "user_preferences") == {}


def test_favourites_and_follows_older_than_13_months_do_not_count(dirs, settings, redis):
    """Scenario: Old favourites and follows do not count."""
    cutoff = AS_OF.replace(year=2025, month=9)
    facts = [
        fact("f-old", "favorite_added", "u1", cutoff, listing="L1"),
        fact("s-old", "seller_followed", "u1", cutoff, seller="S1"),
        fact("f-new", "favorite_added", "u1", cutoff + timedelta(hours=1), listing="L2"),
        fact("s-new", "seller_followed", "u1", cutoff + timedelta(hours=1), seller="S2"),
    ]
    write_inputs(dirs[0], [ev("e1", "view", "u1", "L1", h(1))], facts)
    row = user_rows(settings, redis, "user_activity")["u1"]
    assert (row["favorites_current"], row["follows_current"]) == (1, 1)
