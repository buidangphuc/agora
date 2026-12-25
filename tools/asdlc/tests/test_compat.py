import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import compat  # noqa: E402
import deploy  # noqa: E402

UNITS = compat.units.load(ROOT)
SERVICES = {u.name for u in UNITS.of_kind(*compat.units.SERVICE_KINDS)}
SERVED = re.compile(r"(?:Register|\.add_|\.RegisterService\(.*\.)([A-Z]\w+Service)(?:Server\(|Servicer_to_server\(|_ServiceDesc)")


def git(cwd, *args):
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@local", *args]
    return subprocess.run(cmd, cwd=cwd, check=True, capture_output=True, text=True).stdout.strip()


@pytest.fixture
def repo(tmp_path):
    git(tmp_path, "init", "-q", "-b", "main")
    for package in ("audit", "chat", "common", "events", "identity", "listing", "order", "payment", "promotion", "recommendation", "referral", "sharing"):
        put(tmp_path, f"contracts/platform/{package}/v1/{package}.proto", "1")
    put(tmp_path, "units.yaml", (ROOT / "units.yaml").read_text())
    save(tmp_path)
    return tmp_path


def put(repo, path, text):
    (repo / path).parent.mkdir(parents=True, exist_ok=True)
    (repo / path).write_text(text)


def write(repo, path, text):
    put(repo, path, text)
    return save(repo)


def save(repo):
    git(repo, "add", "-A")
    git(repo, "commit", "-q", "-m", "x")
    return git(repo, "rev-parse", "HEAD")


def change(repo, package):
    return write(repo, f"contracts/platform/{package}/v1/{package}.proto", f"changed {package}")


def head(repo):
    return git(repo, "rev-parse", "HEAD")


def check(repo, moved, running, services=SERVICES):
    return compat.refusals(repo, UNITS, services, moved, running)


def pairs(found):
    return {(r.caller, r.provider, r.packages, r.add) for r in found}


def test_a_caller_before_its_provider_is_refused_and_the_provider_is_named(repo):
    old = head(repo)
    new = change(repo, "referral")
    found = check(repo, {"edge": new}, {"edge": old, "growth": old, "audit": old})
    assert pairs(found) == {("gateway", "referral", ("referral",), "growth")}
    assert str(found[0]) == f"gateway calls referral, but platform/referral differs between {new[:9]} and {old[:9]}: add growth"


def test_a_provider_before_its_caller_is_refused_and_the_caller_is_named(repo):
    old = head(repo)
    new = change(repo, "audit")
    found = check(repo, {"audit": new}, {"audit": old, "edge": old, "growth": old})
    assert pairs(found) == {("gateway", "audit", ("audit",), "edge"), *((unit, "audit", ("audit",), "growth") for unit in ("promotion", "referral"))}


def test_equal_contracts_are_accepted(repo):
    old = head(repo)
    write(repo, "contracts/platform/referral/v1/referral_test.go", "new test")
    new = write(repo, "edge/gateway/main.go", "new code")
    assert check(repo, {"edge": new}, {"edge": old, "growth": old}) == []


def test_a_change_that_no_moved_context_uses_passes(repo):
    old = head(repo)
    new = change(repo, "listing")
    assert check(repo, {"audit": new}, {"audit": old, "edge": old, "growth": old}) == []
    newer = change(repo, "referral")
    assert check(repo, {"audit": new}, {"audit": old, "edge": newer, "growth": old}) == []


def test_contexts_that_move_together_pass_at_one_commit_only(repo):
    old = head(repo)
    new = change(repo, "referral")
    running = {"edge": old, "growth": old}
    assert check(repo, {"edge": new, "growth": new}, running) == []
    found = check(repo, {"edge": new, "growth": old}, running)
    assert [(r.provider, r.add) for r in found] == [("referral", None)]
    assert str(found[0]).endswith("move edge and growth at one commit")


def test_what_does_not_run_in_the_environment_is_no_partner(repo):
    old = head(repo)
    change(repo, "referral")
    new = change(repo, "identity")
    assert check(repo, {"edge": new}, {"edge": old}) == []
    without_referral = SERVICES - {"referral"}
    assert check(repo, {"edge": new}, {"edge": old, "growth": old}, without_referral) == []


def test_a_change_of_the_common_messages_counts_for_every_provider(repo):
    old = head(repo)
    new = change(repo, "common")
    found = check(repo, {"audit": new}, {"audit": old, "edge": old})
    assert pairs(found) == {("gateway", "audit", ("common",), "edge")}


