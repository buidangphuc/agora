import json

import pytest

from featurestore.parity import check_row_counts, previous_manifest

NOON, ONE, TWO = "2026-10-09T12:00:00Z", "2026-10-09T13:00:00Z", "2026-10-09T14:00:00Z"
ELEVEN = "2026-10-09T11:00:00Z"


def view(rows, name="item_attributes", version=2):
    return {"name": name, "version": version, "entity": "listing_id", "rows": rows}


def write_runs(offline, *runs):
    for number, run in enumerate(runs):
        folder = offline / "runs" / f"r{number}"
        folder.mkdir(parents=True)
        (folder / "manifest.json").write_text(json.dumps(run))


def accepted(as_of, rows=10):
    return {"as_of": as_of, "views": [view(rows)], "row_counts_refused": False}


def test_a_backfill_is_judged_against_the_run_before_its_own_as_of(tmp_path):
    write_runs(tmp_path, accepted(TWO, 100), accepted(NOON, 10), accepted(ELEVEN, 5))
    previous = previous_manifest(tmp_path, ONE)
    assert previous == accepted(NOON, 10)
    assert check_row_counts({"views": [view(10)]}, previous, 50) == []


def test_a_run_with_only_later_runs_has_no_baseline(tmp_path):
    write_runs(tmp_path, accepted(ONE), accepted(TWO))
    assert previous_manifest(tmp_path, ONE) is None


def test_a_refused_run_is_passed_over_for_an_older_accepted_one(tmp_path):
    write_runs(tmp_path, accepted(ELEVEN), {**accepted(NOON, 1), "row_counts_refused": True})
    assert previous_manifest(tmp_path, ONE) == accepted(ELEVEN)


def test_a_manifest_that_does_not_say_refused_is_accepted(tmp_path):
    old_format = {"as_of": NOON, "views": [view(10)]}
    write_runs(tmp_path, accepted(ELEVEN), old_format)
    assert previous_manifest(tmp_path, ONE) == old_format


@pytest.mark.parametrize(
    ("before", "now", "limit", "reason"),
    [
        pytest.param(
            view(100, "item_popularity", 2), view(1, "item_popularity", 3), 50, None, id="a new version"
        ),
        pytest.param(view(100), view(50), 50, None, id="at the limit"),
        pytest.param(view(100), view(49), 50, "dropped_more_than_50_percent", id="beyond the limit"),
        pytest.param(view(100), view(99), 0, "dropped_more_than_0_percent", id="no drop allowed"),
        pytest.param(view(100), view(0), 100, None, id="every drop allowed"),
        pytest.param(None, view(0), 50, None, id="an optional view may start empty"),
        pytest.param(
            None, view(0, "item_popularity"), 50, "required_view_empty", id="a required view may not"
        ),
    ],
)
def test_a_view_is_compared_with_the_same_version_only(before, now, limit, reason):
    previous = {"views": [before]} if before else None
    refusals = check_row_counts({"views": [now]}, previous, limit)
    assert [r.reason for r in refusals] == ([reason] if reason else [])
