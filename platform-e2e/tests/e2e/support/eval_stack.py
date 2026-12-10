from __future__ import annotations

import hashlib
import hmac
import json
import os
import re
import subprocess
import time
import uuid
from datetime import date, datetime, timedelta, timezone
from pathlib import Path

import httpx

from tests.e2e.support import apr_support as apr
from tests.e2e.support import langfuse_support as lf
from tests.e2e.support import pear_edge_support as pe
from tests.e2e.support import plp_stack as stack

DB = os.getenv("EVAL_DB_NAME", "eval_db")
SNAPSHOT_WAIT_S = float(os.getenv("EVAL_SNAPSHOT_WAIT_S", "180"))
PSEUDONYM_KEY = os.getenv("EVAL_PSEUDONYM_KEY", "agora-local-eval-pseudonym")
USER_HMAC_KEY = os.getenv("EVAL_USER_HMAC_KEY", lf.HMAC_KEY)
EXPORT_DIR = Path(os.getenv("EVAL_ANALYTICS_EXPORT_HOST_DIR", "/tmp/agora-eval-export"))
EVAL_RO_DEFAULT_PASSWORD = "eval_ro_local"

COLS = {
    "snapshot_trace_id": "trace_id",
    "snapshot_request_id": "request_id",
    "label_user": "user_id",
    "label_request": "request_id",
    "label_labeller": "labeller",
    "label_item": "item_id",
}


def eval_container() -> str:
    return os.getenv("EVAL_CONTAINER", "agora-team-eval-svc")


def compose_service() -> str:
    return os.getenv("EVAL_COMPOSE_SERVICE", "team-eval-svc")


def sql_lit(value: str) -> str:
    return "'" + value.replace("'", "''") + "'"


def psql(
    sql: str,
    *,
    user: str = "postgres",
    password: str | None = None,
    db: str = DB,
    check: bool = True,
):
    if password is None:
        args = ["exec", stack.postgres_container(), "psql", "-U", user, "-d", db]
        args += ["-v", "ON_ERROR_STOP=1", "-At", "-F", "|", "-c", sql]
        return stack.docker(*args, check=check, timeout=120)
    script = (
        'psql -h "$(hostname -i | cut -d" " -f1)" -U "$EV_USER" -d "$EV_DB" '
        '-v ON_ERROR_STOP=1 -At -F "|" -c "$EV_SQL"'
    )
    args = ["exec", "-e", f"PGPASSWORD={password}", "-e", f"EV_USER={user}", "-e", f"EV_DB={db}"]
    args += ["-e", f"EV_SQL={sql}", stack.postgres_container(), "sh", "-c", script]
    return stack.docker(*args, check=check, timeout=120)


def rows(sql: str, **kw) -> list[list[str]]:
    out = psql(sql, **kw).stdout.strip()
    return [line.split("|") for line in out.splitlines() if line]


def scalar(sql: str, **kw) -> str:
    got = rows(sql, **kw)
    return got[0][0] if got else ""


def count(table: str, where: str = "true") -> int:
    return int(scalar(f"SELECT count(*) FROM {table} WHERE {where}"))


_TRUNCATE = (
    "DO $$ DECLARE r record; BEGIN FOR r IN SELECT tablename FROM pg_tables "
    "WHERE schemaname = 'public' AND tablename LIKE 'eval\\_%' LOOP "
    "EXECUTE format('TRUNCATE TABLE %I CASCADE', r.tablename); END LOOP; END $$;"
)


def reset_eval_tables() -> None:
    psql(_TRUNCATE)


def wait_until(predicate, timeout_s: float, interval_s: float = 1.0):
    deadline = time.monotonic() + timeout_s
    while True:
        value = predicate()
        if value:
            return value
        if time.monotonic() >= deadline:
            return None
        time.sleep(interval_s)


def hmac_hex(key: str, value: str) -> str:
    return hmac.new(key.encode(), value.encode(), hashlib.sha256).hexdigest()


def pseudonym_of(labeller_id: str) -> str:
    return hmac_hex(PSEUDONYM_KEY, labeller_id)[:16]


def hmac_user_of(user_id: str) -> str:
    return hmac_hex(USER_HMAC_KEY, user_id)


def unique_past_day() -> date:
    offset = 120 + int(uuid.uuid4().int % 2500)
    return (datetime.now(timezone.utc) - timedelta(days=offset)).date()


def metrics_url() -> str:
    return os.getenv("EVAL_METRICS_URL", "http://127.0.0.1:18067/metrics")


def health_url() -> str:
    return os.getenv("EVAL_HEALTH_URL", "http://127.0.0.1:18067/healthz")


