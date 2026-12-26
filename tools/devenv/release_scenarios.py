"""The e2e scenarios that belong to a release (plans/context-deploy/full-cluster-e2e.md).

As a pytest plugin (`-p release_scenarios`, this folder on PYTHONPATH) it runs only those, from the tree of --release-root.
"""
import re
from pathlib import Path

import pytest
import yaml

FEATURES = Path("e2e/tests/e2e/features")
LEFT_OUT = Path("e2e/not-on-the-cluster.yaml")
EDGE = "gateway"
SERVICE_KINDS = ("go", "python", "web")
LINE = re.compile(r"\s*(?:(?P<tags>@.+)|(?P<kind>Feature|Scenario(?: Outline)?):\s*(?P<title>.*?))\s*$")
CHOICE = pytest.StashKey()


def load(path):
    return yaml.load(path.read_text(encoding="utf-8"), Loader=getattr(yaml, "CSafeLoader", yaml.SafeLoader)) or {}


def scenarios(root):
    """`<feature path>::<title>` of every scenario, with its tags and those of its feature."""
    found, folder = {}, Path(root) / FEATURES
    for path in sorted(folder.rglob("*.feature")):
        tags, shared = set(), set()
        for match in filter(None, map(LINE.match, path.read_text(encoding="utf-8").splitlines())):
            if match["tags"]:
                tags |= {tag.lstrip("@") for tag in match["tags"].split()}
                continue
            if match["kind"] == "Feature":
                shared = tags
            else:
                found[f"{path.relative_to(folder).as_posix()}::{match['title']}"] = shared | tags
            tags = set()
    return found


def named_units(root):
    """The units that own a scenario or that its entries name under `services`."""
    root, units, found = Path(root), load(Path(root) / "units.yaml")["units"], {}
    for owner, unit in units.items():
        path = root / unit["path"] / "FEATURES.yaml"
        for entry in load(path).get("features", []) if path.exists() else []:
            if entry.get("status") == "automated" and entry.get("covered_by"):
                found.setdefault(entry["covered_by"], set()).update({owner, *entry.get("services", [])} & units.keys())
    return found


def left_out_by_name(root):
    path = Path(root) / LEFT_OUT
    return load(path) if path.exists() else {}


def belongs(tags, units, services):
    return "ops" not in tags and (EDGE in services or "smoke" in tags or bool(units & set(services)))


def select(root, services, running):
    """The scenarios to run for the released services, and those left out with the reason."""
    units = load(Path(root) / "units.yaml")["units"]
    if unknown := sorted(set(services) - units.keys()):
        raise ValueError(f"no unit of units.yaml: {', '.join(unknown)}")
    named, reasons = named_units(root), left_out_by_name(root)
    chosen, left_out = [], {}
    for scenario, tags in scenarios(root).items():
        needed = named.get(scenario, set())
        if not belongs(tags, needed, services):
            continue
        absent = sorted(name for name in needed - set(running) if units[name]["kind"] in SERVICE_KINDS)
        if scenario in reasons:
            left_out[scenario] = reasons[scenario]
        elif absent:
            left_out[scenario] = f"{', '.join(absent)} {'does' if len(absent) == 1 else 'do'} not run there"
        else:
            chosen.append(scenario)
    return chosen, left_out


def names(text):
    return [name.strip() for name in text.split(",") if name.strip()]


def pytest_addoption(parser):
    group = parser.getgroup("release", "scenarios of a release")
    group.addoption("--release", default="", help="released services, with commas between them; empty: every scenario")
    group.addoption("--running", default="", help="services that run in the environment, with commas between them")
    group.addoption("--release-root", help="tree with units.yaml, the FEATURES.yaml files and e2e (default: the folder above the rootdir)")


def pytest_configure(config):
    services = names(config.getoption("release"))
    if not services:
        return
    root = Path(config.getoption("release_root") or config.rootpath.parent)
    try:
        chosen, left_out = select(root, services, names(config.getoption("running")))
    except ValueError as error:
        raise pytest.UsageError(str(error)) from None
    if not chosen:
        raise pytest.UsageError(f"no scenario belongs to the release of {', '.join(services)}")
    config.stash[CHOICE] = (root, services, chosen, left_out)


def pytest_sessionstart(session):
    config = session.config
    if CHOICE not in config.stash or hasattr(config, "workerinput"):
        return
    _, services, chosen, left_out = config.stash[CHOICE]
    write = config.pluginmanager.get_plugin("terminalreporter").write_line
    write(f"release of {', '.join(services)}: {len(chosen)} scenarios, {len(left_out)} left out")
    for scenario, reason in left_out.items():
        write(f"left out: {scenario}: {reason}")


def scenario_of(item, folder):
    from pytest_bdd.scenario import scenario_wrapper_template_registry

    template = scenario_wrapper_template_registry.get(getattr(item, "obj", None))
    return template and f"{Path(template.feature.filename).resolve().relative_to(folder).as_posix()}::{template.name}"


def pytest_collection_modifyitems(config, items):
    if CHOICE not in config.stash:
        return
    root, _, chosen, _ = config.stash[CHOICE]
    folder, wanted = (root / FEATURES).resolve(), set(chosen)
    kept = [item for item in items if scenario_of(item, folder) in wanted]
    config.hook.pytest_deselected(items=[item for item in items if item not in kept])
    items[:] = kept
