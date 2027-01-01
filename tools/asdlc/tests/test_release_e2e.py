import json
import os
import subprocess
import sys
import time
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/devenv"))
import release_e2e  # noqa: E402

DOCS = {"growth": {"commit": "HEAD", "services": [{"name": "promotion"}, {"name": "referral"}]}}


@pytest.fixture(autouse=True)
def group(monkeypatch, tmp_path):
    monkeypatch.setattr(release_e2e, "GROUP", tmp_path / "e2e.group")
    return release_e2e.GROUP


@pytest.fixture
def runs(monkeypatch):
    seen = {"prepared": [], "calls": [], "stops": [], "codes": [], "red": ["tests/test_x.py::test_a[chromium]"]}

    def run(cmd, cwd, env, end, stop_if=None):
        if cmd[0] == "uv" or "playwright" in cmd:
            seen["prepared"].append(cmd[0] == "uv" or (*cmd[-2:], env["PLAYWRIGHT_SKIP_BROWSER_GC"]))
            return 0
        seen["calls"].append((cmd, env))
        seen["stops"].append(stop_if)
        code = seen["codes"].pop(0)
        cache = Path(next(part for part in cmd if part.startswith("cache_dir=")).partition("=")[2]) / "v/cache"
        cache.mkdir(parents=True, exist_ok=True)
        (cache / "lastfailed").write_text(json.dumps(dict.fromkeys(seen["red"], True) if code == 1 else {}))
        return code

    monkeypatch.setattr(release_e2e, "run", run)
    monkeypatch.setattr(release_e2e, "newest", lambda root, commits: "HEAD")
    monkeypatch.setattr(release_e2e, "unpack", lambda root, commit, folder: ROOT)
    monkeypatch.setattr(release_e2e, "is_ready", lambda url: True)
    monkeypatch.setattr(release_e2e, "admin_password", lambda env: "generated")
    return seen


def check(runs, *codes):
    runs["codes"] = list(codes)
    return release_e2e.check(ROOT, "staging", DOCS, {"promotion", "referral", "gateway"})


def test_the_e2e_asks_for_the_scenarios_of_the_release(runs):
    assert check(runs, 0, 5) == ""
    (first, env), (second, _) = runs["calls"]
    assert first[first.index("--release") + 1] == "promotion,referral"
    assert first[first.index("--running") + 1] == "gateway,promotion,referral"
    assert (first[first.index("-m", 3) + 1], second[second.index("-m", 3) + 1]) == ("not destructive", "destructive")
    assert (first[first.index("-n") + 1], second[second.index("-n") + 1]) == (str(release_e2e.WORKERS), "0")
    assert runs["prepared"] == [True, ("install", "chromium", "1")]
    assert env["SEED_ADMIN_PASSWORD"] == "generated" and "generated" not in " ".join(first)


def test_a_red_scenario_is_run_once_more(runs, capsys):
    assert check(runs, 1, 0, 5) == ""
    again = runs["calls"][1][0]
    assert "--last-failed" in again and again[again.index("-n") + 1] == "0"
    assert "once more: test_a[chromium]" in capsys.readouterr().out


@pytest.mark.parametrize("codes, why", [((1, 1), "test_a[chromium]"), ((0, 1, 1), "test_a[chromium]"), ((None,), "not done after 20 minutes"),
                                        ((1, None), "not done after 20 minutes"), ((5, 5), "no scenario ran"), ((4,), "pytest ended with code 4")])
def test_a_red_result_is_named(runs, codes, why):
    assert check(runs, *codes) == why


def test_only_some_red_scenarios_are_named(runs):
    runs["red"] = [f"t.py::test_{n}" for n in range(7)]
    assert check(runs, 1, 1) == "test_0, test_1, test_2, test_3, test_4 and 2 more"


def test_an_environment_that_does_not_answer_is_red(runs, monkeypatch):
    monkeypatch.setattr(release_e2e, "is_ready", lambda url: False)
    assert check(runs) == "https://api.staging.localtest.me does not answer quickly"


@pytest.mark.parametrize("fails, why", [("gateway", "does not answer quickly"), ("sync", "Python environment"), ("playwright", "browser")])
def test_an_e2e_that_could_not_start_is_told_apart_from_a_red_one(runs, monkeypatch, fails, why):
    prepare = release_e2e.run
    monkeypatch.setattr(release_e2e, "is_ready", lambda url: fails != "gateway")
    monkeypatch.setattr(release_e2e, "run", lambda cmd, *args: 1 if fails in cmd else prepare(cmd, *args))
    red = check(runs)
    assert why in red and isinstance(red, release_e2e.CouldNotRun) and runs["calls"] == []


