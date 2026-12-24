from __future__ import annotations

import os
import time

import httpx

from tests.e2e.support import plp_stack as stack

FOLDER_TITLE = "LLM eval"
DASHBOARD_UIDS = (
    "l1-pass-rate",
    "judge-pass-rate",
    "judge-human-alignment",
    "labeler-reliability",
    "inline-guard",
    "ab-arms",
)


def grafana_url() -> str:
    return os.getenv("GRAFANA_URL", "http://localhost:3003").rstrip("/")


def admin_auth() -> tuple[str, str]:
    return (
        os.getenv("GRAFANA_ADMIN_USER", "admin"),
        os.getenv("GRAFANA_ADMIN_PASSWORD", "admin"),
    )


def get(path: str, *, auth: tuple[str, str] | None = None, **params) -> httpx.Response:
    return httpx.get(f"{grafana_url()}{path}", params=params or None, auth=auth, timeout=30)


def admin_get(path: str, **params) -> httpx.Response:
    return get(path, auth=admin_auth(), **params)


def wait_health(timeout_s: float = 120.0) -> None:
    deadline = time.monotonic() + timeout_s
    last = ""
    while time.monotonic() < deadline:
        try:
            r = httpx.get(f"{grafana_url()}/api/health", timeout=5)
            if r.status_code == 200:
                return
            last = f"{r.status_code}"
        except httpx.HTTPError as exc:
            last = str(exc)
        time.sleep(2)
    raise AssertionError(f"grafana /api/health never answered 200 at {grafana_url()}: {last}")


def grafana_container() -> str:
    return os.getenv("GRAFANA_CONTAINER", "agora-grafana-1")


def docker(*args: str, check: bool = True, timeout: int = 240):
    return stack.docker(*args, check=check, timeout=timeout)


def compose_recreate_grafana(
    *, env: dict[str, str] | None = None, fresh_storage: bool = False
) -> None:
    wrapper = os.getenv("DC_WRAPPER", "")
    assert wrapper, "DC_WRAPPER must point at the stack compose wrapper to recreate grafana"
    import subprocess

    run_env = {**os.environ, **(env or {})}
    if fresh_storage:
        subprocess.run([wrapper, "rm", "-sfv", "grafana"], check=True, env=run_env, timeout=240)
    subprocess.run(
        [wrapper, "up", "-d", "--force-recreate", "--no-deps", "grafana"],
        check=True,
        env=run_env,
        timeout=240,
    )
    wait_health()


def restart_grafana() -> None:
    docker("restart", grafana_container())
    wait_health()


def grafana_log() -> str:
    return (
        docker("logs", grafana_container(), check=False).stdout
        + docker("logs", grafana_container(), check=False).stderr
    )


def provisioning_errors(log: str) -> list[str]:
    return [
        line
        for line in log.splitlines()
        if "level=error" in line and "provisioning" in line.lower()
    ]


def folder_uid() -> str:
    r = admin_get("/api/folders")
    assert r.status_code == 200, r.text
    for folder in r.json():
        if folder["title"] == FOLDER_TITLE:
            return folder["uid"]
    raise AssertionError(f"no folder titled {FOLDER_TITLE!r}: {[f['title'] for f in r.json()]}")


def folder_dashboards() -> list[dict]:
    r = admin_get("/api/search", folderUIDs=folder_uid(), type="dash-db")
    assert r.status_code == 200, r.text
    return r.json()


def datasource_health(uid: str = "eval-db") -> httpx.Response:
    return admin_get(f"/api/datasources/uid/{uid}/health")
