import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools/ci"))
import images  # noqa: E402

A, B = "@sha256:" + "a" * 64, "@sha256:" + "b" * 64
OUTSIDE_THE_LANE = (".gitea/", "packages/go/pkg/testkit/", "tools/devenv/gitea.py", "tools/devenv/deploy.py",
                    "tools/devenv/pipeline.py", "tools/asdlc/ci_local.sh", "infra/gitops/envs/dev/", "infra/docker/ci/")


@pytest.mark.parametrize("path,line", [
    ("x/Dockerfile", "FROM node:22-slim AS build"),
    ("x/Dockerfile", "COPY --from=ghcr.io/astral-sh/uv:0.5.4 /uv /bin/uv"),
    ("x/Dockerfile", "# syntax=docker/dockerfile:1.7"),
    ("x/compose.yaml", "    image: traefik"),
    ("x/test.go", 'const image = "redis:7.4.11-alpine"'),
    ("x/run.sh", "docker run --rm registry:2"),
])
def test_an_image_without_a_digest_is_reported(path, line):
    assert any("no digest" in p for p in images.problems({path: line}))


def test_two_versions_of_a_program_are_reported():
    found = images.problems({"a.yaml": f"image: redis:7{A}", "b.yaml": f"image: redis:8{B}"})
    assert [p for p in found if p.startswith("redis: more than one version")]


def test_one_tag_with_two_digests_is_reported():
    found = images.problems({"a.yaml": f"image: python:3.12-slim{A}", "b.yaml": f"image: python:3.12-slim{B}"})
    assert [p for p in found if p.startswith("python: more than one version")]


def test_two_names_of_a_program_are_reported():
    found = images.problems({"a.yaml": f"image: redpandadata/redpanda:v1{A}",
                             "b.go": f'x := "docker.redpanda.com/redpandadata/redpanda:v1{A}"'})
    assert [p for p in found if p.startswith("redpandadata/redpanda: more than one name")]


def test_an_allowed_variant_is_not_reported():
    assert images.problems({"a.yaml": f"image: python:3.12-slim{A}", "b.yaml": f"image: python:3.12-alpine{B}"}) == []


@pytest.mark.parametrize("path,line", [
    ("a.ts", 'import { readFile } from "node:fs";'),
    ("a.py", 'REDIS = "redis:6379"'),
    ("a.go", 'url := "postgres://x/y"'),
    ("a.yaml", "image: agora-order:local"),
    ("a.yaml", 'image: "{{ include \\"service.image\\" . }}"'),
    ("README.md", "image: redis:7"),
    ("FEATURES.yaml", "image: redis:7"),
    ("x/tests/fixtures/a.json", '"redis:7"'),
    ("x/Dockerfile", "FROM scratch AS contract\nCOPY --from=contract /a /b"),
])
def test_what_names_no_third_party_image_is_left_alone(path, line):
    assert images.problems({path: line}) == []


def test_the_repository_names_every_image_once_and_by_digest():
    files = {path: text for path, text in images.tracked(ROOT).items() if not path.startswith(OUTSIDE_THE_LANE)}
    assert images.problems(files) == []
    outside = images.problems(images.tracked(ROOT))
    if outside:
        print("\n".join(outside))
