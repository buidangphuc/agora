from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
BUILD = "docker build -t agora-finetune:ci contexts/ai/finetune"


@pytest.fixture
def gate(tmp_path):
    log = tmp_path / "log"
    log.touch()
    tools = tmp_path / "bin"
    tools.mkdir()

    def run(*args: str, unit: str = "finetune", docker_exit: int = 0) -> tuple[subprocess.CompletedProcess[str], list[str]]:
        for tool in ("docker", "uv", "python", "make"):
            code = docker_exit if tool == "docker" else 0
            (tools / tool).write_text(f'#!/bin/sh\necho "{tool} $*" >> "{log}"\nexit {code}\n')
            (tools / tool).chmod(0o755)
        (tools / "python3").write_text(f'#!/bin/sh\nexec "{sys.executable}" "$@"\n')
        (tools / "python3").chmod(0o755)
        env = {**os.environ, "PATH": f"{tools}:{os.environ['PATH']}", "HOME": str(tmp_path), "TMPDIR": str(tmp_path),
               "BASE": "HEAD", "UNITS": unit}
        out = subprocess.run(["bash", "tools/asdlc/ci_local.sh", *args, "python"], cwd=ROOT, env=env, capture_output=True, text=True)
        return out, log.read_text().splitlines()

    return run


def test_docker_tools_build_the_finetune_image_after_its_tests(gate):
    out, log = gate("--docker-tools")
    assert out.returncode == 0, out.stdout + out.stderr
    assert log.count(BUILD) == 1
    assert log.index("python -m pytest tests -q") < log.index(BUILD)


def test_a_failed_finetune_build_fails_the_gate(gate):
    out, log = gate("--docker-tools", docker_exit=1)
    assert BUILD in log
    assert out.returncode == 1


@pytest.mark.parametrize(("args", "unit"), [((), "finetune"), (("--docker-tools",), "modelserve")])
def test_no_image_is_built_without_the_flag_or_for_another_unit(gate, args, unit):
    out, log = gate(*args, unit=unit)
    assert out.returncode == 0, out.stdout + out.stderr
    assert [line for line in log if line.startswith("docker build")] == []
