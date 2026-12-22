"""materialize: compute every view as of AS_OF, judge the row counts, then publish offline + online."""

from __future__ import annotations

import json
import os
from dataclasses import asdict
from datetime import datetime, timezone
from pathlib import Path

import duckdb
import pyarrow as pa
import pyarrow.parquet as pq

from featurestore import inputs, online, parity
from featurestore.registry import View
from featurestore.settings import Settings

_PA = {"int": pa.int64(), "float": pa.float64()}


def stamp(ts: datetime) -> str:
    return ts.strftime("%Y%m%dT%H%M%SZ")


def iso(ts: datetime | None) -> str | None:
    return None if ts is None else ts.strftime("%Y-%m-%dT%H:%M:%SZ")


def compute_view(con: duckdb.DuckDBPyConnection, view: View, as_of: datetime) -> list[dict]:
    cur = con.execute(view.sql_text, {"as_of": as_of})
    cols = [d[0] for d in cur.description]
    want = {"entity_id", *view.features}
    if set(cols) != want:
        raise ValueError(f"{view.key} returns columns {sorted(cols)}, registry declares {sorted(want)}")
    rows = [dict(zip(cols, r, strict=True)) for r in cur.fetchall()]
    if view.entity == "user_key":
        rows = [r for r in rows if not str(r["entity_id"]).startswith(inputs.ERASED_PREFIX)]
    for r in rows:
        r["entity_id"] = str(r["entity_id"])
    return sorted(rows, key=lambda r: r["entity_id"])


def snapshot_path(view: View, as_of: datetime) -> str:
    return f"{view.name}/v{view.version}/as_of={stamp(as_of)}.parquet"


def write_snapshot(offline_dir: Path, view: View, as_of: datetime, rows: list[dict]) -> None:
    dest = offline_dir / snapshot_path(view, as_of)
    dest.parent.mkdir(parents=True, exist_ok=True)
    schema = pa.schema(
        [(view.entity, pa.string())] + [(k, _PA.get(t, pa.string())) for k, t in view.features.items()]
    )
    renamed = [{view.entity if k == "entity_id" else k: v for k, v in r.items()} for r in rows]
    table = pa.Table.from_pylist(renamed, schema=schema)
    tmp = dest.with_suffix(".parquet.tmp")
    pq.write_table(table, tmp)
    os.replace(tmp, dest)


def write_manifest(settings: Settings, manifest: dict) -> None:
    run_dir = settings.offline_dir / "runs" / stamp(settings.as_of)
    run_dir.mkdir(parents=True, exist_ok=True)
    mp, refused = run_dir / parity.MANIFEST, run_dir / parity.REFUSED_REPEAT
    accepted = not manifest["row_counts_refused"]
    keep = not accepted and mp.exists() and not json.loads(mp.read_text()).get("row_counts_refused")
    dest = refused if keep else mp
    tmp = dest.with_suffix(".json.tmp")
    tmp.write_text(json.dumps(manifest, indent=2))
    os.replace(tmp, dest)
    if accepted:
        refused.unlink(missing_ok=True)


def materialize(settings: Settings, views: list[View], r, now: datetime | None = None) -> dict:
    as_of = settings.as_of
    materialized_at = now or datetime.now(timezone.utc).replace(tzinfo=None, microsecond=0)
    con = inputs.connect(settings.input_dir, as_of)
    wm = inputs.watermark(con)
    meta = {"as_of": iso(as_of), "materialized_at": iso(materialized_at), "input_watermark": iso(wm)}
    entries, computed = [], {}
    for v in views:
        rows = compute_view(con, v, as_of)
        computed[v.key] = rows
        entries.append(
            {
                "name": v.name,
                "version": v.version,
                "entity": v.entity,
                "rows": len(rows),
                "definition_sha256": v.sha256,
                "snapshot": snapshot_path(v, as_of),
            }
        )
    manifest = {
        **meta,
        "views": entries,
        "inputs": inputs.input_stats(settings.input_dir),
        "max_row_drop_pct": settings.max_row_drop_pct,
    }
    refusals = parity.row_count_refusals(settings, manifest)
    manifest["row_counts_refused"] = bool(refusals)
    manifest["row_count_refusals"] = [asdict(x) for x in refusals]
    if refusals:
        for entry in entries:
            entry["snapshot"] = None
        write_manifest(settings, manifest)
        manifest["_rows"] = computed
        return manifest
    for v in views:
        write_snapshot(settings.offline_dir, v, as_of, computed[v.key])
    write_manifest(settings, manifest)
    for v in views:
        if v.entity == "user_key":
            online.reconcile(r, v.name, v.version, {x["entity_id"] for x in computed[v.key]})
    for v in views:
        online.write_view(r, v.name, v.version, computed[v.key], settings.ttl_seconds, meta)
    manifest["_rows"] = computed
    return manifest
