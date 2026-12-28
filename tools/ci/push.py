#!/usr/bin/env python3
"""Push the branch to Gitea, wait for its CI, stamp a green commit (plans/ci-box)."""
import argparse
import json
import subprocess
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
POLL_SECONDS = 5
GREEN = ("success", "skipped")


def git(root, *args):
    return gitea.run(["git", *args], cwd=root).stdout.strip()


def api(path):
    url = f"http://{gitea.host()}/api/v1/repos/{gitea.USER}/{REPO}/{path}"
    request = urllib.request.Request(url, headers={"Authorization": gitea.authorization()})
    with urllib.request.urlopen(request, timeout=30) as res:
        return json.load(res)


def current(root):
    if git(root, "status", "--porcelain"):
        sys.exit("push: the tree has changes, commit them first")
    branch = git(root, "rev-parse", "--abbrev-ref", "HEAD")
    if branch in ("main", "HEAD"):
        sys.exit("push: switch to a branch, main and a detached HEAD are not pushed")
    return branch, git(root, "rev-parse", "HEAD")


def push_to_gitea(root, branch, commit):
    res = gitea.run(["git", "push", "-q", gitea.remote(REPO), f"+{commit}:refs/heads/{branch}"], check=False, env=gitea.git_env(), cwd=root)
    if res.returncode != 0:
        sys.exit(f"push: the push to Gitea failed: {res.stderr.strip()}")


def find_run(branch, commit):
    query = urllib.parse.urlencode({"head_sha": commit, "event": "push"})
    runs = [
        r for r in api(f"actions/runs?{query}").get("workflow_runs") or []
        if Path(r["path"].split("@")[0]).name == WORKFLOW and r.get("head_branch") == branch
    ]
    return max(runs, key=lambda r: r["id"], default=None)


def wait(branch, commit, timeout):
    start, found, error = time.monotonic(), None, ""
    while True:
        try:
            found = find_run(branch, commit) or found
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


def main(argv=None, root=gitea.ROOT):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--github", action="store_true")
    parser.add_argument("--timeout", type=int, default=3600)
    args = parser.parse_args(argv)
    branch, commit = current(root)
    push_to_gitea(root, branch, commit)
    print(f"push: {branch} at {commit[:12]} is in Gitea, waiting for {WORKFLOW}", flush=True)
    found, jobs = wait(branch, commit, args.timeout)
    print(found["html_url"])
    for job in jobs:
        print(f"  {job['name']}: {job['conclusion']}")
    red = [job["name"] for job in jobs if job["conclusion"] not in GREEN]
    if red or found["conclusion"] != "success":
        print(f"push: red: {', '.join(red) or found['conclusion']}", file=sys.stderr)
        return 1
    if current(root) != (branch, commit):
        sys.exit(f"push: the checkout moved during the run, {commit[:12]} is not stamped")
    gitea.run(["bash", "tools/asdlc/gate_stamp.sh", "write", "ci", "PASS"], cwd=root)
    print(f"push: ci PASS for {commit[:12]}")
    if args.github and subprocess.call(["git", "push", "origin", branch], cwd=root) != 0:
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
