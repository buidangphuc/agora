from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
DOCTOR = ROOT / "scripts/repo_doctor.py"
GHOST = "E2E_GHOST_SETTING"
COMPOSE = "docker-compose.services.yaml"
CONTEXTS = "units.yaml"
HOOK = ROOT / ".claude/hooks/drift-check.sh"


def doctor(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(DOCTOR), "--root", str(root)], capture_output=True, text=True, timeout=300
    )


def read_map(root: Path) -> dict:
    return yaml.safe_load((root / CONTEXTS).read_text(encoding="utf-8"))


def edit_map(root: Path, change) -> None:
    data = read_map(root)
    change(data)
    (root / CONTEXTS).write_text(yaml.safe_dump(data, sort_keys=False), encoding="utf-8")


def copy_shared_files(root: Path) -> None:
    for name in (COMPOSE, "AGENTS.md", CONTEXTS):
        shutil.copy(ROOT / name, root / name)
    entries = read_map(root)
    for entry in (*entries["units"].values(), *entries["shared"].values()):
        (root / entry["path"]).mkdir(parents=True, exist_ok=True)
    gitops, compose = entries["units"]["platform-gitops"]["path"], entries["shared"]["compose"]["path"]
    for name in (f"{gitops}/services", f"{gitops}/platform", f"{compose}/postgres-init"):
        shutil.copytree(ROOT / name, root / name)


@pytest.fixture
def workspace(tmp_path: Path) -> Path:
    copy_shared_files(tmp_path)
    clean = doctor(tmp_path)
    assert clean.returncode == 0, clean.stdout
    return tmp_path


def add_env(root: Path, container: str, entry: str) -> None:
    path = root / COMPOSE
    head, tail = path.read_text(encoding="utf-8").split(f"    container_name: {container}\n", 1)
    before, after = tail.split("    environment:\n", 1)
    line = f"- {entry}" if after.lstrip().startswith("- ") else entry.replace("=", ": ", 1)
    path.write_text(
        f"{head}    container_name: {container}\n{before}    environment:\n      {line}\n{after}", encoding="utf-8"
    )


def add_ai_setting(root: Path, line: str) -> None:
    source = root / "team-ai/app/core/config/orders.py"
    source.parent.mkdir(parents=True)
    source.write_text(f"class OrderSettings:\n    {line}\n", encoding="utf-8")


def edit_hook(root: Path, edited: str, python_args: str = "") -> subprocess.CompletedProcess[str]:
    (root / "scripts").mkdir()
    for name in ("repo_doctor.py", "units.py", "unit_path.sh"):
        shutil.copy(ROOT / "scripts" / name, root / "scripts" / name)
    python = root / "platform-e2e/.venv/bin/python"
    python.parent.mkdir(parents=True)
    python.write_text(f'#!/bin/sh\nexec "{sys.executable}" {python_args} "$@"\n', encoding="utf-8")
    python.chmod(0o755)
    return subprocess.run(
        ["bash", str(HOOK)],
        input=json.dumps({"tool_input": {"file_path": str(root / edited)}}),
        env={**os.environ, "CLAUDE_PROJECT_DIR": str(root)},
        capture_output=True,
        text=True,
        timeout=300,
    )


def lines_with(run: subprocess.CompletedProcess[str], *words: str) -> list[str]:
    return [line for line in run.stdout.splitlines() if all(w in line for w in words)]


def test_readme_env_var_that_no_code_reads_fails_the_doctor(tmp_path):
    copy_shared_files(tmp_path)
    shutil.copytree(
        ROOT / "team-referral", tmp_path / "team-referral", ignore=shutil.ignore_patterns("generated"), dirs_exist_ok=True
    )
    clean = doctor(tmp_path)
    assert clean.returncode == 0, clean.stdout
    readme = tmp_path / "team-referral/README.md"
    lines = readme.read_text(encoding="utf-8").splitlines()
    header = next(i for i, line in enumerate(lines) if line.startswith("| Variable"))
    lines.insert(header + 2, f"| `{GHOST}` | `unset` |")
    readme.write_text("\n".join(lines) + "\n", encoding="utf-8")
    run = doctor(tmp_path)
    assert run.returncode != 0, run.stdout
    assert [line for line in run.stdout.splitlines() if "team-referral" in line and GHOST in line]


@pytest.mark.parametrize(("dependencies", "clean"), [({"@fe-platform/net": "*"}, True), ({}, False)])
def test_readme_env_var_read_by_a_shared_package_counts_only_for_its_users(workspace, dependencies, clean):
    unit = workspace / "team-frontend"
    (unit / "README.md").write_text(f"| `{GHOST}` | - |\n", encoding="utf-8")
    (unit / "package.json").write_text(json.dumps({"dependencies": dependencies}), encoding="utf-8")
    shared = workspace / "fe-platform" / "packages" / "net"
    (shared / "src").mkdir(parents=True)
    (shared / "package.json").write_text(json.dumps({"name": "@fe-platform/net"}), encoding="utf-8")
    (shared / "src" / "hops.ts").write_text(f"export const hops = process.env.{GHOST};\n", encoding="utf-8")
    assert (GHOST not in doctor(workspace).stdout) is clean


