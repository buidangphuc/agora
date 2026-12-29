#!/usr/bin/env python3
"""The hook pre-push: a push to GitHub waits for the CI of the commit in the Gitea of this machine and is refused when it is red."""
import json
import re
import sys
import time
import urllib.parse
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "devenv"))
import gitea  # noqa: E402

REPO = "agora"
WORKFLOW = "ci.yaml"
APPEAR_SECONDS = 120
WAIT_SECONDS = 3600
POLL_SECONDS = 5
GREEN = ("success", "skipped")
GONE = re.compile(r"0+")
HERE = re.compile(rf"http://{gitea.LOCAL_HOST.pattern}/{gitea.USER}/{REPO}\.git")
DOCS = re.compile(r"(^|/)(README|AGENTS|CLAUDE|CHANGELOG)\.md$|(^|/)docs/.*\.md$|^plans/.*\.md$|^openspec/.*\.md$|(^|/)FEATURES\.yaml$")
CODE = re.compile(r"^(contexts|edge|apps)/.*\.(go|py|tsx?|sql)$")


def say(text):
    print(f"push: {text}", file=sys.stderr, flush=True)


def git(root, *args, check=True):
    return gitea.run(["git", *args], cwd=root, check=check).stdout.strip()


def api(path):
    url = f"http://{gitea.host()}/api/v1/repos/{gitea.USER}/{REPO}/{path}"
    request = urllib.request.Request(url, headers={"Authorization": gitea.authorization()})
    with urllib.request.urlopen(request, timeout=30) as res:
        return json.load(res)


def push_to_gitea(root, branch, commit):
    res = gitea.run(["git", "push", "-q", gitea.remote(REPO), f"+{commit}:refs/heads/{branch}"], check=False, env=gitea.git_env(), cwd=root)
    if res.returncode != 0:
        sys.exit(f"push: the push to Gitea failed (make -C infra/cluster ci-up starts it): {res.stderr.strip()}")


def find_run(commit):
    query = urllib.parse.urlencode({"head_sha": commit, "event": "push"})
    runs = [r for r in api(f"actions/runs?{query}").get("workflow_runs") or [] if Path(r["path"].split("@")[0]).name == WORKFLOW]
    return max(runs, key=lambda r: r["id"], default=None)


def wait(commit, timeout):
    start, found, shown, error = time.monotonic(), None, False, ""
    while True:
        try:
            found = find_run(commit) or found
            if found and not shown:
                shown = say(found["html_url"]) is None
            if found and found["status"] == "completed":
                return found, api(f"actions/runs/{found['id']}/jobs?limit=50").get("jobs") or []
        except (OSError, ValueError) as e:
            error = f" (last answer of Gitea: {e})"
        waited = time.monotonic() - start
        if not found and waited >= min(APPEAR_SECONDS, timeout):
            sys.exit(f"push: Gitea started no run of {WORKFLOW} for {commit[:12]}{error}")
        if waited >= timeout:
            sys.exit(f"push: no result after {timeout} s: {found['html_url']}{error}")
        time.sleep(POLL_SECONDS)


def known(commit):
    try:
        return find_run(commit)
    except (OSError, ValueError):
        return None


def proven(root, branch, commit, timeout):
    if not known(commit):
        push_to_gitea(root, branch, commit)
        say(f"{branch} at {commit[:12]} is in Gitea, waiting for {WORKFLOW}")
    found, jobs = wait(commit, timeout)
    for job in jobs:
        say(f"  {job['name']}: {job['conclusion']}")
    red = [job["name"] for job in jobs if job["conclusion"] not in GREEN]
    if red or found["conclusion"] != "success":
        say(f"red: {', '.join(red) or found['conclusion']}; nothing goes to GitHub")
        return False
    say(f"{commit[:12]} is green")
    return True


def allowed(root, commit, branch, timeout):
    if branch == "main":
        say("main changes only through a pull request")
        return False
    if git(root, "log", "-1", "--format=%s", commit).startswith("wip"):
        say("a wip commit is a backup, no CI runs; it is no PR")
        return True
    base = git(root, "merge-base", "origin/main", commit, check=False) or git(root, "hash-object", "-t", "tree", "/dev/null")
    files = [] if base == commit else git(root, "diff", "--name-only", base, commit).splitlines()
    if any(map(CODE.search, files)) and not any(f.startswith("openspec/") for f in files):
        say("note: code of a unit changed without an OpenSpec change; right only when no behaviour changes (phase 2)")
    if any(f.endswith(".sql") for f in files) or any(f.startswith(("contexts/payment/", "contexts/ordering/")) and CODE.search(f) for f in files):
        say("note: SQL or money changed; the CI starts no store, so run GO_SDK_REQUIRE_DOCKER=1 make test UNIT=<unit> yourself (phase 5)")
    return all(map(DOCS.search, files)) or proven(root, branch, commit, timeout)


def main(url, refs, root=gitea.ROOT, timeout=WAIT_SECONDS):
    if HERE.fullmatch(url):
        return 0
    green = True
    for line in refs:
        _, commit, ref, _ = line.split()
        if ref.startswith("refs/heads/") and not GONE.fullmatch(commit):
            green = allowed(root, commit, ref.removeprefix("refs/heads/"), timeout) and green
    return 0 if green else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[2] if len(sys.argv) > 2 else "", sys.stdin.read().splitlines()))
