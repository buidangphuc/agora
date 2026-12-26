import json
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]


@pytest.fixture
def ask(tmp_path):
    def call(command, node="true", agent=None):
        docker = tmp_path / "docker"
        docker.write_text(f"#!/bin/sh\n[ -n '{node}' ] && echo {node} || exit 1\n")
        docker.chmod(0o755)
        payload = json.dumps({"tool_name": "Bash", "tool_input": {"command": command}, **({"agent_type": agent} if agent else {})})
        done = subprocess.run([sys.executable, str(ROOT / ".claude/hooks/guard-flow.py")], input=payload, capture_output=True, text=True,
                              env={"PATH": f"{tmp_path}:/usr/bin:/bin"})
        if done.returncode == 2:
            return "block", done.stderr
        assert done.returncode == 0, done.stderr
        return ("ask" if done.stdout else "allow"), done.stdout

    return call


@pytest.mark.parametrize("command, wanted", [
    ("gh pr merge 191 --merge", "ask"),
    ("cd x && gh pr merge 191", "ask"),
    ("GH_TOKEN=x gh pr merge 1", "ask"),
    ("gh pr create --title x", "block"),
    ("gh pr create --draft --title x", "allow"),
    ("git push --no-verify", "block"),
    ("git commit -n -m x", "block"),
    ("git log -n 3; git commit -m 'about --no-verify'", "allow"),
    ("kubectl -n agora-staging delete pod x", "block"),
    ("kubectl --context kind-marketplace scale deploy/x --replicas=0 --namespace=agora-dev", "block"),
    ("kubectl -n agora-staging rollout restart deploy/x", "block"),
    ("kubectl -n agora-staging get pods", "allow"),
    ("kubectl -n agora-staging rollout status deploy/x", "allow"),
    ("kubectl -n argocd annotate app x y=z", "allow"),
    ("echo 'gh pr merge 1'", "allow"),
    ("cat <<'EOF'\ngh pr merge 1\nkubectl -n agora-dev delete pod x\nEOF\nls", "allow"),
    ("echo it's fine", "allow"),
])
def test_a_command_against_the_flow_is_stopped(ask, command, wanted):
    assert ask(command)[0] == wanted


@pytest.mark.parametrize("node, wanted", [("false", "block"), ("true", "allow"), ("", "allow")])
@pytest.mark.parametrize("command", ["docker system prune -af", "docker container prune"])
def test_nothing_is_pruned_while_the_cluster_is_stopped(ask, command, node, wanted):
    assert ask(command, node)[0] == wanted


@pytest.mark.parametrize("node, wanted", [("false", "allow"), ("true", "block")])
def test_a_full_compose_run_waits_for_the_cluster_to_be_down(ask, node, wanted):
    assert ask("e2e/.venv/bin/python tools/devenv/agora_env.py e2e main --all", node)[0] == wanted
    assert ask("e2e/.venv/bin/python tools/devenv/agora_env.py e2e x a.feature", node)[0] == "allow"


@pytest.mark.parametrize("command", ["kubectl -n monitoring delete pod x", "helm upgrade x", "git push", "python tools/devenv/deploy.py dev audit"])
def test_the_incident_triager_only_reads(ask, command):
    assert ask(command, agent="incident-triager")[0] == "block"
    assert ask(command)[0] == "allow"


def test_a_reason_names_the_rules(ask):
    assert "Rules: docs/asdlc/README.md" in ask("gh pr create")[1]
    assert json.loads(ask("gh pr merge 1")[1])["hookSpecificOutput"]["permissionDecision"] == "ask"


def test_the_hooks_are_wired():
    hooks = json.loads((ROOT / ".claude/settings.json").read_text())["hooks"]
    assert any("guard-flow.py" in h["command"] for entry in hooks["PreToolUse"] if entry["matcher"] == "Bash" for h in entry["hooks"])
    assert "tools/githooks/install.sh" in hooks["SessionStart"][0]["hooks"][0]["command"]
