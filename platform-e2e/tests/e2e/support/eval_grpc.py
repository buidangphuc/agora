from __future__ import annotations

import json
import os
import re
import subprocess
import uuid
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

PROTO_ROOT = Path(__file__).resolve().parents[4] / "platform-core" / "packages" / "proto"
PROTO_FILE = "platform/eval/v1/eval.proto"
LABELING = "platform.eval.v1.LabelingService"
ADMIN = "platform.eval.v1.EvalAdminService"
FEEDBACK = "platform.eval.v1.FeedbackService"

LABEL_SCOPE = "eval.label"
ADMIN_SCOPES = ("eval.admin", "eval.label")
RUN_SCOPE = "eval.run"
BUYER_SCOPE = "ai:use"


def grpc_addr() -> str:
    return os.getenv("EVAL_GRPC_ADDR", "127.0.0.1:50067")


@dataclass(frozen=True)
class Principal:
    id: str
    type: str = "user"
    scopes: tuple[str, ...] = ()

    def headers(self) -> list[str]:
        out = ["-H", f"x-principal-id: {self.id}", "-H", f"x-principal-type: {self.type}"]
        if self.scopes:
            out += ["-H", f"x-principal-scopes: {','.join(self.scopes)}"]
        return out


def new_id(prefix: str) -> str:
    return f"{prefix}-{uuid.uuid4().hex[:10]}"


def labeler(name: str | None = None) -> Principal:
    return Principal(name or new_id("e2e-labeler"), "user", (LABEL_SCOPE,))


def admin(name: str | None = None) -> Principal:
    return Principal(name or new_id("e2e-admin"), "user", ADMIN_SCOPES)


def buyer(user_id: str | None = None) -> Principal:
    return Principal(user_id or new_id("e2e-buyer"), "user", (BUYER_SCOPE,))


def service_team_ai() -> Principal:
    return Principal("service-team-ai", "service", (RUN_SCOPE,))


@dataclass
class Result:
    code: str
    body: dict[str, Any] = field(default_factory=dict)
    raw: str = ""
    message: str = ""

    @property
    def ok(self) -> bool:
        return self.code == "OK"


_CODE = re.compile(r"Code:\s*(\w+)")
_MESSAGE = re.compile(r"Message:\s*(.*)")


def _upper_snake(camel: str) -> str:
    return re.sub(r"(?<!^)(?=[A-Z])", "_", camel).upper()


def call(service: str, method: str, body: dict, principal: Principal | None) -> Result:
    cmd = [
        "grpcurl", "-plaintext", "-emit-defaults", "-max-time", "90",
        "-import-path", str(PROTO_ROOT), "-proto", PROTO_FILE,
    ]  # fmt: skip
    if principal is not None:
        cmd += principal.headers()
    cmd += ["-d", json.dumps(body), grpc_addr(), f"{service}/{method}"]
    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=120, check=False)
    if proc.returncode == 0:
        return Result("OK", json.loads(proc.stdout or "{}"), proc.stdout)
    err = (proc.stderr + proc.stdout).strip()
    code = _CODE.search(err)
    msg = _MESSAGE.search(err)
    return Result(
        _upper_snake(code.group(1)) if code else f"GRPCURL_EXIT_{proc.returncode}",
        {},
        err,
        msg.group(1).strip() if msg else err,
    )


def health_status() -> str:
    cmd = ["grpcurl", "-plaintext", "-max-time", "15", grpc_addr(), "grpc.health.v1.Health/Check"]
    proc = subprocess.run(cmd, capture_output=True, text=True, timeout=30, check=False)
    if proc.returncode != 0:
        return (proc.stderr + proc.stdout).strip()
    return json.loads(proc.stdout or "{}").get("status", "")
