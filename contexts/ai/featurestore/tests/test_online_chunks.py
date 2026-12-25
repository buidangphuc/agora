import json

import pytest

from featurestore import online

VIEW = "user_activity"


def _keys(redis, version):
    return set(redis.scan_iter(f"fs:{VIEW}:v{version}:*"))


@pytest.mark.parametrize("count", range(6))
def test_every_row_is_written_whatever_the_chunk_edge(redis, count):
    rows = [{"entity_id": f"u{i}", "views_7d": i} for i in range(count)]
    online.write_view(redis, VIEW, 3, rows, ttl=60, meta={"rows": count}, chunk=2)

    assert _keys(redis, 3) == {f"fs:{VIEW}:v3:u{i}" for i in range(count)}
    for i in range(count):
        assert online.read_row(redis, VIEW, 3, f"u{i}") == {"views_7d": i}
        assert 0 < redis.ttl(f"fs:{VIEW}:v3:u{i}") <= 60
    assert redis.get(f"fs:{VIEW}:current") == "3"
    assert json.loads(redis.get(f"fs:{VIEW}:meta")) == {"rows": count}


@pytest.mark.parametrize(("stale", "keep"), [(1000, set()), (1001, {"kept"})])
def test_every_stale_user_key_is_deleted_beyond_one_chunk(redis, stale, keep):
    redis.mset({f"fs:{VIEW}:v3:u{i}": "{}" for i in range(stale)})
    for user in keep:
        redis.set(f"fs:{VIEW}:v3:{user}", "{}")

    online.reconcile(redis, VIEW, 3, keep)

    assert _keys(redis, 3) == {f"fs:{VIEW}:v3:{user}" for user in keep}


def test_reconcile_leaves_the_keys_of_other_versions(redis):
    others = {f"fs:{VIEW}:v2:u1", f"fs:{VIEW}:v30:u1"}
    redis.mset(dict.fromkeys([*others, f"fs:{VIEW}:v3:u1"], "{}"))

    online.reconcile(redis, VIEW, 3, set())

    assert set(redis.scan_iter("fs:*")) == others
