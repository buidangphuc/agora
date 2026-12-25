"""Hidden review exclusion (featurestore-hidden-review-exclusion).

Task 1 cases: the `facts` temp table always has a nullable VARCHAR `review_id`.
Spec: openspec/changes/archive/2026-10-22-featurestore-hidden-review-exclusion/specs/hidden-review-exclusion/spec.md
"""

from datetime import timedelta

import pyarrow as pa
import pyarrow.parquet as pq
from conftest import AS_OF, h, write_inputs

from featurestore import inputs

REVIEWS = [
    {"id": "f1", "fact": "review_created", "user": "u1", "listing": "L1", "rating": 5, "at": h(5)},
    {"id": "f2", "fact": "review_created", "user": "u2", "listing": "L1", "rating": 1, "at": h(4)},
]


def _facts_rows(con):
    return con.execute("SELECT event_id, review_id FROM facts ORDER BY event_id").fetchall()


def test_old_export_without_review_id_still_loads(dirs):
    """Scenario: Hidden review exclusion: a review without a review id is still counted
    (export has no review_id column: facts gains a NULL review_id, rows kept)."""
    i, _ = dirs
    write_inputs(i, facts=REVIEWS)
    assert "review_id" not in pq.read_table(i / "engagement_facts.parquet").column_names
    con = inputs.connect(i, AS_OF)
    assert _facts_rows(con) == [("f1", None), ("f2", None)]


def test_missing_review_id_column_is_varchar(dirs):
    """Scenario: Hidden review exclusion: a review without a review id is still counted
    (the added column is a nullable VARCHAR)."""
    i, _ = dirs
    write_inputs(i, facts=REVIEWS)
    con = inputs.connect(i, AS_OF)
    types = {r[0]: r[1] for r in con.execute("DESCRIBE facts").fetchall()}
    assert types["review_id"] == "VARCHAR"


def test_review_id_column_present_is_kept(dirs):
    """Scenario: Hidden review exclusion: a review without a review id is still counted
    (a new export's review_id values, including NULL for a legacy review, are preserved)."""
    i, _ = dirs
    write_inputs(i, facts=REVIEWS)
    table = pq.read_table(i / "engagement_facts.parquet")
    table = table.append_column("review_id", pa.array(["R1", None], pa.string()))
    pq.write_table(table, i / "engagement_facts.parquet")
    con = inputs.connect(i, AS_OF)
    assert _facts_rows(con) == [("f1", "R1"), ("f2", None)]


# ---- Task 2: item_popularity@v3 ----

from conftest import d

from featurestore import job, registry


def _rev(i, rid, rating, at, listing="L1", **kw):
    return {
        "id": i,
        "fact": "review_created",
        "user": "u" + i,
        "listing": listing,
        "rating": rating,
        "at": at,
        "review_id": rid,
        **kw,
    }


def _hide(i, rid, at, listing="L1", **kw):
    return {
        "id": i,
        "fact": "review_hidden",
        "user": "admin",
        "listing": listing,
        "at": at,
        "review_id": rid,
        **kw,
    }


def _view(settings, redis, key):
    views = registry.load_registry(settings.registry_dir)
    rows = job.materialize(settings, views, redis)["_rows"][key]
    return {r["entity_id"]: r for r in rows}


