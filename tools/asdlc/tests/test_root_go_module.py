"""One root Go module (ADR-0023): the shared packages and every Go unit."""
from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

import pytest
import yaml

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import units  # noqa: E402

REAL = units.load(ROOT)
MODULE = "github.com/buidangphuc/agora"
RELEASED_SDK = f"{MODULE}/platform-core/packages/go-sdk"
SHARED = REAL.path("go-sdk")
CONTRACTS = REAL.path("proto")
GO_UNITS = [u.path for u in REAL.of_kind("go")]
OWN_IMAGE = [REAL.path("analytics")]
SHARED_IMAGE = [path for path in GO_UNITS if path not in OWN_IMAGE]
RECIPE = f"{REAL.path('go-image')}/go.Dockerfile"
MIGRATIONS = f"{REAL.path('go-image')}/migrations.Dockerfile"
SERVICES = yaml.safe_load((ROOT / units.COMPOSE).read_text(encoding="utf-8"))["services"]


def tracked(*patterns: str) -> list[str]:
    out = subprocess.run(["git", "ls-files", *patterns], cwd=ROOT, check=True, capture_output=True, text=True)
    return [line for line in out.stdout.splitlines() if (ROOT / line).is_file()]


def go_sources(folder: str) -> str:
    return "\n".join((ROOT / f).read_text(encoding="utf-8") for f in tracked(f"{folder}/*.go"))


def test_the_root_module_holds_the_shared_packages_without_a_module_of_their_own():
    lines = (ROOT / "go.mod").read_text(encoding="utf-8").splitlines()
    assert lines[0] == f"module {MODULE}"
    assert not [line for line in lines if line.startswith("replace") or RELEASED_SDK in line]
    assert "\tgithub.com/golangci/golangci-lint/v2/cmd/golangci-lint" in [line.replace("tool ", "\t") for line in lines]
    modules = [f for f in tracked("*go.mod", "*go.sum", "*go.work") if not f.startswith("tools/asdlc/tests/")]
    assert modules == ["go.mod", "go.sum"]


@pytest.mark.parametrize("path", [SHARED, *GO_UNITS])
def test_code_of_the_root_module_uses_the_shared_packages_from_source(path):
    source = go_sources(path)
    assert RELEASED_SDK not in source
    assert f"{MODULE}/packages/go/pkg/" in source
    assert tracked(f"{path}/buf.gen*.yaml", f"{path}/third_party/*") == []
    assert tracked(f"{path}/Dockerfile") == ([f"{path}/Dockerfile"] if path in OWN_IMAGE else [])


@pytest.mark.parametrize("path", SHARED_IMAGE)
def test_a_unit_of_the_root_module_is_built_by_the_shared_dockerfile(path):
    builds = [s["build"] for s in SERVICES.values() if s.get("build") and (s["build"].get("args") or {}).get("UNIT") == path]
    assert builds == [{"context": ".", "dockerfile": RECIPE, "args": {"UNIT": path}}]
    plan = subprocess.run(["make", "-n", "docker", f"UNIT={path}"], cwd=ROOT, capture_output=True, text=True)
    assert plan.stdout.splitlines()[-1].endswith(f"-f {RECIPE} --build-arg UNIT={path} .")


@pytest.mark.parametrize("path", OWN_IMAGE)
def test_a_unit_with_cgo_is_built_by_its_own_dockerfile_from_the_root(path):
    builds = [s["build"] for s in SERVICES.values() if s.get("build") and s["build"].get("dockerfile") == f"{path}/Dockerfile"]
    assert builds and all(b == {"context": ".", "dockerfile": f"{path}/Dockerfile"} for b in builds)
    plan = subprocess.run(["make", "-n", "docker", f"UNIT={path}"], cwd=ROOT, capture_output=True, text=True)
    assert plan.stdout.splitlines()[-1].endswith(f"-f {path}/Dockerfile .")


def test_every_service_of_a_go_image_starts_a_command_of_its_unit():
    built = {s["image"]: (s["build"].get("args") or {}).get("UNIT") or s["build"]["dockerfile"].removesuffix("/Dockerfile")
             for s in SERVICES.values() if s.get("build") and s["build"].get("dockerfile", "").startswith((RECIPE, *GO_UNITS))}
    assert sorted(set(built.values())) == sorted(GO_UNITS)
    for name, service in SERVICES.items():
        path = built.get(service.get("image"))
        if path:
            binary = (service.get("entrypoint") or ["/consumer" if path in OWN_IMAGE else "/server"])[0]
            assert (ROOT / path / "cmd" / binary.removeprefix("/") / "main.go").is_file(), name


