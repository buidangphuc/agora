"""params.yaml is refused before any stage runs."""

import copy

import pytest
import yaml

from datascience.config.configuration import ConfigurationManager
from datascience.constants import paths

SHIPPED = yaml.safe_load(paths.PARAMS_FILE.read_text())
SECTIONS = ["ingestion", "data", "model", "task", "finetune", "training", "metrics", "tracking", "registry"]


@pytest.fixture()
def load(tmp_path, monkeypatch):
    monkeypatch.setattr(paths, "ensure_dirs", lambda: None)

    def _load(params):
        file = tmp_path / "params.yaml"
        file.write_text(yaml.safe_dump(params))
        return ConfigurationManager(params_filepath=file)

    return _load


def _with(section, **values):
    params = copy.deepcopy(SHIPPED)
    params[section].update(values)
    return params


@pytest.mark.parametrize("section", SECTIONS)
def test_a_missing_section_is_named(load, section):
    params = copy.deepcopy(SHIPPED)
    del params[section]
    with pytest.raises(ValueError, match=rf"missing sections: \['{section}'\]"):
        load(params)


@pytest.mark.parametrize(
    ("params", "message"),
    [
        pytest.param(_with("data", val_size=0), "val_size and test_size", id="no validation split"),
        pytest.param(_with("data", val_size=1), "val_size and test_size", id="validation split takes all"),
        pytest.param(_with("data", test_size=0), "val_size and test_size", id="no test split"),
        pytest.param(_with("data", val_size=0.5, test_size=0.5), "val_size and test_size", id="nothing to train on"),
        pytest.param(_with("metrics", compute=["macro_f1", "f1"]), r"unknown metrics \{'f1'\}", id="unknown metric"),
        pytest.param(
            _with("metrics", compute=["accuracy"], objective="macro_f1"), "metrics.objective 'macro_f1'",
            id="objective not computed",
        ),
        pytest.param(
            _with("task", prompt_template="Topic: {labels}"), r"must contain \{text\}",
            id="prompt without text",
        ),
    ],
)
def test_an_impossible_value_is_refused(load, params, message):
    with pytest.raises(ValueError, match=message):
        load(params)


def test_splits_that_leave_training_rows_are_accepted(load):
    config = load(_with("data", val_size=0.5, test_size=0.49)).transformation()
    assert (config.val_size, config.test_size) == (0.5, 0.49)


def test_a_missing_file_is_refused(tmp_path):
    with pytest.raises(FileNotFoundError, match=r"absent\.yaml"):
        ConfigurationManager(params_filepath=tmp_path / "absent.yaml")
