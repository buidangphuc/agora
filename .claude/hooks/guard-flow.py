#!/usr/bin/env python3
"""PreToolUse(Bash) guard of the lifecycle: docs/asdlc/README.md, "Rules by phase". Exit 2 blocks the call; an "ask" lets the owner decide."""
import json
import re
import shlex
import subprocess
import sys

NODE = "marketplace-control-plane"
PREFIXES = {"sudo", "time", "env", "exec", "command", "nohup"}
OWN_NAMESPACE = re.compile(r"^agora-[a-z0-9]+$")
CHANGES = {"annotate", "apply", "cordon", "create", "delete", "drain", "edit", "label", "patch", "replace", "scale", "set"}
RULES = "docs/asdlc/README.md, section 2a"


def without_heredocs(text):
    return re.sub(r"<<-?\s*(['\"]?)(\w+)\1(.*?)\n.*?\n\s*\2(?=\n|$)", r"\3", text, flags=re.S)


def commands(text):
    for line in without_heredocs(text).replace("\\\n", " ").split("\n"):
        lexer = shlex.shlex(line, posix=True, punctuation_chars=";&|()")
        lexer.whitespace_split, lexer.commenters = True, "#"
        words = []
        try:
            for word in lexer:
                if set(word) <= set(";&|()"):
                    yield words
                    words = []
                else:
                    words.append(word)
        except ValueError:
            pass
        yield words


def bare(words):
    while words and (words[0] in PREFIXES or re.match(r"^\w+=", words[0])):
        words = words[1:]
    return words


def node_state():
    shown = subprocess.run(["docker", "inspect", "-f", "{{.State.Running}}", NODE], capture_output=True, text=True)
    return shown.stdout.strip() if shown.returncode == 0 else ""


def value_of(words, *names):
    for i, word in enumerate(words):
        name, _, value = word.partition("=")
        if name in names:
            return value or (words[i + 1] if i + 1 < len(words) else "")
    return ""


def kubectl_change(words):
    changes = bool(CHANGES & set(words)) or {"rollout", "restart"} <= set(words)
    return words[0] == "kubectl" and changes and not any(w.startswith("--dry-run") for w in words)


def triager_change(words):
    return (kubectl_change(words) or words[0] == "helm" and words[1:2] != ["template"]
            or words[0] == "git" and words[1:2] in (["push"], ["commit"]) or any(w.endswith("deploy.py") for w in words))


def judge(words, agent):
    """(block or ask, reason) of one command, or None."""
    head = words[:3]
    if agent == "incident-triager" and triager_change(words):
        return "block", "the incident-triager only reads; propose this step to the human"
    if head == ["gh", "pr", "merge"]:
        return "ask", "Only the owner merges, one PR at a time (phase 7). Merge this one?"
    if head == ["gh", "pr", "create"] and not {"--draft", "-d"} & set(words):
        return "block", "a PR opens as a draft: add --draft (phase 7)"
    if words[0] == "git" and ("push" in words[1:] or "commit" in words[1:]) and ("--no-verify" in words or "commit" in words and "-n" in words):
        return "block", "the hooks stay on; if the owner wants to skip them, give them this command to run (phase 5)"
    if words[0] == "docker" and words[1:3] in (["system", "prune"], ["container", "prune"]) and node_state() == "false":
        return "block", f"the cluster is stopped, and prune would delete {NODE} with the data of dev and staging; run make -C infra/cluster cluster-up first (phase 9)"
    if any(w.endswith("agora_env.py") for w in words) and "e2e" in words and "--all" in words and node_state() == "true":
        return "block", "a full e2e on compose does not fit beside the cluster; run make -C infra/cluster cluster-down first, it keeps the data (phase 9)"
    if kubectl_change(words) and OWN_NAMESPACE.match(value_of(words, "-n", "--namespace")):
        return "block", "an environment changes only through infra/gitops and deploy.py; ArgoCD reverts the rest (phase 8)"
    return None


def main():
    payload = json.load(sys.stdin)
    text = (payload.get("tool_input") or {}).get("command") or ""
    found = [verdict for words in map(bare, commands(text)) if words and (verdict := judge(words, payload.get("agent_type")))]
    if blocked := [reason for kind, reason in found if kind == "block"]:
        print(f"BLOCKED: {blocked[0]}. Rules: {RULES}", file=sys.stderr)
        sys.exit(2)
    if found:
        print(json.dumps({"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "ask", "permissionDecisionReason": found[0][1]}}))


if __name__ == "__main__":
    main()
