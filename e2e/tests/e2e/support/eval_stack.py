from __future__ import annotations

import hashlib
import hmac
import json
import os
import subprocess
import time
import uuid
from datetime import date, datetime, timedelta, timezone
from pathlib import Path

from tests.e2e.support import langfuse_support as lf
from tests.e2e.support import plp_stack as stack

DB = os.getenv("EVAL_DB_NAME", "eval_db")
SNAPSHOT_WAIT_S = float(os.getenv("EVAL_SNAPSHOT_WAIT_S", "180"))
USER_HMAC_KEY = os.getenv("EVAL_USER_HMAC_KEY", lf.HMAC_KEY)
EXPORT_DIR = Path(os.getenv("EVAL_ANALYTICS_EXPORT_HOST_DIR", "/tmp/agora-eval-export"))

COLS = {
    "snapshot_trace_id": "trace_id",
    "snapshot_request_id": "request_id",
    "label_user": "labeler_id",
    "label_labeller": "labeler_id",
    "label_item": "item_id",
}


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
    "DO $$ BEGIN EXECUTE (SELECT 'TRUNCATE TABLE ' || string_agg(quote_ident(tablename), ', ') || ' CASCADE' "
    "FROM pg_tables WHERE schemaname = 'public' AND tablename LIKE 'eval\\_%'); END $$;"
)


def reset_eval_tables() -> None:
    for attempt in range(5):
        try:
            psql(_TRUNCATE)
            return
        except subprocess.CalledProcessError as err:
            if attempt == 4 or "deadlock detected" not in f"{err.stderr}":
                raise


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


def hmac_user_of(user_id: str) -> str:
    return hmac_hex(USER_HMAC_KEY, user_id)


def unique_past_day() -> date:
    offset = 120 + int(uuid.uuid4().int % 800)
    return (datetime.now(timezone.utc) - timedelta(days=offset)).date()


def health_url() -> str:
    return os.getenv("EVAL_HEALTH_URL", "http://127.0.0.1:18067/healthz")


def identity_container() -> str:
    return stack.container_name("identity")


def write_export(rows_: list[dict]) -> Path:
    import duckdb

    EXPORT_DIR.mkdir(parents=True, exist_ok=True)
    path = EXPORT_DIR / "tracking_events.parquet"
    con = duckdb.connect()
    con.execute(
        "CREATE TABLE ev (event_type VARCHAR, placement_id VARCHAR, session_id VARCHAR, principal_id VARCHAR, "
        "impression_id VARCHAR, occurred_at TIMESTAMP)"
    )
    if path.exists():
        con.execute(f"INSERT INTO ev SELECT * FROM read_parquet('{path}')")
    for row in rows_:
        con.execute(
            "INSERT INTO ev VALUES (?, ?, ?, ?, ?, ?)",
            [
                row["event_type"],
                "assistant.suggestions",
                row.get("session_id", "e2e-session"),
                row["principal_id"],
                row["impression_id"],
                datetime.now(timezone.utc).replace(tzinfo=None),
            ],
        )
    fresh = path.with_suffix(".tmp")
    con.execute(f"COPY ev TO '{fresh}' (FORMAT PARQUET)")
    con.close()
    fresh.replace(path)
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