def test_real_workspace_documents_only_env_vars_the_code_reads():
    run = doctor(ROOT)
    assert run.returncode == 0, run.stdout
    assert "documents env var" not in run.stdout


def test_unit_without_a_context_fails_the_doctor(workspace):
    (workspace / "platform-ghost").mkdir()
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "platform-ghost", CONTEXTS)


def test_unit_without_a_directory_fails_the_doctor(workspace):
    (workspace / "team-order").rmdir()
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-order", CONTEXTS)


def test_features_file_outside_the_map_fails_the_doctor(workspace):
    add_unit_file(workspace, "team-order/nested/FEATURES.yaml", "features: []\n")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-order/nested", "FEATURES.yaml")


@pytest.mark.parametrize(
    ("change", "words"),
    [
        (lambda m: m["units"]["team-order"].update(port=50099), ["team-order", "50099"]),
        (lambda m: m["units"]["team-order"].update(db="ghost_db"), ["team-order", "ghost_db"]),
        (lambda m: m["units"]["team-order"].update(name="ghost"), ["team-order", "ghost", COMPOSE]),
        (lambda m: m["units"]["team-order"].update(images=["ghost"]), ["team-order", "ghost", COMPOSE]),
        (lambda m: m["units"]["team-order"].update(cluster="none"), ["team-order", "chart"]),
        (lambda m: m["units"]["team-order"].update(target_path="contexts/ghost/order"), ["team-order", "contexts/ghost/order"]),
        (lambda m: m["units"]["team-order"].update(port=50053), ["port", "50053", "twice"]),
        (lambda m: m["units"]["team-order"].update(specs=["auth"]), ["spec", "auth", "twice"]),
    ],
)
def test_map_that_disagrees_with_the_deployment_fails_the_doctor(workspace, change, words):
    edit_map(workspace, change)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", *words), run.stdout


def test_missing_context_map_fails_the_doctor(workspace):
    (workspace / CONTEXTS).unlink()
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", CONTEXTS)


@pytest.mark.parametrize(
    ("container", "entry", "caller", "callee"),
    [
        ("team-chat-svc", "UPSTREAM_PAYMENT_ADDR=team-payment-svc:50056", "team-chat", "team-payment"),
        ("team-chat-svc", "UPSTREAM_PAYMENT_ADDR=${PAY:-team-payment:50056}", "team-chat", "team-payment"),
        ("team-search-indexer-svc", "UPSTREAM_ORDER_ADDR=team-order-svc:50055", "team-search", "team-order"),
    ],
)
def test_undeclared_compose_upstream_fails_the_doctor(workspace, container, entry, caller, callee):
    add_env(workspace, container, entry)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", caller, callee, entry.split("=")[0])


def test_upstream_that_names_no_unit_fails_the_doctor(workspace):
    add_env(workspace, "team-chat-svc", "UPSTREAM_GHOST_ADDR=team-ghost-svc:50099")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-chat", "UPSTREAM_GHOST_ADDR")


def test_undeclared_team_ai_compose_upstream_fails_the_doctor(workspace):
    add_env(workspace, "team-ai-svc", "ASSISTANT_ORDER_ADDR=team-order-svc:50055")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-ai", "team-order", "ASSISTANT_ORDER_ADDR")


@pytest.mark.parametrize(
    ("line", "names"),
    [
        ('ASSISTANT_ORDER_ADDR: str = "localhost:50055"', ["ASSISTANT_ORDER_ADDR"]),
        ('ASSISTANT_ORDER_ADDR: str = ""', ["ASSISTANT_ORDER_ADDR"]),
        ('ASSISTANT_ORDER_URL: str = "http://team-order-svc:50055"', ["ASSISTANT_ORDER_URL", "team-order"]),
        ('ORDERS = os.environ.get("ASSISTANT_ORDER_URL", "http://team-order:50055")', ["ASSISTANT_ORDER_URL", "team-order"]),
        ('ASSISTANT_LISTING_ADDR: str = "team-order-svc:50055"', ["ASSISTANT_LISTING_ADDR", "team-order"]),
    ],
)
def test_undeclared_team_ai_code_upstream_fails_the_doctor(workspace, line, names):
    add_ai_setting(workspace, line)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert len(lines_with(run, "❌", "team-ai", CONTEXTS, *names)) == 1, run.stdout


@pytest.mark.parametrize(
    "line",
    ['METRICS_ADDR: str = ":9464"', 'DOCS_URL: str = "https://example.com"', 'RECS_SEARCH_ADDR: str = "team-search-svc:50052"'],
)
def test_team_ai_setting_that_calls_no_undeclared_unit_passes_the_doctor(workspace, line):
    add_ai_setting(workspace, line)
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout


def test_declared_call_nobody_uses_is_reported(workspace):
    edit_map(workspace, lambda m: m["units"]["team-referral"].update(calls={"team-audit": ["UPSTREAM_AUDIT_ADDR"]}))
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout
    assert lines_with(run, "⚠️", "team-referral", "team-audit", "UPSTREAM_AUDIT_ADDR")