_SAMPLE = re.compile(r"^([a-zA-Z_:][\w:]*)(\{[^}]*\})?\s+(\S+)$")


def scrape() -> dict[str, float]:
    text = httpx.get(metrics_url(), timeout=15).text
    out: dict[str, float] = {}
    for line in text.splitlines():
        m = _SAMPLE.match(line.strip())
        if m and not line.startswith("#"):
            out[m.group(1) + (m.group(2) or "")] = float(m.group(3))
    return out


def scrape_text() -> str:
    return httpx.get(metrics_url(), timeout=15).text


def metric(name: str, **labels: str) -> float | None:
    want = {f'{k}="{v}"' for k, v in labels.items()}
    for key, value in scrape().items():
        base, _, rest = key.partition("{")
        if base != name:
            continue
        have = set(re.findall(r'\w+="[^"]*"', rest))
        if want <= have:
            return value
    return None


def compose_env_restart(service: str, env: dict[str, str]) -> None:
    saved = {k: os.environ.get(k) for k in env}
    os.environ.update(env)
    try:
        apr.dc("up", "-d", "--no-deps", "--force-recreate", service, timeout=300)
    finally:
        for key, old in saved.items():
            if old is None:
                os.environ.pop(key, None)
            else:
                os.environ[key] = old
    pe.wait_healthy(eval_container(), 120)


def compose_run_migrate(env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    args = [apr.dc_wrapper(), "run", "--rm"]
    for key, value in env.items():
        args += ["-e", f"{key}={value}"]
    args += ["team-eval-migrate", "migrate", "up"]
    return subprocess.run(args, capture_output=True, text=True, timeout=300, check=False)


def langfuse_stop() -> None:
    lf.dc_run("stop", "langfuse-web", timeout=120)


def langfuse_start() -> None:
    lf.dc_run("start", "langfuse-web", timeout=120)
    lf.require_up(120)


def identity_container() -> str:
    return stack.container_name("team-identity")


def identity_stop() -> None:
    stack.docker("stop", identity_container(), timeout=120)


def identity_start() -> None:
    stack.docker("start", identity_container(), timeout=120)
    pe.wait_healthy(identity_container(), 120)


def write_export(rows_: list[dict], name: str | None = None) -> Path:
    import duckdb

    EXPORT_DIR.mkdir(parents=True, exist_ok=True)
    path = EXPORT_DIR / (name or f"ai_events_{uuid.uuid4().hex[:8]}.parquet")
    con = duckdb.connect()
    con.execute(
        "CREATE TABLE ev (event_type VARCHAR, action VARCHAR, session_id VARCHAR, principal_id VARCHAR, "
        "impression_id VARCHAR, event_ts TIMESTAMP)"
    )
    for row in rows_:
        con.execute(
            "INSERT INTO ev VALUES (?, ?, ?, ?, ?, ?)",
            [
                "EVENT_TYPE_AI_INTERACTION",
                row["action"],
                row.get("session_id", "e2e-session"),
                row["principal_id"],
                row["impression_id"],
                datetime.now(timezone.utc).replace(tzinfo=None),
            ],
        )
    con.execute(f"COPY ev TO '{path}' (FORMAT PARQUET)")
    con.close()
    return path


def clear_export() -> None:
    if EXPORT_DIR.exists():
        for f in EXPORT_DIR.glob("*.parquet"):
            f.unlink()


def json_dumps(value) -> str:
    return json.dumps(value, ensure_ascii=False)


def analytics_consent(user: dict, granted: bool) -> None:
    from src.constants import legal_versions as legal
    from tests.e2e.support import user_enforcement_support as ue

    body = {
        "records": [
            {
                "purpose": "CONSENT_PURPOSE_ANALYTICS",
                "granted": granted,
                "version": legal.CURRENT_TERMS,
                "source": "account",
            }
        ]
    }
    resp = ue.call("/platform.identity.v1.PrivacyService/RecordConsent", body, user["token"])
    assert resp.status_code == 200, f"RecordConsent {resp.status_code}: {resp.text[:300]}"


def register_buyer(consent: bool) -> dict:
    from tests.e2e.support import user_enforcement_support as ue

    user = ue.register_user("buyer", "evb")
    analytics_consent(user, consent)
    return user


def eval_ro_try(sql: str, password: str = EVAL_RO_DEFAULT_PASSWORD):
    return psql(sql, user="eval_ro", password=password, check=False)


def eval_ro_rows(sql: str, password: str = EVAL_RO_DEFAULT_PASSWORD) -> list[list[str]]:
    return rows(sql, user="eval_ro", password=password)
