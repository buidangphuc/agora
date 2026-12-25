"""A tuning variant is a sparse overlay on params.yaml."""

import copy

import pytest
import yaml

from datascience.config.configuration import ConfigurationManager
from datascience.constants import paths
from datascience.tune.loop import _deep_merge

BASE = {
    "training": {"lr": 1, "epochs": 3},
    "finetune": {"method": "full", "lora": {"r": 16}, "qat": {"scheme": "a", "bits": 8}},
    "metrics": {"compute": ["accuracy", "mcc"]},
}
VARIANTS = yaml.safe_load(paths.EXPERIMENTS_FILE.read_text())["variants"]


@pytest.mark.parametrize(
    ("override", "changed"),
    [
        pytest.param({"training": {"lr": 2}}, {"training": {"lr": 2, "epochs": 3}}, id="one key of a section"),
        pytest.param(
            {"finetune": {"qat": {"scheme": "b"}}},
            {"finetune": {"method": "full", "lora": {"r": 16}, "qat": {"scheme": "b", "bits": 8}}},
            id="one key two levels down",
        ),
        pytest.param({"training": 5}, {"training": 5}, id="a value replaces a section"),
        pytest.param(
            {"metrics": {"compute": {"f1": True}}}, {"metrics": {"compute": {"f1": True}}},
            id="a section replaces a value",
        ),
        pytest.param({"metrics": {"compute": ["mcc"]}}, {"metrics": {"compute": ["mcc"]}}, id="a list is replaced"),
        pytest.param({}, {}, id="empty override"),
        pytest.param(None, {}, id="no override"),
    ],
)
def test_a_variant_changes_only_the_keys_it_names(override, changed):
    base = copy.deepcopy(BASE)
    assert _deep_merge(base, override) == {**BASE, **changed}
    assert base == BASE


@pytest.mark.parametrize("variant", VARIANTS, ids=lambda v: v["name"])
def test_each_shipped_variant_gives_a_valid_config(variant, tmp_path, monkeypatch):
    monkeypatch.setattr(paths, "ensure_dirs", lambda: None)
    override = {k: v for k, v in variant.items() if k != "name"}
    shipped = yaml.safe_load(paths.PARAMS_FILE.read_text())
    config = tmp_path / "config.yaml"
    config.write_text(yaml.safe_dump(_deep_merge(shipped, override)))

    trainer = ConfigurationManager(params_filepath=config).trainer()

    assert trainer.finetune.method == override.get("finetune", shipped["finetune"])["method"]
    assert trainer.lr == override.get("training", shipped["training"])["lr"]
    kept = shipped["training"]
    assert (trainer.epochs, trainer.seed, trainer.train_batch_size) == (
        kept["epochs"], kept["seed"], kept["train_batch_size"],
    )
