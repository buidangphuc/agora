"""Which pipeline stages one run starts."""

import pytest

from datascience.pipeline import stages

ORDER = ["ingest", "validate", "transform", "train", "evaluate"]


@pytest.fixture()
def started(monkeypatch):
    seen = []
    assert [name for name, _ in stages._STAGES] == ORDER
    monkeypatch.setattr(stages, "_STAGES", [(name, lambda name=name: seen.append(name)) for name in ORDER])
    monkeypatch.setattr(stages.registry, "preflight", lambda: seen.append("preflight"))
    return seen


@pytest.mark.parametrize(
    ("asked", "expected"),
    [
        ({}, ORDER),
        ({"only": "train"}, ["train"]),
        ({"frm": "train"}, ["train", "evaluate"]),
        ({"to": "transform"}, ["ingest", "validate", "transform"]),
        ({"frm": "validate", "to": "train"}, ["validate", "transform", "train"]),
        ({"frm": "evaluate"}, ["evaluate"]),
        ({"frm": "train", "to": "train"}, ["train"]),
    ],
)
def test_a_run_starts_the_asked_slice_in_order_after_the_registry_check(started, asked, expected):
    stages.run_all(**asked)
    assert started == ["preflight", *expected]


@pytest.mark.parametrize("option", ["only", "frm", "to"])
def test_an_unknown_stage_is_refused_before_any_stage_starts(started, option):
    with pytest.raises(ValueError, match="deploy"):
        stages.run_all(**{option: "deploy"})
    assert set(started) <= {"preflight"}


@pytest.mark.parametrize("asked", [{}, {"only": "train"}])
def test_an_unreachable_registry_starts_no_stage(started, monkeypatch, asked):
    def down():
        raise ConnectionError("registry down")

    monkeypatch.setattr(stages.registry, "preflight", down)
    with pytest.raises(ConnectionError, match="registry down"):
        stages.run_all(**asked)
    assert started == []


def test_a_failed_stage_stops_the_later_stages(started, monkeypatch):
    def refuse():
        raise ValueError("bad rows")

    patched = [(name, refuse if name == "validate" else fn) for name, fn in stages._STAGES]
    monkeypatch.setattr(stages, "_STAGES", patched)
    with pytest.raises(ValueError, match="bad rows"):
        stages.run_all()
    assert started == ["preflight", "ingest"]