def test_popularity_excludes_hidden_review(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a hidden review leaves review_count and avg_rating."""
    facts = [_rev("f1", "R1", 5, h(10)), _rev("f2", "R2", 1, h(9)), _hide("f3", "R2", h(5))]
    write_inputs(dirs[0], facts=facts)
    row = _view(settings, redis, "item_popularity@v3")["L1"]
    assert row["review_count"] == 1
    assert row["avg_rating"] == 5.0


def test_popularity_only_review_hidden(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a listing whose only review is hidden has no rating."""
    facts = [_rev("f1", "R1", 5, h(10)), _hide("f2", "R1", h(5))]
    events = [
        {"id": "e1", "type": "view", "user": "u1", "listing": "L1", "at": h(2)},
        {"id": "e2", "type": "view", "user": "u2", "listing": "L1", "at": h(3)},
    ]
    write_inputs(dirs[0], events=events, facts=facts)
    row = _view(settings, redis, "item_popularity@v3")["L1"]
    assert row["review_count"] == 0
    assert row["avg_rating"] is None
    assert row["views_7d"] == 2


def test_popularity_hide_after_as_of_not_applied(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a hide recorded after AS_OF is not applied."""
    late = AS_OF + timedelta(hours=3)
    facts = [
        _rev("f1", "R1", 5, h(10)),
        _rev("f2", "R2", 1, h(9)),
        _hide("f3", "R2", h(5), ing=late),
    ]
    write_inputs(dirs[0], facts=facts)
    row = _view(settings, redis, "item_popularity@v3")["L1"]
    assert row["review_count"] == 2
    assert row["avg_rating"] == 3.0


def test_popularity_unknown_review_id_ignored(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a review_hidden for an unknown review id changes nothing."""
    base = [_rev("f1", "R1", 5, h(10)), _rev("f2", "R2", 1, h(9)), _rev("f4", "R4", 4, h(8), listing="L2")]
    write_inputs(dirs[0], facts=base)
    before = _view(settings, redis, "item_popularity@v3")
    assert before["L1"]["review_count"] == 2  # the view counts visible reviews
    write_inputs(dirs[0], facts=[*base, _hide("f5", "R-unknown", h(5))])
    after = _view(settings, redis, "item_popularity@v3")
    assert {k: (v["review_count"], v["avg_rating"]) for k, v in after.items()} == {
        k: (v["review_count"], v["avg_rating"]) for k, v in before.items()
    }


def test_popularity_null_review_id_still_counted(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a review without a review id is still counted
    (legacy NULL review_id is never excluded, even when the listing has a hide for another id)."""
    facts = [
        _rev("f1", None, 4, h(10)),
        _rev("f2", "R2", 2, h(9)),
        _hide("f3", "R2", h(5)),
    ]
    write_inputs(dirs[0], facts=facts)
    row = _view(settings, redis, "item_popularity@v3")["L1"]
    assert row["review_count"] == 1
    assert row["avg_rating"] == 4.0


def test_popularity_non_review_columns_ignore_the_hide(dirs, settings, redis):
    """Scenario: Hidden review exclusion: a hide changes no other column."""
    events = [
        {"id": "e1", "type": "view", "user": "u1", "listing": "L1", "at": h(1)},
        {"id": "e2", "type": "click", "user": "u1", "listing": "L1", "at": h(2)},
        {"id": "e3", "type": "add_to_cart", "user": "u1", "listing": "L1", "at": h(3)},
        {"id": "e4", "type": "impression", "user": "u1", "listing": "L1", "at": h(3)},
        {"id": "e5", "type": "impression", "user": "u2", "listing": "L1", "at": h(3)},
        {"id": "e6", "type": "view", "user": "u2", "listing": "L2", "at": d(6, 23)},
    ]
    facts = [
        {"id": "f1", "fact": "favorite_added", "user": "u1", "listing": "L1", "at": h(6)},
        {"id": "f2", "fact": "favorite_added", "user": "u2", "listing": "L2", "at": h(6)},
        {"id": "f3", "fact": "favorite_removed", "user": "u2", "listing": "L2", "at": h(5)},
        _rev("f4", "R1", 5, h(8)),
        _hide("f5", "R1", h(4)),
    ]
    write_inputs(dirs[0], events=events, facts=facts[:-1])
    visible = _view(settings, redis, "item_popularity@v3")
    write_inputs(dirs[0], events=events, facts=facts)
    hidden = _view(settings, redis, "item_popularity@v3")
    cols = ["views_7d", "clicks_7d", "add_to_cart_7d", "favorites_current", "ctr_7d"]
    assert (visible["L1"]["review_count"], hidden["L1"]["review_count"]) == (1, 0)
    assert hidden.keys() == visible.keys()
    for k in visible:
        assert {c: hidden[k][c] for c in cols} == {c: visible[k][c] for c in cols}
    assert {c: hidden["L1"][c] for c in cols} == {
        "views_7d": 1,
        "clicks_7d": 1,
        "add_to_cart_7d": 1,
        "favorites_current": 1,
        "ctr_7d": 0.5,
    }


# ---- Task 3: als_interactions@v4 ----

import json
from pathlib import Path

from test_consent_filter import STAMP, add_consent
from test_materialize import ev

from featurestore import cli

G = (True, 1)


def _als(dirs, env):
    from conftest import ROOT

    registered = {(x.name, x.version) for x in registry.load_datasets(ROOT / "registry")}
    assert ("als_interactions", 4) in registered
    assert cli.main(["dataset"], env=env) == 0
    base = dirs[1] / "datasets" / "als_interactions" / "v4" / f"as_of={STAMP}"
    table = pq.read_table(f"{base}.parquet")
    rows = {(r["user_key"], r["listing_id"]): r for r in table.to_pylist()}
    return rows, json.loads(Path(f"{base}.manifest.json").read_text())


def _anchor(user="u1"):
    """A consented view on another listing so the user is in the consent set without touching L1."""
    return ev("anchor-" + user, "view", user, "L9", h(20))


def test_als_hidden_review_adds_no_weight(dirs, env):
    """Scenario: Hidden review exclusion: a hidden positive review adds no ALS weight."""
    facts = [_rev("f1", "R1", 5, h(10), user="u1"), _hide("f2", "R1", h(5))]
    write_inputs(dirs[0], [_anchor()], facts)
    add_consent(dirs[0], {"anchor-u1": G})
    rows, _ = _als(dirs, env)
    assert ("u1", "L1") not in rows


def test_als_hidden_negative_review_not_subtracted(dirs, env):
    """Scenario: Hidden review exclusion: a hidden negative review no longer lowers a weight."""
    events = [ev("e1", "view", "u1", "L1", h(12)), ev("e2", "view", "u1", "L1", h(11))]
    facts = [_rev("f1", "R1", 1, h(10), user="u1"), _hide("f2", "R1", h(5))]
    write_inputs(dirs[0], events, facts)
    add_consent(dirs[0], {"e1": G, "e2": G})
    rows, _ = _als(dirs, env)
    assert (rows[("u1", "L1")]["weight"], rows[("u1", "L1")]["interactions"]) == (2.0, 2)


def test_als_visible_sibling_review_counts(dirs, env):
    """Scenario: Hidden review exclusion: a visible earlier review of the same listing still counts."""
    facts = [
        _rev("f1", "R1", 5, h(10), user="u1"),
        _rev("f2", "R2", 1, h(8), user="u1"),
        _hide("f3", "R2", h(5)),
    ]
    write_inputs(dirs[0], [_anchor()], facts)
    add_consent(dirs[0], {"anchor-u1": G})
    rows, _ = _als(dirs, env)
    assert (rows[("u1", "L1")]["weight"], rows[("u1", "L1")]["interactions"]) == (2.0, 1)


def test_als_hide_after_as_of_not_applied(dirs, env):
    """Scenario: Hidden review exclusion: a hide recorded after AS_OF is not applied to a dataset."""
    late = AS_OF + timedelta(hours=3)
    facts = [_rev("f1", "R1", 5, h(10), user="u1"), _hide("f2", "R1", h(5), ing=late)]
    write_inputs(dirs[0], [_anchor()], facts)
    add_consent(dirs[0], {"anchor-u1": G})
    rows, manifest = _als(dirs, env)
    assert rows[("u1", "L1")]["weight"] == 2.0
    ds = {(x.name, x.version): x for x in registry.load_datasets(settings_registry())}
    assert manifest["definition_sha256"] == ds[("als_interactions", 4)].sha256


def settings_registry():
    from conftest import ROOT

    return ROOT / "registry"


def test_als_keeps_consent_filter(dirs, env):
    """Scenario: Hidden review exclusion: v3 keeps the consent filter."""
    events = [_anchor("u1"), ev("anchor-u2", "view", "u2", "L9", h(20))]
    facts = [
        _rev("f1", "R1", 5, h(10), user="u1"),
        _rev("f2", "R2", 5, h(10), user="u2"),
    ]
    write_inputs(dirs[0], events, facts)
    add_consent(dirs[0], {"anchor-u1": G})  # u2 has no consent
    rows, _ = _als(dirs, env)
    assert {k[0] for k in rows} == {"u1"}
    assert rows[("u1", "L1")]["weight"] == 2.0


# ---- Task 4: lock ----


def test_each_definition_has_one_locked_version():
    """Scenario: Hidden review exclusion: a replaced definition is gone."""
    from conftest import ROOT

    reg = ROOT / "registry"
    views, datasets = registry.load_registry(reg), registry.load_datasets(reg)
    registry.check_lock(reg, views, datasets)
    keys = sorted(x.key for x in [*views, *datasets])
    assert keys == sorted(registry.read_lock(reg)) == [
        "als_interactions@v4",
        "item_attributes@v1",
        "item_attributes@v2",
        "item_popularity@v3",
        "rank_training@v2",
        "user_activity@v3",
        "user_preferences@v2",
    ]
    assert len(list((reg / "sql").glob("*.sql"))) == len(keys)


def test_editing_locked_view_exits_4(dirs, env, redis, registry_copy, monkeypatch):
    """Scenario: Hidden review exclusion: editing a locked file fails with drift."""
    import dataclasses

    from featurestore.settings import Settings

    write_inputs(dirs[0], facts=[_rev("f1", "R1", 5, h(10))])
    sql = registry_copy / "sql/item_popularity_v3.sql"
    sql.write_text(sql.read_text() + "\n-- edited without a version bump\n")
    orig = Settings.from_env.__func__
    monkeypatch.setattr(
        Settings,
        "from_env",
        classmethod(lambda cls, e=None: dataclasses.replace(orig(cls, e), registry_dir=registry_copy)),
    )
    assert cli.main(["materialize"], env, redis) == 4
    assert not list(dirs[1].glob("runs/*"))


# --- task 6: README documents the new versions (documentation, no scenario) ---
import re as _re
from pathlib import Path as _Path

_README = (_Path(__file__).resolve().parent.parent / "README.md").read_text()


def _table_row(prefix):
    return [ln for ln in _README.splitlines() if ln.startswith(prefix)]


def test_readme_view_table_lists_item_popularity_task6():
    rows = _table_row("| `item_popularity@v3`")
    assert len(rows) == 1
    for feat in ("views_7d", "clicks_7d", "add_to_cart_7d", "favorites_current",
                 "review_count", "avg_rating", "ctr_7d"):
        assert feat in rows[0]
    assert "listing_id" in rows[0]


def test_readme_dataset_command_row_lists_als_task6():
    rows = _table_row("| `dataset`")
    assert len(rows) == 1
    assert "als_interactions@v4" in rows[0]


def test_readme_documents_review_id_input_task6():
    assert "review_id" in _README
    assert _re.search(r"review_id[^\n]*(nullable|null)", _README, _re.I)


def test_readme_explains_hidden_review_exclusion_task6():
    assert _re.search(r"hidden", _README, _re.I)
    assert "als_interactions@v4" in _README


# ---- review-unhide: only the latest moderation fact counts ----


def _show(i, rid, at, listing="L1", **kw):
    return {**_hide(i, rid, at, listing, **kw), "fact": "review_unhidden"}


def _both(dirs, env, settings, redis, facts):
    """(review_count, avg_rating) and the ALS weight of (u1, L1)."""
    write_inputs(dirs[0], [_anchor(), ev("e1", "view", "u1", "L1", h(20))], facts)
    add_consent(dirs[0], {"anchor-u1": G, "e1": G})
    popularity = _view(settings, redis, "item_popularity@v3")["L1"]
    rows, _ = _als(dirs, env)
    return popularity["review_count"], popularity["avg_rating"], rows[("u1", "L1")]["weight"]


REVIEW = _rev("f1", "R1", 5, h(10), user="u1")


def test_a_review_shown_again_counts(dirs, env, settings, redis):
    facts = [REVIEW, _hide("f2", "R1", h(8)), _show("f3", "R1", h(6))]
    assert _both(dirs, env, settings, redis, facts) == (1, 5.0, 3.0)


def test_a_second_hide_excludes_again(dirs, env, settings, redis):
    facts = [REVIEW, _hide("f2", "R1", h(8)), _show("f3", "R1", h(6)), _hide("f4", "R1", h(4))]
    assert _both(dirs, env, settings, redis, facts) == (0, None, 1.0)


def test_as_of_between_two_actions(dirs, env, settings, redis):
    late = AS_OF + timedelta(hours=3)
    before_show = [REVIEW, _hide("f2", "R1", h(8)), _show("f3", "R1", h(6), ing=late)]
    assert _both(dirs, env, settings, redis, before_show) == (0, None, 1.0)


def test_as_of_after_the_show_and_before_the_second_hide(dirs, env, settings, redis):
    late = AS_OF + timedelta(hours=3)
    facts = [REVIEW, _hide("f2", "R1", h(8)), _show("f3", "R1", h(6)), _hide("f4", "R1", h(4), ing=late)]
    assert _both(dirs, env, settings, redis, facts) == (1, 5.0, 3.0)


def test_equal_times_stay_hidden_and_unknown_ids_are_ignored(dirs, env, settings, redis):
    facts = [
        REVIEW,
        _hide("f2", "R1", h(8)),
        _show("f3", "R1", h(8)),
        _rev("f5", None, 3, h(9), user="u2"),
        _show("f6", "R-unknown", h(5)),
    ]
    assert _both(dirs, env, settings, redis, facts) == (1, 3.0, 1.0)