def test_every_package_of_a_provider_counts(repo):
    old = head(repo)
    new = change(repo, "sharing")
    assert pairs(check(repo, {"edge": new}, {"edge": old, "growth": old})) == {("gateway", "referral", ("sharing",), "growth")}


@pytest.mark.parametrize("missing", ["moved", "running"])
def test_a_missing_commit_is_an_error(repo, missing):
    commits = {"moved": head(repo), "running": head(repo), missing: "0123456789" * 4}
    with pytest.raises(SystemExit) as e:
        check(repo, {"edge": commits["moved"]}, {"growth": commits["running"]})
    assert str(e.value) == f"compat: commit 0123456789012345678901234567890123456789 of {'edge' if missing == 'moved' else 'growth'} has no contracts here; fetch it first"


@pytest.mark.parametrize("name", ["nowhere", "contracts", "gitops", "e2e", "web"])
def test_an_unknown_context_is_an_error(repo, name):
    for moved, running in (({name: head(repo)}, {}), ({"edge": head(repo)}, {name: head(repo)})):
        with pytest.raises(SystemExit, match=f"unknown context {name}$"):
            check(repo, moved, running)


CONTRACT = """syntax = "proto3";
// The payer.
message Pay {
  string url = 1 [default = "http://a/b"]; /* the page */
}
"""


@pytest.mark.parametrize("before, after, differs", [
    ("// The payer.", "// The payer, or nobody.", False),
    ("/* the page */", "/* the page\n     of the shop */ // new", False),
    ("  string", "\n\n    string", False),
    ("http://a/b", "http://a/c", True),
    ("= 1", "= 2", True),
    ("string url = 1", "// string url = 1", True),
])
def test_a_changed_comment_is_no_other_contract(repo, before, after, differs):
    path = "contracts/platform/referral/v1/referral.proto"
    old = write(repo, path, CONTRACT)
    new = write(repo, path, CONTRACT.replace(before, after))
    assert bool(check(repo, {"edge": new}, {"growth": old})) is differs


def test_an_added_or_deleted_file_is_another_contract(repo):
    old = head(repo)
    new = write(repo, "contracts/platform/referral/v1/more.proto", "// only a comment")
    assert check(repo, {"edge": new}, {"growth": old}) and check(repo, {"edge": old}, {"growth": new})


def test_the_calls_of_the_moved_versions_count(repo):
    old = head(repo)
    new = change(repo, "referral")
    units = yaml.safe_load((repo / "units.yaml").read_text())
    del units["units"]["gateway"]["calls"]["referral"]
    later = write(repo, "units.yaml", yaml.safe_dump(units))
    without = compat.units.load(repo)
    assert pairs(compat.refusals(repo, without, SERVICES, {"edge": new}, {"growth": old})) == {("gateway", "referral", ("referral",), "growth")}
    assert compat.refusals(repo, without, SERVICES, {"growth": old}, {"edge": later}) == []
    git(repo, "rm", "-q", "-r", "contracts/platform/referral")
    save(repo)
    assert pairs(compat.refusals(repo, without, SERVICES, {"growth": new}, {"edge": old})) == {("gateway", "referral", ("referral",), "edge")}


def test_contexts_have_the_names_of_the_release_files():
    names = {compat.context_of(UNITS, u) for u in UNITS.of_kind(*compat.units.SERVICE_KINDS)}
    assert names == set(deploy.releases(ROOT))


def test_every_package_has_the_providers_that_serve_it():
    folder = ROOT / compat.contracts(UNITS)
    served = {name: proto.relative_to(folder).parts[0] for proto in folder.rglob("*.proto") for name in re.findall(r"^service (\w+)", proto.read_text(), re.M)}
    in_code = {}
    for unit in UNITS.of_kind("go", "python"):
        for source in [*(ROOT / unit.path).rglob("*.go"), *(ROOT / unit.path / "app").rglob("*.py")]:
            if not source.name.endswith("_test.go"):
                for name in SERVED.findall(source.read_text()):
                    in_code.setdefault(served[name], set()).add(unit.id)
    in_module = {}
    for unit in UNITS.units:
        for package in compat.packages(unit, lambda package: (folder / package).is_dir()):
            in_module.setdefault(package, set()).add(unit)
    assert in_module == in_code
    assert set(in_module) | {"common", "events"} == {p.name for p in folder.iterdir() if p.is_dir()}
