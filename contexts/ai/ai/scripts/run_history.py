from __future__ import annotations

import os
import subprocess
import sys
import uuid

import grpc

from app.modules.platform.identity.schemas import PrincipalType

DEADLINE_SECONDS = 3.0
ATTEMPTS = 2
PRINCIPAL_ID = "service-ai"
PRINCIPAL_SCOPES = "eval.run"
_RETRYABLE = (grpc.StatusCode.UNAVAILABLE, grpc.StatusCode.DEADLINE_EXCEEDED)
_NAMESPACE = uuid.UUID("6b1f1a0e-3c55-4d3e-9d0a-5a1c2f0f7a11")


def commit_sha() -> str:
    env = os.environ.get("COMMIT_SHA", "").strip()
    if env:
        return env
    try:
        out = subprocess.run(
            ["git", "rev-parse", "HEAD"],
            capture_output=True,
            text=True,
            timeout=5,
            check=False,
        )
    except (OSError, subprocess.SubprocessError):
        return "unknown"
    sha = out.stdout.strip()
    return sha if out.returncode == 0 and sha else "unknown"


def run_id_for(sha: str, suite: str) -> str:
    return str(uuid.uuid5(_NAMESPACE, f"{sha}:{suite}"))


def _warn(message: str) -> None:
    print(f"warning: {message}", file=sys.stderr)


async def record_eval_run(suite: str, features: dict[str, dict]) -> None:
    addr = os.environ.get("UPSTREAM_EVAL_ADDR", "").strip()
    if not addr:
        _warn("UPSTREAM_EVAL_ADDR empty, run history not recorded")
        return
    if not features:
        return
    from app.transport.grpc._pb.platform.eval.v1 import eval_pb2, eval_pb2_grpc

    sha = commit_sha()
    request = eval_pb2.RecordEvalRunRequest(
        run_id=run_id_for(sha, suite),
        commit_sha=sha,
        suite=suite,
        results=[
            eval_pb2.FeatureResult(
                feature=feature,
                passed=body["passed"],
                total=body["scored"],
                tolerated_failure_rate=body.get("tolerated", 0.0),
            )
            for feature, body in sorted(features.items())
        ],
    )
    metadata = (
        ("x-principal-id", PRINCIPAL_ID),
        ("x-principal-type", PrincipalType.SERVICE),
        ("x-principal-scopes", PRINCIPAL_SCOPES),
    )
    last: grpc.StatusCode | None = None
    async with grpc.aio.insecure_channel(addr) as channel:
        stub = eval_pb2_grpc.EvalAdminServiceStub(channel)
        for _ in range(ATTEMPTS):
            try:
                await stub.RecordEvalRun(
                    request, timeout=DEADLINE_SECONDS, metadata=metadata
                )
                return
            except grpc.aio.AioRpcError as exc:
                last = exc.code()
                if last not in _RETRYABLE:
                    break
    if last in _RETRYABLE:
        _warn(f"eval unreachable at {addr} ({last.name}), run history not recorded")
    else:
        _warn(f"eval rejected run history ({last.name if last else 'unknown'})")