@pytest.mark.parametrize(("dockerfile", "folders"), [(RECIPE, SHARED_IMAGE), *((f"{path}/Dockerfile", [path]) for path in OWN_IMAGE)])
def test_a_go_image_runs_as_non_root_on_an_allow_list_context(dockerfile, folders):
    image = ROOT / dockerfile
    stages = image.read_text(encoding="utf-8").split("\nFROM ")
    assert "USER nonroot:nonroot" in stages[-1].splitlines()
    ignore = Path(f"{image}.dockerignore").read_text(encoding="utf-8").splitlines()
    allowed = [line[1:] for line in ignore if line.startswith("!")]
    assert ignore[0] == "*"
    assert [a for a in allowed if not (ROOT / a).exists()] == []
    assert all(any(p == a or p.startswith(f"{a}/") for a in allowed) for p in ("go.mod", "go.sum", SHARED, *folders))
    assert {"**/.*", "**/node_modules"} <= set(ignore)


def test_a_migration_image_holds_the_runner_and_the_sql_of_one_context():
    build, final = (ROOT / MIGRATIONS).read_text(encoding="utf-8").split("\nFROM ")
    assert f"-o /out/migrate ./{SHARED}/cmd/migrate" in build
    assert 'cp -R "./${UNIT:?}" /out/migrations ' in build
    lines = final.splitlines()
    assert [line for line in lines if line.startswith("COPY ")] == ["COPY --from=build /out/ /"]
    assert "USER nonroot:nonroot" in lines
    assert lines[-1] == 'ENTRYPOINT ["/migrate"]'
    ignore = (ROOT / f"{MIGRATIONS}.dockerignore").read_text(encoding="utf-8").splitlines()
    assert ignore[0] == "*"
    assert [line[1:] for line in ignore if line.startswith("!")] == ["go.mod", "go.sum", SHARED, "contexts/*/migrations"]


def test_a_migration_image_leaves_the_down_files_out():
    ignore = (ROOT / f"{MIGRATIONS}.dockerignore").read_text(encoding="utf-8").splitlines()
    assert "**/*.down.sql" in ignore[ignore.index("!contexts/*/migrations"):]


def test_every_migration_image_is_built_from_the_folder_of_its_context():
    folders = {str(Path(u.migrations).parent) for u in REAL.of_kind("go") if u.migrations}
    built = {s["build"]["args"]["UNIT"]: s["image"] for s in SERVICES.values()
             if s.get("build") and s["build"].get("dockerfile") == MIGRATIONS}
    assert built == {f: f"agora-{f.split('/')[1]}-migrations:local" for f in folders}


def test_a_build_without_a_unit_fails(tmp_path):
    text = (ROOT / RECIPE).read_text(encoding="utf-8").replace("\\\n", " ")
    command = re.sub(r"--mount=\S+", "", re.search(r"(?m)^RUN (.*go build.*)$", text)[1]).replace("/out", str(tmp_path / "out"))
    (tmp_path / "go").write_text("#!/bin/sh\n")
    (tmp_path / "go").chmod(0o755)
    path = f"{tmp_path}:/usr/bin:/bin"
    built = subprocess.run(["sh", "-c", command], env={"PATH": path, "UNIT": "contexts/audit/audit"}, capture_output=True, text=True)
    assert built.returncode == 0, built.stderr
    refused = subprocess.run(["sh", "-c", command], env={"PATH": path}, capture_output=True, text=True)
    assert refused.returncode != 0
    assert "UNIT" in refused.stderr


def test_the_root_module_lists_only_the_shared_packages_the_units_and_the_contract():
    out = subprocess.run(["go", "list", "-e", "./..."], cwd=ROOT, capture_output=True, text=True, timeout=120)
    assert out.returncode == 0, out.stderr
    packages = [p.removeprefix(f"{MODULE}/") for p in out.stdout.splitlines()]
    assert f"{SHARED}/pkg/config" in packages
    allowed = tuple(f"{p}/" for p in (SHARED, CONTRACTS, *GO_UNITS))
    assert [p for p in packages if not f"{p}/".startswith(allowed)] == []
    assert [p for p in GO_UNITS if not any(q.startswith(f"{p}/") for q in packages)] == []


def test_one_template_generates_the_shared_stubs_from_the_contract_source():
    template = yaml.safe_load((ROOT / CONTRACTS / "buf.gen.yaml").read_text(encoding="utf-8"))
    assert "inputs" not in template
    assert template["managed"]["override"] == [{"file_option": "go_package_prefix", "value": f"{MODULE}/{SHARED}/gen"}]
    assert {str((ROOT / CONTRACTS / p["out"]).resolve()) for p in template["plugins"]} == {str(ROOT / SHARED / "gen")}
    others = [f for f in tracked("*buf.gen*.yaml") if "protocolbuffers/go" in (ROOT / f).read_text(encoding="utf-8")]
    assert others == [f"{CONTRACTS}/buf.gen.yaml"]
    assert tracked(f"{SHARED}/gen/*", f"{CONTRACTS}/gen/*") == []
