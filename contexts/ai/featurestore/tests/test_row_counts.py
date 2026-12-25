import json

import pyarrow as pa
import pyarrow.parquet as pq
import pytest
from conftest import CONSENT_COLUMNS, DENIED, h, write_inputs

from featurestore import cli, job
from featurestore.settings import ConfigError, Settings

FIRST = {"AS_OF": "2026-10-09T12:00:00Z"}
SECOND = {"AS_OF": "2026-10-09T13:00:00Z"}
THIRD = {"AS_OF": "2026-10-09T14:00:00Z"}


def views(n, listings=10):
    return [
        {"id": f"e{i}", "type": "view", "user": f"u{i}", "listing": f"L{i % listings}", "at": h(1)}
        for i in range(n)
    ]


def seller_follow():
    return {"id": "f1", "fact": "seller_followed", "user": "u0", "seller": "S1", "at": h(1)}


def materialize(env, redis, **extra):
    return cli.main(["materialize"], {**env, **extra}, redis)


def test_an_empty_export_fails_parity(dirs, env, redis, capsys):
    write_inputs(dirs[0])
    assert materialize(env, redis) == 3
    out = capsys.readouterr().out
    assert "row count refused view=item_popularity@v3 rows=0" in out and "view=user_" not in out
    assert "parity ok" not in out


def test_one_empty_required_view_fails_parity(dirs, env, redis, capsys):
    write_inputs(dirs[0], [{**views(1)[0], "listing": None}], facts=[seller_follow()])
    assert materialize(env, redis) == 3
    out = capsys.readouterr().out
    assert "view=item_popularity@v3 rows=0" in out and "view=user_" not in out


def test_the_parity_command_refuses_a_manifest_with_an_empty_required_view(dirs, env, redis):
    write_inputs(dirs[0], views(1))
    assert materialize(env, redis) == 0
    path = next(dirs[1].glob("runs/*/manifest.json"))
    manifest = json.loads(path.read_text())
    for view in manifest["views"]:
        if view["name"] == "item_popularity":
            view["rows"] = 0
    path.write_text(json.dumps(manifest))
    assert cli.main(["parity"], env, redis) == 3


def test_a_sharp_drop_against_the_previous_manifest_fails_parity(dirs, env, redis, capsys):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(4))
    capsys.readouterr()
    assert materialize(env, redis, **SECOND) == 3
    assert "row count refused view=item_popularity@v3 rows=4 previous=10" in capsys.readouterr().out


def test_a_drop_at_the_threshold_passes(dirs, env, redis):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(5))
    assert materialize(env, redis, **SECOND) == 0


def test_a_retry_is_not_compared_with_the_refused_run(dirs, env, redis):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(2))
    assert materialize(env, redis, **SECOND) == 3
    assert materialize(env, redis, **THIRD) == 3


def test_a_raised_threshold_accepts_the_drop_and_becomes_the_baseline(dirs, env, redis):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(2))
    assert materialize(env, redis, **SECOND) == 3
    assert materialize(env, redis, **SECOND, FEATURESTORE_MAX_ROW_DROP_PCT="100") == 0
    assert materialize(env, redis, **THIRD) == 0


def test_a_listing_export_that_disappears_fails_parity(dirs, env, redis, capsys):
    write_inputs(dirs[0], views(1), listings=[{"id": "L0", "category": "c", "price": 1, "at": h(2)}])
    assert materialize(env, redis, **FIRST) == 0
    (dirs[0] / "listing_sellers.parquet").unlink()
    capsys.readouterr()
    assert materialize(env, redis, **SECOND) == 3
    assert "view=item_attributes@v2 rows=0 previous=1" in capsys.readouterr().out


def test_max_row_drop_setting(env):
    assert Settings.from_env(env).max_row_drop_pct == 50
    assert Settings.from_env({**env, "FEATURESTORE_MAX_ROW_DROP_PCT": "20"}).max_row_drop_pct == 20
    for bad in ("-1", "101", "half"):
        with pytest.raises(ConfigError):
            Settings.from_env({**env, "FEATURESTORE_MAX_ROW_DROP_PCT": bad})


def test_a_shrunken_run_that_dies_writing_its_manifest_is_not_a_baseline(dirs, env, redis, monkeypatch):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(2))

    def down(*_):
        raise OSError("volume full")

    with monkeypatch.context() as patch:
        patch.setattr(job, "write_manifest", down)
        with pytest.raises(OSError, match="volume full"):
            materialize(env, redis, **SECOND)
    assert not list(dirs[1].rglob("as_of=20261009T130000Z.parquet"))
    assert materialize(env, redis, **THIRD) == 3


def test_parity_on_an_accepted_drop_passes_with_the_default_threshold(dirs, env, redis):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(2))
    assert materialize(env, redis, **SECOND, FEATURESTORE_MAX_ROW_DROP_PCT="100") == 0
    assert cli.main(["parity"], env, redis) == 0


def test_parity_on_a_refused_drop_still_fails(dirs, env, redis):
    write_inputs(dirs[0], views(10))
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0], views(2))
    assert materialize(env, redis, **SECOND) == 3
    assert cli.main(["parity"], env, redis) == 3


def test_a_run_after_every_user_withdrew_is_accepted_and_deletes_their_keys(dirs, env, redis, capsys):
    listings = [{"id": "L0", "category": "c", "price": 1, "at": h(2)}]
    write_inputs(dirs[0], views(10, listings=1), listings=listings)
    assert materialize(env, redis, **FIRST) == 0
    users = list(redis.scan_iter("fs:user_*:v*:u*"))
    assert len(users) == 20
    denials = [
        {"id": f"d{i}", "type": "view", "user": f"u{i}", "listing": "L0", "at": h(0), "consent": DENIED}
        for i in range(10)
    ]
    write_inputs(dirs[0], views(10, listings=1) + denials, listings=listings)
    capsys.readouterr()
    assert materialize(env, redis, **SECOND) == 0
    assert "row count refused" not in capsys.readouterr().out
    assert list(redis.scan_iter("fs:user_*:v*:u*")) == []
    assert list(redis.scan_iter("fs:item_popularity:v*:L0"))
    assert cli.main(["parity"], env, redis) == 0


def without_consent_columns(table):
    return table.drop_columns(CONSENT_COLUMNS)


def without_user_keys(table):
    at = table.schema.get_field_index("user_key")
    return table.set_column(at, "user_key", pa.nulls(table.num_rows, pa.string()))


@pytest.mark.parametrize("broken", [without_consent_columns, without_user_keys])
def test_a_user_view_that_becomes_empty_is_accepted_with_a_warning(dirs, env, redis, capsys, broken):
    listings = [{"id": "L0", "category": "c", "price": 1, "at": h(2)}]
    write_inputs(dirs[0], views(10, listings=1), listings=listings)
    assert materialize(env, redis, **FIRST) == 0
    assert "has no rows" not in capsys.readouterr().err
    path = dirs[0] / "tracking_events_resolved.parquet"
    pq.write_table(broken(pq.read_table(path)), path)
    assert materialize(env, redis, **SECOND) == 0
    err = capsys.readouterr().err
    assert "warning: user_activity@v3 has no rows, the previous run had 10" in err
    assert "warning: user_preferences@v2 has no rows, the previous run had 10" in err
    assert "item_popularity" not in err
    assert list(redis.scan_iter("fs:user_*:v*:u*")) == []
