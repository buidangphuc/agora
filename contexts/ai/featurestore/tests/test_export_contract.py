import json

import duckdb
from conftest import AS_OF, ROOT, h, write_inputs
from test_materialize import ev, fact, order

from featurestore import job, registry

GOLDEN = json.loads(
    (ROOT.parents[1] / "analytics/analytics/internal/export/testdata/export_schemas.json").read_text()
)
INPUTS = (
    "tracking_events_resolved.parquet",
    "engagement_facts.parquet",
    "order_facts.parquet",
    "listing_sellers.parquet",
)


def _columns(path):
    described = duckdb.execute(f"DESCRIBE SELECT * FROM read_parquet('{path}')").fetchall()
    return {name: kind for name, kind, *_ in described}


def _fixtures(directory):
    write_inputs(
        directory,
        [ev(f"e{n}", "view", "u1", "L1", h(n)) for n in (1, 2, 3)],
        [fact("f1", "favorite_added", "u1", h(1), listing="L1", seller="s1", review_id=None)],
        [order("o1", "u1", h(2))],
        [{"id": "L1", "at": h(5), "category": "c1", "price": 100, "status": "LISTING_STATUS_PUBLISHED"}],
    )


def test_fixture_schemas_equal_the_analytics_golden(dirs):
    _fixtures(dirs[0])
    for name in INPUTS:
        exported = GOLDEN[name]
        written = _columns(dirs[0] / name)
        assert written == {column: exported.get(column) for column in written}, name


def test_materialize_reads_files_in_the_exported_schema(dirs, settings, redis):
    _fixtures(dirs[0])
    for name in INPUTS:
        path = dirs[0] / name
        given = _columns(path)
        columns = ", ".join(
            f'"{column}"' if column in given else f'CAST(NULL AS {kind}) AS "{column}"'
            for column, kind in GOLDEN[name].items()
        )
        con = duckdb.connect()
        con.execute(f"CREATE TABLE exported AS SELECT {columns} FROM read_parquet('{path}')")
        con.execute(f"COPY exported TO '{path}' (FORMAT PARQUET)")
        con.close()
        assert _columns(path) == GOLDEN[name]

    job.materialize(settings, registry.load_registry(settings.registry_dir), redis, now=AS_OF)

    user = json.loads(redis.get("fs:user_activity:v3:u1"))
    assert (user["views_7d"], user["favorites_current"], user["paid_orders_30d"]) == (3, 1, 1)
    item = json.loads(redis.get("fs:item_popularity:v3:L1"))
    assert (item["views_7d"], item["favorites_current"]) == (3, 1)
