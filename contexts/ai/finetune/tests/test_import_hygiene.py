"""Scenarios: the unported serving half, its commands and the removed local registry / gate modules are gone."""

import importlib.util

import pytest

from datascience.cli import build_parser

REMOVED = (
    "datascience.serve",
    "datascience.package",
    "datascience.optimize",
    "datascience.serve_analyzer",
    "datascience.registry.base",
    "datascience.registry.local",
    "datascience.registry.s3",
    "datascience.registry.stages",
    "datascience.gate",
)

@pytest.mark.parametrize("module", REMOVED)
def test_removed_modules_are_gone(module):
    # Scenario: The serving half is gone
    # Scenario: Both register sites write to the registry at runtime (no local registry or gate remains)
    try:
        spec = importlib.util.find_spec(module)
    except ModuleNotFoundError:  # parent package removed as well
        spec = None
    assert spec is None


@pytest.mark.parametrize("command", ["optimize", "package", "serve", "deploy", "analyze"])
def test_serving_commands_are_gone(command, capsys):
    # Scenario: The serving commands are gone
    with pytest.raises(SystemExit) as refused:
        build_parser().parse_args([command])
    assert refused.value.code == 2
    assert "invalid choice" in capsys.readouterr().err
