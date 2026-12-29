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
DOCTOR = ROOT / "tools/asdlc/repo_doctor.py"
GHOST = "E2E_GHOST_SETTING"
COMPOSE = "infra/compose/services.yaml"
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
        (root / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy(ROOT / name, root / name)
    entries = read_map(root)
    for entry in (*entries["units"].values(), *entries["shared"].values()):
        (root / entry["path"]).mkdir(parents=True, exist_ok=True)
    gitops, compose = entries["units"]["gitops"]["path"], entries["shared"]["compose"]["path"]
    for name in (f"{gitops}/services", f"{gitops}/platform", f"{compose}/postgres-init"):
        shutil.copytree(ROOT / name, root / name)


@pytest.fixture
def workspace(tmp_path: Path) -> Path:
    copy_shared_files(tmp_path)
    clean = doctor(tmp_path)
    assert clean.returncode == 0, clean.stdout
    return tmp_path


def add_env(root: Path, service: str, entry: str) -> None:
    path = root / COMPOSE
    head, tail = path.read_text(encoding="utf-8").split(f"\n  {service}:\n", 1)
    before, after = tail.split("    environment:\n", 1)
    line = f"- {entry}" if after.lstrip().startswith("- ") else entry.replace("=", ": ", 1)
    path.write_text(f"{head}\n  {service}:\n{before}    environment:\n      {line}\n{after}", encoding="utf-8")


def add_ai_setting(root: Path, line: str) -> None:
    source = root / "contexts/ai/ai/app/core/config/orders.py"
    source.parent.mkdir(parents=True)
    source.write_text(f"class OrderSettings:\n    {line}\n", encoding="utf-8")


def edit_hook(root: Path, edited: str, python_args: str = "") -> subprocess.CompletedProcess[str]:
    (root / "tools/asdlc").mkdir(parents=True)
    for name in ("repo_doctor.py", "units.py", "unit_path.sh"):
        shutil.copy(ROOT / "tools/asdlc" / name, root / "tools/asdlc" / name)
    python = root / "e2e/.venv/bin/python"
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
        ROOT / "contexts/growth/referral", tmp_path / "contexts/growth/referral", ignore=shutil.ignore_patterns("generated"), dirs_exist_ok=True
    )
    clean = doctor(tmp_path)
    assert clean.returncode == 0, clean.stdout
    readme = tmp_path / "contexts/growth/referral/README.md"
    lines = readme.read_text(encoding="utf-8").splitlines()
    header = next(i for i, line in enumerate(lines) if line.startswith("| Variable"))
    lines.insert(header + 2, f"| `{GHOST}` | `unset` |")
    readme.write_text("\n".join(lines) + "\n", encoding="utf-8")
    run = doctor(tmp_path)
    assert run.returncode != 0, run.stdout
    assert [line for line in run.stdout.splitlines() if "referral" in line and GHOST in line]


@pytest.mark.parametrize(("dependencies", "clean"), [({"@fe-platform/net": "*"}, True), ({}, False)])
def test_readme_env_var_read_by_a_shared_package_counts_only_for_its_users(workspace, dependencies, clean):
    unit = workspace / "apps/buyer"
    (unit / "README.md").write_text(f"| `{GHOST}` | - |\n", encoding="utf-8")
    (unit / "package.json").write_text(json.dumps({"dependencies": dependencies}), encoding="utf-8")
    shared = workspace / "packages" / "web" / "net"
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
    (workspace / "contexts/ordering/order").rmdir()
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "order", CONTEXTS)


def test_features_file_outside_the_map_fails_the_doctor(workspace):
    add_unit_file(workspace, "contexts/ordering/order/nested/FEATURES.yaml", "features: []\n")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "contexts/ordering/order/nested", "FEATURES.yaml")


@pytest.mark.parametrize(
    ("change", "words"),
    [
        (lambda m: m["units"]["order"].update(port=50099), ["order", "50099"]),
        (lambda m: m["units"]["order"].update(db="ghost_db"), ["order", "ghost_db"]),
        (lambda m: m["units"]["order"].update(name="ghost"), ["order", "ghost", COMPOSE]),
        (lambda m: m["units"]["order"].update(images=["ghost"]), ["order", "ghost", COMPOSE]),
        (lambda m: m["units"]["order"].update(cluster="none"), ["order", "chart"]),
        (lambda m: m["units"]["order"].update(target_path="contexts/ghost/order"), ["order", "contexts/ghost/order"]),
        (lambda m: m["units"]["order"].update(port=50053), ["port", "50053", "twice"]),
        (lambda m: m["units"]["order"].update(specs=["auth"]), ["spec", "auth", "twice"]),
    ],
)
def test_map_that_disagrees_with_the_deployment_fails_the_doctor(workspace, change, words):
    edit_map(workspace, change)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", *words), run.stdout