def test_the_settings_come_from_the_environment_folder():
    given = release_e2e.settings(ROOT, "staging")
    assert given["GATEWAY_URL"] == "https://api.staging.localtest.me" and given["ADMIN_BASE_URL"] == "https://admin.staging.localtest.me"
    assert given["SHIPPING_BASE_URL"] == "https://shipping.staging.localtest.me"
    assert (given["ACCOUNT_DELETION_CANCEL_WINDOW"], given["ACCOUNT_ERASURE_SWEEP_INTERVAL"]) == ("60s", "10s")
    assert given["SSL_CERT_FILE"].endswith(".config/agora/tls/ca.crt")
    dev = release_e2e.settings(ROOT, "dev")
    assert dev["GATEWAY_URL"] == "https://api.dev.localtest.me"
    assert {name: dev[name] for names in release_e2e.e2e.WINDOWS.values() for name in names} == {
        name: given[name] for names in release_e2e.e2e.WINDOWS.values() for name in names}


def test_a_run_that_takes_too_long_ends_with_its_children(tmp_path):
    script = f"sleep 60 & echo $! > {tmp_path}/child; wait"
    before = time.monotonic()
    assert release_e2e.run(["sh", "-c", script], tmp_path, dict(os.environ), time.monotonic() + 1) is None
    assert time.monotonic() - before < 15
    child = (tmp_path / "child").read_text().strip()
    assert subprocess.run(["ps", "-o", "stat=", "-p", child], capture_output=True, text=True).stdout.strip() in ("", "Z")


@pytest.mark.parametrize("ours", [True, False])
def test_what_a_killed_run_left_behind_ends(group, monkeypatch, tmp_path, ours):
    venv = tmp_path / "venv"
    monkeypatch.setattr(release_e2e, "VENV", venv)
    left = subprocess.Popen(["sh", "-c", "sleep 60; true", str(venv) if ours else "other"], start_new_session=True)
    group.write_text(str(left.pid))
    release_e2e.end_leftover()
    try:
        assert not group.exists()
        assert (left.wait(timeout=5) if ours else left.poll()) == (-9 if ours else None)
    finally:
        release_e2e.stop(left)


def test_the_newest_commit_of_a_group_is_tested(tmp_path):
    def git(*args):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@local", *args], cwd=tmp_path, check=True, capture_output=True, text=True).stdout.strip()

    git("init", "-q")
    commits = []
    for n in range(3):
        git("commit", "-q", "--allow-empty", "-m", str(n))
        commits.append(git("rev-parse", "HEAD"))
    assert release_e2e.newest(tmp_path, [commits[1], commits[2], commits[0]]) == commits[2]


def check_until(runs, answers, *codes):
    runs["codes"], asked = list(codes), []

    def stop_if():
        asked.append(len(runs["calls"]))
        return answers.pop(0) if answers else False

    return release_e2e.check(ROOT, "dev", DOCS, {"promotion"}, stop_if), asked, stop_if


def test_only_the_parallel_stage_can_be_cut(runs):
    why, asked, stop_if = check_until(runs, [], 1, 0, 1, 0)
    assert why == "" and runs["stops"] == [stop_if, stop_if, None, None]
    assert asked == [2]


def test_a_stop_before_the_serial_stage_starts_none(runs):
    with pytest.raises(release_e2e.Stopped):
        check_until(runs, [True], 0)
    assert len(runs["calls"]) == 1


@pytest.mark.parametrize("ignores", ["", 'trap "" TERM; '])
def test_a_run_that_is_told_to_stop_ends_with_its_children(tmp_path, monkeypatch, ignores):
    assert release_e2e.POLL_SECONDS >= 5
    monkeypatch.setattr(release_e2e, "POLL_SECONDS", 0.5)
    monkeypatch.setattr(release_e2e, "TERM_SECONDS", 1)
    script = f"{ignores}sleep 60 & echo $! > {tmp_path}/child; wait"
    before = time.monotonic()
    with pytest.raises(release_e2e.Stopped):
        release_e2e.run(["sh", "-c", script], tmp_path, dict(os.environ), time.monotonic() + 30, lambda: (tmp_path / "child").exists())
    assert time.monotonic() - before < 15
    child = (tmp_path / "child").read_text().strip()
    assert subprocess.run(["ps", "-o", "stat=", "-p", child], capture_output=True, text=True).stdout.strip() in ("", "Z")


def test_a_run_that_is_not_told_to_stop_keeps_its_limit(tmp_path, monkeypatch):
    monkeypatch.setattr(release_e2e, "POLL_SECONDS", 0.2)
    asked = []
    assert release_e2e.run(["sh", "-c", "sleep 60"], tmp_path, dict(os.environ), time.monotonic() + 1, lambda: asked.append(1)) is None
    assert asked
