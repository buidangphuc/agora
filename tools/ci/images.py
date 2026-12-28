#!/usr/bin/env python3
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

ALIASES = {
    "docker.redpanda.com/redpandadata/redpanda": "redpandadata/redpanda",
    "zricethezav/gitleaks": "ghcr.io/gitleaks/gitleaks",
}
ALLOWED = {
    "golang": {
        "1.26": "static Go binaries",
        "1.26-bookworm": "analytics links glibc and runs on distroless/cc-debian12",
    },
    "python": {
        "3.11-slim-bookworm": "recsys and finetune are locked on 3.11 and glibc wheels",
        "3.12-slim": "featurestore and forecast need glibc wheels",
        "3.12-alpine": "services without native wheels",
    },
}
KNOWN = {
    "alpine", "aquasec/trivy", "bitnamilegacy/minio-client", "busybox", "cgr.dev/chainguard/minio",
    "clickhouse/clickhouse-server", "docker/dockerfile", "flipt/flipt", "fullstorydev/grpcurl", "ghcr.io/astral-sh/uv",
    "ghcr.io/gitleaks/gitleaks", "ghcr.io/mlflow/mlflow", "gitea/gitea", "golang", "grafana/alloy", "grafana/grafana",
    "grafana/loki", "jaegertracing/all-in-one", "kindest/node", "langfuse/langfuse", "langfuse/langfuse-worker", "node",
    "opensearchproject/opensearch", "otel/opentelemetry-collector-contrib", "postgres", "prom/alertmanager",
    "prom/prometheus", "provectuslabs/kafka-ui", "python", "qdrant/qdrant", "redis", "redpandadata/redpanda",
    "registry", "semgrep/semgrep", "valkey/valkey",
}
SKIPPED_DIRS = {"docs", "openspec", "plans", "fixtures", "golden", "testdata", "node_modules", "vendor"}
SKIPPED_FILES = {"FEATURES.yaml", "package-lock.json", "images.py", "test_ci_images_pinned.py", "test_agora_env.py"}
SKIPPED_SUFFIXES = (".md", ".lock", ".pb.go", "_pb2.py", "_pb2_grpc.py", ".svg")

FROM = re.compile(r"^\s*FROM\s+(?:--platform=\S+\s+)?(\S+)(?:\s+AS\s+(\S+))?", re.IGNORECASE)
SYNTAX = re.compile(r"^#\s*syntax\s*=\s*(\S+)")
COPIED = re.compile(r"(?:--from=|\bfrom=)([^\s,]+)")
YAML_IMAGE = re.compile(r"^\s*(?:-\s+)?image:\s*[\"']?([^\s\"'#]+)")
TOKEN = re.compile(
    r"(?<![\w./:@-])((?:[a-z0-9-]+(?:\.[a-z0-9-]+)+/)?[a-z0-9_.-]+(?:/[a-z0-9_.-]+)*)"
    r"((?::[A-Za-z0-9_][A-Za-z0-9_.-]*)?(?:@sha256:[0-9a-f]{64})?)"
)
PINNED = re.compile(r"@sha256:[0-9a-f]{64}$")


def split(ref):
    name, _, digest = ref.partition("@")
    head, _, last = name.rpartition("/")
    last, _, tag = last.partition(":")
    repo = f"{head}/{last}" if head else last
    repo = repo.removeprefix("docker.io/").removeprefix("library/")
    return repo, tag, digest


def ours(ref):
    return (not ref or ref == "scratch" or "{" in ref or "$" in ref or ref.endswith(":local")
            or ref.startswith(("localhost:", "agora-")))


def is_dockerfile(path):
    name = Path(path).name
    return (name.startswith("Dockerfile") or name.endswith(".Dockerfile")) and not name.endswith(".dockerignore")


def declared(path, lines):
    if is_dockerfile(path):
        stages = set()
        for number, line in enumerate(lines, 1):
            found = SYNTAX.match(line)
            if found:
                yield number, found[1]
                continue
            if line.lstrip().startswith("#"):
                continue
            start = FROM.match(line)
            refs = [start[1]] if start else COPIED.findall(line)
            for ref in refs:
                if ref not in stages and (start or ":" in ref or "/" in ref):
                    yield number, ref
            if start and start[2]:
                stages.add(start[2])
    elif path.endswith((".yaml", ".yml")):
        for number, line in enumerate(lines, 1):
            found = YAML_IMAGE.match(line)
            if found:
                yield number, found[1]


def mentioned(lines, known):
    for number, line in enumerate(lines, 1):
        if line.lstrip().startswith(("#", "//")):
            continue
        for found in TOKEN.finditer(line):
            ref = found[1] + found[2]
            repo, tag, digest = split(ref)
            if ALIASES.get(repo, repo) not in known or not (tag or digest):
                continue
            if tag and not digest and (not re.search(r"\d|^latest$|^nonroot$", tag) or re.fullmatch(r"\d{4,5}", tag)):
                continue
            yield number, ref


def scanned(path):
    parts = Path(path).parts
    return not (SKIPPED_DIRS & set(parts[:-1]) or parts[-1] in SKIPPED_FILES or path.endswith(SKIPPED_SUFFIXES))


def references(files):
    texts = {path: text.splitlines() for path, text in files.items() if scanned(path)}
    found = {(path, number, ref) for path, lines in texts.items() for number, ref in declared(path, lines) if not ours(ref)}
    known = KNOWN | {ALIASES.get(split(ref)[0], split(ref)[0]) for _, _, ref in found}
    found |= {(path, number, ref) for path, lines in texts.items() for number, ref in mentioned(lines, known) if not ours(ref)}
    return sorted(found)


def problems(files):
    refs = references(files)
    out = [f"{path}:{number}: no digest: {ref}" for path, number, ref in refs if not PINNED.search(ref)]
    programs = {}
    for path, number, ref in refs:
        repo, tag, digest = split(ref)
        program = ALIASES.get(repo, repo)
        programs.setdefault(program, {}).setdefault((repo, tag, digest), f"{path}:{number}")
    for program, seen in sorted(programs.items()):
        pinned = {key: where for key, where in seen.items() if key[2]}
        names = {key[0] for key in seen}
        tags = {key[1] for key in seen}
        if len(names) > 1:
            out.append(f"{program}: more than one name: " + ", ".join(
                f"{name} ({next(w for k, w in seen.items() if k[0] == name)})" for name in sorted(names)))
        several_tags = len(tags) > 1 and not tags <= set(ALLOWED.get(program, {}))
        several_digests = any(len({k[2] for k in pinned if k[1] == tag}) > 1 for tag in tags)
        if several_tags or several_digests:
            out.append(f"{program}: more than one version: " + ", ".join(
                f"{tag or '-'}@{digest[:19] or '-'} ({where})" for (_, tag, digest), where in sorted(seen.items())))
    return out


def tracked(root):
    listed = subprocess.run(["git", "ls-files", "-z"], cwd=root, capture_output=True, text=True, check=True).stdout
    files = {}
    for path in filter(None, listed.split("\0")):
        try:
            files[path] = (root / path).read_text()
        except (UnicodeDecodeError, FileNotFoundError, IsADirectoryError):
            continue
    return files


def main(argv):
    if argv != ["check"]:
        print("usage: images.py check", file=sys.stderr)
        return 2
    found = problems(tracked(ROOT))
    print("\n".join(found) if found else "every third-party image is pinned, one version each")
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