@pytest.mark.parametrize(
    ("old", "new", "words"),
    [
        ('command: ["order"]', 'command: ["ghost"]', ["order-migrate", "contexts/ordering/migrations", "ghost"]),
        ("image: agora-ordering-migrations:local", "image: agora-order:local", ["order-migrate", "agora-ordering-migrations"]),
        ("order_migrator_pass@postgres:5432/order_db", "order_migrator_pass@postgres:5432/audit_db", ["order", "audit_db"]),
    ],
)
def test_a_migrate_job_that_disagrees_with_the_map_fails_the_doctor(workspace, old, new, words):
    path = workspace / COMPOSE
    text = path.read_text(encoding="utf-8")
    assert text.count(old) == 1
    path.write_text(text.replace(old, new), encoding="utf-8")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", *words), run.stdout


def test_missing_context_map_fails_the_doctor(workspace):
    (workspace / CONTEXTS).unlink()
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", CONTEXTS)


@pytest.mark.parametrize(
    ("service", "entry", "caller", "callee"),
    [
        ("chat", "UPSTREAM_PAYMENT_ADDR=payment:50056", "chat", "payment"),
        ("chat", "UPSTREAM_PAYMENT_ADDR=${PAY:-payment:50056}", "chat", "payment"),
        ("search-indexer", "UPSTREAM_ORDER_ADDR=order:50055", "search", "order"),
    ],
)
def test_undeclared_compose_upstream_fails_the_doctor(workspace, service, entry, caller, callee):
    add_env(workspace, service, entry)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", caller, callee, entry.split("=")[0])


def test_upstream_that_names_no_unit_fails_the_doctor(workspace):
    add_env(workspace, "chat", "UPSTREAM_GHOST_ADDR=team-ghost-svc:50099")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "chat", "UPSTREAM_GHOST_ADDR")


def test_undeclared_ai_compose_upstream_fails_the_doctor(workspace):
    add_env(workspace, "ai", "ASSISTANT_ORDER_ADDR=order:50055")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "ai", "order", "ASSISTANT_ORDER_ADDR")


@pytest.mark.parametrize(
    ("line", "names"),
    [
        ('ASSISTANT_ORDER_ADDR: str = "localhost:50055"', ["ASSISTANT_ORDER_ADDR"]),
        ('ASSISTANT_ORDER_ADDR: str = ""', ["ASSISTANT_ORDER_ADDR"]),
        ('ASSISTANT_ORDER_URL: str = "http://order:50055"', ["ASSISTANT_ORDER_URL", "order"]),
        ('ORDERS = os.environ.get("ASSISTANT_ORDER_URL", "http://order:50055")', ["ASSISTANT_ORDER_URL", "order"]),
        ('ASSISTANT_LISTING_ADDR: str = "order:50055"', ["ASSISTANT_LISTING_ADDR", "order"]),
    ],
)
def test_undeclared_ai_code_upstream_fails_the_doctor(workspace, line, names):
    add_ai_setting(workspace, line)
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert len(lines_with(run, "❌", "ai", CONTEXTS, *names)) == 1, run.stdout


@pytest.mark.parametrize(
    "line",
    ['METRICS_ADDR: str = ":9464"', 'DOCS_URL: str = "https://example.com"', 'RECS_SEARCH_ADDR: str = "search:50052"'],
)
def test_ai_setting_that_calls_no_undeclared_unit_passes_the_doctor(workspace, line):
    add_ai_setting(workspace, line)
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout


def test_declared_call_nobody_uses_is_reported(workspace):
    edit_map(workspace, lambda m: m["units"]["referral"]["calls"].update(search=["UPSTREAM_SEARCH_ADDR"]))
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout
    assert lines_with(run, "⚠️", "referral", "search", "UPSTREAM_SEARCH_ADDR")


@pytest.mark.parametrize(
    "change",
    [
        lambda m: m["units"]["referral"].update(calls={"team-ghost": ["UPSTREAM_GHOST_ADDR"]}),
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
    path.write_text(path.read_text(encoding="utf-8").replace("\nunits:\n", "\nunits:\n  order: {}\n"), encoding="utf-8")
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "order", "twice")


def test_spec_mapping_without_a_spec_fails_the_doctor(workspace):
    shutil.copytree(ROOT / "openspec/specs", workspace / "openspec/specs")
    edit_map(workspace, lambda m: m["units"]["order"]["specs"].append("ghost-spec"))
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


def test_edit_hook_says_that_it_did_not_run_without_pyyaml(workspace):
    run = edit_hook(workspace, COMPOSE, python_args="-S")
    assert (run.returncode, run.stdout) == (1, "")
    assert "repo-doctor did not run" in run.stderr and "make -C e2e install" in run.stderr


def add_unit_file(root: Path, name: str, text: str) -> None:
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def test_proto_file_outside_the_source_fails_the_doctor(workspace):
    add_unit_file(workspace, "contracts/platform/order/v1/order.proto", 'syntax = "proto3";\n')
    add_unit_file(workspace, "contexts/ai/ai/.venv/lib/google/any.proto", 'syntax = "proto3";\n')
    add_unit_file(workspace, "apps/buyer/node_modules/google/any.proto", 'syntax = "proto3";\n')
    clean = doctor(workspace)
    assert clean.returncode == 0, clean.stdout
    add_unit_file(workspace, "contexts/ordering/order/proto/platform/order/v1/order.proto", 'syntax = "proto3";\n')
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "contexts/ordering/order/proto/platform/order/v1/order.proto", "contracts")


