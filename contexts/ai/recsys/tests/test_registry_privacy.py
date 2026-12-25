from __future__ import annotations

import logging
import re
from dataclasses import dataclass, field
from datetime import datetime, timedelta, timezone

from recsys import registry_client as rc
from tests.dataset_fixture import write_dataset
from tests.fakes import FakeQdrantClient, FakeRedis
from tests.pipeline_fixture import (
    ALS,
    TWO_TOWER,
    cold_item_features,
    newest,
    outcome,
    registered_models,
    run_main,
    seed_weak,
    settings,
    versions,
)

USERS = [f"u-{i:04d}" for i in range(1, 51)]


@dataclass
class Scan:
    pattern: re.Pattern
    hits: set[tuple[str, str]] = field(default_factory=set)
    artifacts: list[str] = field(default_factory=list)
    runs: int = 0

    def check(self, where: str, *texts: object) -> None:
        for text in texts:
            self.hits |= {(where, key) for key in self.pattern.findall(str(text))}


def _artifacts(client, run_id: str, path: str | None = None):
    for entry in client.list_artifacts(run_id, path):
        if entry.is_dir:
            yield from _artifacts(client, run_id, entry.path)
        else:
            yield entry.path


def scan_registry(reg, download_dir, keys=tuple(USERS)) -> Scan:
    scan = Scan(re.compile("|".join(re.escape(k) for k in keys)))
    experiments = [e.experiment_id for e in reg.client.search_experiments()]
    for run in reg.client.search_runs(experiments):
        scan.runs += 1
        scan.check("run_name", run.info.run_name)
        scan.check("param", *run.data.params.items())
        scan.check("metric", *run.data.metrics)
        scan.check("run_tag", *run.data.tags.items())
        target = download_dir / run.info.run_id
        target.mkdir(parents=True)
        for path in _artifacts(reg.client, run.info.run_id):
            scan.artifacts.append(path)
            scan.check("artifact_name", path)
            local = reg.client.download_artifacts(run.info.run_id, path, str(target))
            with open(local, "rb") as f:
                scan.check("artifact", f.read().decode("latin-1"))
    for model in reg.client.search_registered_models():
        scan.check("model", model.name, model.description, *model.tags.items(), *model.aliases.items())
        for v in versions(reg, model.name):
            version = reg.client.get_model_version(model.name, str(v))
            scan.check("version", version.description, version.source, version.run_id)
            scan.check("version_tag", *version.tags.items())
    return scan


def _rows() -> list[dict]:
    now = datetime.now(timezone.utc)
    return [
        {
            "user_key": user,
            "listing_id": f"l{listing}",
            "weight": 3.0 - rank + 0.01 * n,
            "interactions": 1,
            "last_occurred_at": now - timedelta(hours=rank + 1),
        }
        for n, user in enumerate(USERS)
        for rank, listing in enumerate("abc" if n < 25 else "def")
    ]


def test_full_run_leaves_no_user_key_in_registry_or_log(tmp_path, reg, monkeypatch, capfd, caplog):
    caplog.set_level(logging.INFO)
    write_dataset(tmp_path / "data", _rows())
    features = cold_item_features(tmp_path)
    users = tmp_path / "tt-feat" / "u" / "as_of=20261005T000000Z.parquet"
    _key_activity_by_user(users)
    seed_weak(reg, ALS, TWO_TOWER)
    cfg = settings(tmp_path / "data", "g1", reg, enable_two_tower=True, two_tower_dim=8, **features)
    redis, qdrant = FakeRedis(), FakeQdrantClient()

    code = run_main(monkeypatch, cfg, redis, qdrant)

    captured = capfd.readouterr()
    output = captured.out + captured.err + caplog.text
    assert code == 0, output[-3000:]
    for model in (ALS, TWO_TOWER):
        assert outcome(reg, model, newest(reg, model)) == "promoted"
    assert registered_models(reg) == {ALS, TWO_TOWER}
    assert all(redis.store[cfg.gen_user_key("g1", user)] for user in USERS)
    assert "g1" in output

    scan = scan_registry(reg, tmp_path / "downloads")
    scan.check("log", output)
    assert scan.runs >= 4
    assert "model/item_factors.parquet" in scan.artifacts
    assert scan.hits == set()
    assert [path for path in scan.artifacts if "user" in path.lower()] == []


def _key_activity_by_user(path) -> None:
    import pandas as pd

    from tests.pipeline_fixture import USER_COLS

    rows = [[user, 5 * n, n, 0, 0, 0, n % 2] for n, user in enumerate(USERS)]
    pd.DataFrame(rows, columns=USER_COLS).to_parquet(path, index=False)


def test_the_scan_finds_a_planted_user_key(reg, tmp_path):
    clean = reg.add_version(ALS, {"ndcg@10": 0.1})
    assert scan_registry(reg, tmp_path / "clean").hits == set()

    run_id = reg.new_run()
    reg.client.log_param(run_id, "note", "u-0001")
    reg.client.log_text(run_id, "planted u-0002 here", "deep/note.txt")
    reg.client.set_model_version_tag(ALS, str(clean), "gate.reason", "planted u-0003")

    assert scan_registry(reg, tmp_path / "planted").hits == {
        ("param", "u-0001"),
        ("artifact", "u-0002"),
        ("version_tag", "u-0003"),
    }


def test_the_scan_reads_the_keys_inside_a_parquet_artifact(reg, tmp_path):
    import pandas as pd

    run_id = rc.start_run("recsys-als-g1", {"als_rank": 8})
    frame = tmp_path / "leak.parquet"
    pd.DataFrame({"id": USERS, "x": [0.5] * len(USERS)}).to_parquet(frame, index=False)
    reg.client.log_artifact(run_id, str(frame), "model")

    assert {key for where, key in scan_registry(reg, tmp_path / "dl").hits if where == "artifact"} >= {
        USERS[0],
        USERS[-1],
    }
