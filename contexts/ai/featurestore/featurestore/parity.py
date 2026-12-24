"""Online/offline parity (design D5)."""

from __future__ import annotations

import hashlib
import json
import math
from dataclasses import dataclass
from pathlib import Path

import pyarrow.parquet as pq

from featurestore.online import read_row
from featurestore.settings import ConfigError, Settings

REQUIRED_VIEWS = ("item_popularity",)
USER_ENTITY = "user_key"
MANIFEST = "manifest.json"
REFUSED_REPEAT = "refused.json"


@dataclass(frozen=True)
class RowCountRefusal:
    view: str
    version: int
    rows: int
    previous: int | None
    reason: str

    def line(self) -> str:
        previous = "none" if self.previous is None else self.previous
        return (
            f"row count refused view={self.view}@v{self.version} rows={self.rows} previous={previous} "
            f"reason={self.reason}"
        )


@dataclass(frozen=True)
class Mismatch:
    view: str
    entity: str
    feature: str
    online: object
    offline: object

    def line(self) -> str:
        return (
            f"parity mismatch view={self.view} entity={self.entity} feature={self.feature} "
            f"online={self.online} offline={self.offline}"
        )


def values_equal(a, b) -> bool:
    if (
        isinstance(a, bool)
        or isinstance(b, bool)
        or not isinstance(a, (int, float))
        or not isinstance(b, (int, float))
    ):
        return a == b
    return math.isclose(a, b, rel_tol=1e-9, abs_tol=1e-9)


def sample_ids(ids: list[str], as_of_key: str, n: int) -> list[str]:
    def h(i: str) -> str:
        return hashlib.sha256(f"{i}|{as_of_key}".encode()).hexdigest()

    return sorted(ids, key=h)[:n]


def check_view(r, view: str, version: int, rows: list[dict], as_of_key: str, n: int) -> list[Mismatch]:
    by_id = {row["entity_id"]: row for row in rows}
    out: list[Mismatch] = []
    for eid in sample_ids(list(by_id), as_of_key, n):
        offline = {k: v for k, v in by_id[eid].items() if k != "entity_id"}
        online = read_row(r, view, version, eid)
        if online is None:
            out.append(Mismatch(view, eid, "<row>", None, "present"))
            continue
        for feat, ov in offline.items():
            if feat not in online or not values_equal(online[feat], ov):
                out.append(Mismatch(view, eid, feat, online.get(feat), ov))
    return out


def latest_manifest(offline_dir: Path) -> dict:
    best = None
    runs = offline_dir / "runs"
    for p in [*runs.glob(f"*/{MANIFEST}"), *runs.glob(f"*/{REFUSED_REPEAT}")]:
        m = json.loads(p.read_text())
        k = (m["materialized_at"], p.parent.name, p.name == REFUSED_REPEAT)
        if best is None or k > best[0]:
            best = (k, m)
    if best is None:
        raise ConfigError(f"no manifest under {offline_dir / 'runs'}")
    return best[1]


def previous_manifest(offline_dir: Path, as_of: str) -> dict | None:
    """The newest run before `as_of` whose row counts were not refused."""
    manifests = [json.loads(p.read_text()) for p in (offline_dir / "runs").glob(f"*/{MANIFEST}")]
    earlier = [m for m in manifests if m["as_of"] < as_of and not m.get("row_counts_refused")]
    return max(earlier, key=lambda m: m["as_of"], default=None)


def check_row_counts(manifest: dict, previous: dict | None, max_drop_pct: int) -> list[RowCountRefusal]:
    """An item view may not be empty when required, nor lose more than `max_drop_pct` percent of its rows."""
    before = {(v["name"], v["version"]): v["rows"] for v in (previous or {}).get("views", [])}
    out: list[RowCountRefusal] = []
    for v in manifest["views"]:
        if v.get("entity") == USER_ENTITY:
            continue
        name, version, rows = v["name"], v["version"], v["rows"]
        prev = before.get((name, version))
        if rows == 0 and name in REQUIRED_VIEWS:
            out.append(RowCountRefusal(name, version, rows, prev, "required_view_empty"))
        elif prev and (prev - rows) * 100 > max_drop_pct * prev:
            out.append(
                RowCountRefusal(name, version, rows, prev, f"dropped_more_than_{max_drop_pct}_percent")
            )
    return out


def emptied_user_views(manifest: dict, previous: dict | None) -> list[str]:
    """A warning per user view that lost all its rows: every user withdrew, or the export lost a column."""
    before = {(v["name"], v["version"]): v["rows"] for v in (previous or {}).get("views", [])}
    return [
        f"{v['name']}@v{v['version']} has no rows, the previous run had {prev}"
        for v in manifest["views"]
        if v.get("entity") == USER_ENTITY
        and v["rows"] == 0
        and (prev := before.get((v["name"], v["version"])))
    ]


def row_count_refusals(settings: Settings, manifest: dict) -> list[RowCountRefusal]:
    """The refusals the run recorded, else judge its manifest by the threshold that run used."""
    recorded = manifest.get("row_count_refusals")
    if recorded:
        return [RowCountRefusal(**x) for x in recorded]
    previous = previous_manifest(settings.offline_dir, manifest["as_of"])
    max_drop = manifest.get("max_row_drop_pct", settings.max_row_drop_pct)
    return check_row_counts(manifest, previous, max_drop)


def check_manifest(r, offline_dir: Path, manifest: dict, n: int) -> list[Mismatch]:
    """A refused run published no snapshot, so it has nothing to compare."""
    out: list[Mismatch] = []
    for v in manifest["views"]:
        if v["snapshot"] is None:
            continue
        ent = v.get("entity", "entity_id")
        rows = [
            {("entity_id" if k == ent else k): val for k, val in r.items()}
            for r in pq.read_table(offline_dir / v["snapshot"]).to_pylist()
        ]
        out += check_view(r, v["name"], v["version"], rows, manifest["as_of"], n)
    return out