@pytest.mark.parametrize("name", ["buf.gen.yaml", "buf.gen.local.yaml"])
def test_codegen_input_that_is_not_the_source_fails_the_doctor(workspace, name):
    source = "version: v2\ninputs:\n  - directory: ../../../contracts\n"
    add_unit_file(workspace, f"contexts/growth/referral/{name}", source)
    clean = doctor(workspace)
    assert clean.returncode == 0, clean.stdout
    for other in (source.replace("../../../contracts", "proto"), "version: v2\n"):
        add_unit_file(workspace, f"contexts/growth/referral/{name}", other)
        run = doctor(workspace)
        assert run.returncode != 0, run.stdout
        assert lines_with(run, "❌", f"contexts/growth/referral/{name}", "contracts")


def test_real_workspace_has_one_proto_source():
    run = doctor(ROOT)
    assert run.returncode == 0, run.stdout
    assert not lines_with(run, "contracts"), run.stdout


def add_compose_file(root: Path, name: str, services: dict) -> None:
    path = root / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(yaml.safe_dump({"services": services}), encoding="utf-8")


INFRA_COMPOSE = "infra/compose/infra.yaml"


@pytest.mark.parametrize(
    ("name", "ports"),
    [
        (INFRA_COMPOSE, ["3001:3000"]),
        (INFRA_COMPOSE, ["127.0.0.1:3001:3000/tcp"]),
        (INFRA_COMPOSE, ["${GRAFANA_PORT:-3001}:3000"]),
        (INFRA_COMPOSE, ["3000-3001:3000-3001"]),
        (INFRA_COMPOSE, [{"published": 3001, "target": 3000}]),
        ("e2e/compose/some.override.yaml", ["3001:3000"]),
    ],
)
def test_a_host_port_published_twice_fails_the_doctor(workspace, name, ports):
    add_compose_file(workspace, name, {"grafana": {"profiles": ["observability"], "ports": ports}})
    run = doctor(workspace)
    assert run.returncode != 0, run.stdout
    assert lines_with(run, "❌", "3001", "grafana", "seller"), run.stdout


def test_an_overlay_may_repeat_the_port_of_its_own_service(workspace):
    add_compose_file(workspace, "e2e/compose/some.override.yaml", {"seller": {"ports": ["3001:3001"]}})
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout


def test_container_only_and_udp_ports_do_not_collide(workspace):
    add_compose_file(workspace, INFRA_COMPOSE, {"grafana": {"ports": ["3001", "3001:3001/udp"]}})
    run = doctor(workspace)
    assert run.returncode == 0, run.stdout


@pytest.mark.parametrize("imported", ["in the app", "in a shared package"])
@pytest.mark.parametrize("missing", ["Dockerfile", "Dockerfile.dockerignore", None])
def test_an_app_image_gets_the_contract_files_that_its_code_imports(workspace, imported, missing):
    app = workspace / read_map(workspace)["units"]["admin"]["path"]
    package = workspace / read_map(workspace)["units"]["web"]["path"] / "contract"
    (package / "src").mkdir(parents=True)
    (app / "src").mkdir()
    (package / "package.json").write_text('{"name": "@x/contract"}')
    (app / "package.json").write_text('{"dependencies": {"@x/contract": "*"}}')
    if imported == "in the app":
        (app / "src/a.ts").write_text('import a from "../../../contracts/units/a.json";')
    else:
        (package / "src/units.ts").write_text('import a from "../../../../contracts/units/a.json";')
        (package / "src/unused.ts").write_text('import a from "../../../../contracts/unused/a.json";')
        (app / "src/a.ts").write_text('import { a } from "@x/contract/units";')
    (app / "Dockerfile").write_text("" if missing == "Dockerfile" else "COPY contracts/units ./contracts/units\nRUN npm run build\n")
    (app / "Dockerfile.dockerignore").write_text("*\n" if missing == "Dockerfile.dockerignore" else "*\n!contracts/units\n")
    run = doctor(workspace)
    assert (run.returncode != 0) == bool(missing), run.stdout
    assert bool(lines_with(run, "❌", "contracts/units", "Dockerfile")) == bool(missing), run.stdout
    assert "contracts/unused" not in run.stdout