@pytest.mark.parametrize(
    "change",
    [
        lambda m: m["units"]["team-referral"].update(calls={"team-ghost": ["UPSTREAM_GHOST_ADDR"]}),
        lambda m: m["inputs"].update({"team-ghost": ["package.json"]}),
        lambda m: m["inputs"]["go"].append("{team-ghost}/"),
    ],
)
def test_map_entry_naming_an_unknown_unit_fails_the_doctor(workspace, change):
    edit_map(workspace, change)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-ghost", CONTEXTS)


def test_unit_listed_in_two_contexts_fails_the_doctor(workspace):
    path = workspace / CONTEXTS
    path.write_text(path.read_text(encoding="utf-8").replace("\nunits:\n", "\nunits:\n  team-order: {}\n"), encoding="utf-8")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-order", "twice")


def test_spec_mapping_without_a_spec_fails_the_doctor(workspace):
    shutil.copytree(ROOT / "openspec/specs", workspace / "openspec/specs")
    edit_map(workspace, lambda m: m["units"]["team-order"]["specs"].append("ghost-spec"))
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "ghost-spec")


def test_real_workspace_matches_the_context_map():
    run = doctor(ROOT)
    assert run.returncode == 0, run.stdout
    assert not lines_with(run, CONTEXTS), run.stdout


def test_edit_hook_reports_drift_after_a_context_map_edit(workspace):
    (workspace / "platform-ghost").mkdir()
    run = edit_hook(workspace, CONTEXTS)
    assert run.returncode == 2, run.stdout + run.stderr
    assert "platform-ghost" in run.stderr


def test_edit_hook_stays_silent_without_pyyaml(workspace):
    run = edit_hook(workspace, COMPOSE, python_args="-S")
    assert (run.returncode, run.stdout, run.stderr) == (0, "", "")


def add_unit_file(root: Path, name: str, text: str) -> None:
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def test_proto_file_outside_the_source_fails_the_doctor(workspace):
    add_unit_file(workspace, "platform-core/packages/proto/platform/order/v1/order.proto", 'syntax = "proto3";\n')
    add_unit_file(workspace, "team-ai/.venv/lib/google/any.proto", 'syntax = "proto3";\n')
    add_unit_file(workspace, "team-frontend/node_modules/google/any.proto", 'syntax = "proto3";\n')
    clean = doctor(workspace)
    assert clean.returncode == 0, clean.stdout
    add_unit_file(workspace, "team-order/proto/platform/order/v1/order.proto", 'syntax = "proto3";\n')
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "team-order/proto/platform/order/v1/order.proto", "platform-core/packages/proto")


@pytest.mark.parametrize("name", ["buf.gen.yaml", "buf.gen.local.yaml"])
def test_codegen_input_that_is_not_the_source_fails_the_doctor(workspace, name):
    source = "version: v2\ninputs:\n  - directory: ../platform-core/packages/proto\n"
    add_unit_file(workspace, "team-order/generated/keep", "")
    add_unit_file(workspace, f"team-order/{name}", source)
    clean = doctor(workspace)
    assert clean.returncode == 0, clean.stdout
    for other in (source.replace("../platform-core/packages/proto", "proto"), "version: v2\n"):
        add_unit_file(workspace, f"team-order/{name}", other)
        run = doctor(workspace)
        assert run.returncode != 0, run.stdout
        assert lines_with(run, "❌", f"team-order/{name}", "platform-core/packages/proto")


def test_real_workspace_has_one_proto_source():
    run = doctor(ROOT)
    assert run.returncode == 0, run.stdout
    assert not lines_with(run, "platform-core/packages/proto"), run.stdout


def add_compose_file(root: Path, name: str, services: dict) -> None:
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump({"services": services}), encoding="utf-8")


INFRA_COMPOSE = "platform-core/infra/docker-compose.yaml"


@pytest.mark.parametrize(
    ("name", "ports"),
    [
        (INFRA_COMPOSE, ["3001:3000"]),
        (INFRA_COMPOSE, ["127.0.0.1:3001:3000/tcp"]),
        (INFRA_COMPOSE, ["${GRAFANA_PORT:-3001}:3000"]),
        (INFRA_COMPOSE, ["3000-3001:3000-3001"]),
        (INFRA_COMPOSE, [{"published": 3001, "target": 3000}]),
        ("platform-e2e/compose/some.override.yaml", ["3001:3000"]),
    ],
)
def test_a_host_port_published_twice_fails_the_doctor(workspace, name, ports):
    add_compose_file(workspace, name, {"grafana": {"profiles": ["observability"], "ports": ports}})
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "3001", "grafana", "team-frontend-seller"), run.stdout


def test_an_overlay_may_repeat_the_port_of_its_own_service(workspace):
    add_compose_file(workspace, "platform-e2e/compose/some.override.yaml", {"team-frontend-seller": {"ports": ["3001:3001"]}})
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout


def test_container_only_and_udp_ports_do_not_collide(workspace):
    add_compose_file(workspace, INFRA_COMPOSE, {"grafana": {"ports": ["3001", "3001:3001/udp"]}})
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout
