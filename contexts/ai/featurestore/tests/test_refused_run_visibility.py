import importlib.util
import json
import sys
from pathlib import Path
from types import SimpleNamespace

import pytest
from conftest import h, write_inputs
from test_row_counts import FIRST, SECOND, THIRD, materialize, views

from featurestore import cli, online

RECSYS = Path(__file__).resolve().parents[4] / "contexts/ai/recsys"
VIEWS = (("item_popularity", 1), ("user_activity", 2), ("item_attributes", 2))
ACCEPTED = "as_of=20261009T120000Z.parquet"


def write(dirs, n):
    listings = [{"id": f"L{i}", "category": "c", "price": 1, "at": h(2)} for i in range(n)]
    write_inputs(dirs[0], views(n, listings=n), listings=listings)


def published(out):
    return {str(p.relative_to(out)) for p in out.rglob("*") if p.is_file() and "runs" not in p.parts}


def online_state(redis):
    return {k: redis.get(k) for k in redis.scan_iter("fs:*")}


@pytest.fixture
def recsys(monkeypatch):
    if not RECSYS.exists():
        pytest.skip("platform-recsys is not checked out")
    monkeypatch.syspath_prepend(str(RECSYS))
    from recsys.load import attributes

    spec = importlib.util.spec_from_file_location("_tower_features", RECSYS / "recsys/two_tower/features.py")
    features = importlib.util.module_from_spec(spec)
    monkeypatch.setitem(sys.modules, spec.name, features)
    spec.loader.exec_module(features)

    def resolve(out):
        directories = {name: out / name / f"v{version}" for name, version in VIEWS}
        names = {
            name: Path(features.resolve_snapshot(str(directories[name]), "", name, version, "X").path).name
            for name, version in VIEWS
        }
        settings = SimpleNamespace(
            item_attributes_v2_path="", item_attributes_v2_dir=str(directories["item_attributes"])
        )
        return names, attributes.load_attributes(settings)

    return resolve


@pytest.mark.parametrize("rows", [2, 0])
def test_recsys_resolves_the_accepted_snapshot_after_a_refused_run(dirs, env, redis, recsys, rows):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    write(dirs, rows)
    assert materialize(env, redis, **SECOND) == 3
    names, attributes = recsys(dirs[1])
    assert names == {name: ACCEPTED for name, _ in VIEWS}
    assert len(attributes) == 10


def test_a_refused_run_publishes_no_file_and_no_online_key(dirs, env, redis, capsys):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    files, keys = published(dirs[1]), online_state(redis)
    write(dirs, 2)
    capsys.readouterr()
    assert materialize(env, redis, **SECOND) == 3
    assert published(dirs[1]) == files
    assert online_state(redis) == keys
    assert "materialized " not in capsys.readouterr().out
    manifest = json.loads((dirs[1] / "runs/20261009T130000Z/manifest.json").read_text())
    assert manifest["row_counts_refused"] is True
    assert all(v["snapshot"] is None for v in manifest["views"])


def test_a_first_run_that_is_refused_leaves_nothing_to_read(dirs, env, redis):
    write_inputs(dirs[0])
    assert materialize(env, redis, **FIRST) == 3
    assert published(dirs[1]) == set()
    assert online_state(redis) == {}


def test_a_refused_run_does_not_need_redis_and_is_not_a_baseline(dirs, env, redis, monkeypatch):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    write(dirs, 2)

    def down(*_):
        raise ConnectionError("redis down")

    with monkeypatch.context() as patch:
        patch.setattr(online, "reconcile", down)
        patch.setattr(online, "write_view", down)
        assert materialize(env, redis, **SECOND) == 3
    assert materialize(env, redis, **THIRD) == 3


def test_parity_repeats_the_refusal_of_the_run(dirs, env, redis, capsys):
    write(dirs, 10)
    assert materialize(env, redis, **SECOND) == 0
    write(dirs, 2)
    assert materialize(env, redis, **THIRD) == 3
    path = dirs[1] / "runs/20261009T130000Z/manifest.json"
    manifest = json.loads(path.read_text())
    for view in manifest["views"]:
        view["rows"] = 2
    path.write_text(json.dumps(manifest))
    capsys.readouterr()
    assert cli.main(["parity"], env, redis) == 3
    assert "row count refused view=user_activity@v2 rows=2 previous=10" in capsys.readouterr().out


def test_an_accepted_run_after_a_refused_one_is_published(dirs, env, redis, recsys):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    write(dirs, 2)
    assert materialize(env, redis, **SECOND) == 3
    assert materialize(env, redis, **SECOND, FEATURESTORE_MAX_ROW_DROP_PCT="100") == 0
    names, attributes = recsys(dirs[1])
    assert set(names.values()) == {"as_of=20261009T130000Z.parquet"}
    assert len(attributes) == 2
    assert redis.get("fs:user_activity:v2:u9") is None


def test_a_refused_repeat_keeps_the_accepted_manifest_as_the_baseline(dirs, env, redis, capsys):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    path = dirs[1] / "runs/20261009T120000Z/manifest.json"
    accepted = path.read_text()
    write_inputs(dirs[0])
    assert materialize(env, redis, **FIRST) == 3
    assert path.read_text() == accepted
    capsys.readouterr()
    assert cli.main(["parity"], env, redis) == 3
    assert "row count refused view=user_activity@v2 rows=0" in capsys.readouterr().out
    write(dirs, 2)
    assert materialize(env, redis, **SECOND) == 3
    assert "row count refused view=user_activity@v2 rows=2 previous=10" in capsys.readouterr().out


def test_an_accepted_repeat_clears_the_refusal_beside_its_manifest(dirs, env, redis):
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    write_inputs(dirs[0])
    assert materialize(env, redis, **FIRST) == 3
    write(dirs, 10)
    assert materialize(env, redis, **FIRST) == 0
    assert cli.main(["parity"], env, redis) == 0
    assert [p.name for p in (dirs[1] / "runs/20261009T120000Z").iterdir()] == ["manifest.json"]
