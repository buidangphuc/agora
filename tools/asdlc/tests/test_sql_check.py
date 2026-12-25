"""The SQL of new migrations: one statement per rule, files that were merged, and the repo job that calls the check."""
import re
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "tools" / "asdlc"))
import sql_check  # noqa: E402

FOLDER = "contexts/ordering/migrations/order"
OLD_FOLDER = "contexts/ordering/order/internal/store/migrations"
TABLE = "CREATE TABLE orders (id TEXT PRIMARY KEY, role TEXT);\n"


def git(root: Path, *args: str) -> str:
    cmd = ["git", "-c", "user.name=t", "-c", "user.email=t@example.com", *args]
    return subprocess.run(cmd, cwd=root, check=True, capture_output=True, text=True).stdout.strip()


def put(root: Path, name: str, sql: str = TABLE, folder: str = FOLDER) -> None:
    path = root / folder / name
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(sql)


def save(root: Path) -> str:
    git(root, "add", "-A")
    git(root, "commit", "-q", "-m", "x")
    return git(root, "rev-parse", "HEAD")


@pytest.fixture
def repo(tmp_path: Path) -> Path:
    git(tmp_path, "init", "-q", "-b", "main")
    for name in ("0001_init", "0002_more"):
        put(tmp_path, f"{name}.up.sql")
        put(tmp_path, f"{name}.down.sql", "DROP TABLE orders;\n")
    save(tmp_path)
    return tmp_path


@pytest.mark.parametrize("sql,rule", [
    ("GRANT SELECT ON orders TO order_app;", "rights"),
    ("REVOKE ALL ON orders FROM order_app;", "rights"),
    ("ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO order_app;", "rights"),
    ("CREATE SCHEMA x CREATE TABLE t (id int) GRANT SELECT ON t TO PUBLIC;", "rights"),
    ("CREATE ROLE x;", "roles"),
    ("ALTER USER x PASSWORD 'y';", "roles"),
    ("DROP ROLE IF EXISTS x;", "roles"),
    ("SET ROLE order_migrator;", "roles"),
    ("SET LOCAL ROLE order_migrator;", "roles"),
    ("RESET ROLE;", "roles"),
    ("SET SESSION AUTHORIZATION x;", "roles"),
    ("REASSIGN OWNED BY x TO y;", "roles"),
    ("ALTER TABLE orders OWNER TO order_app;", "roles"),
    ('CREATE EXTENSION IF NOT EXISTS "uuid-ossp";', "extensions"),
    ("DROP EXTENSION pgcrypto;", "extensions"),
    ("CREATE FUNCTION f() RETURNS int LANGUAGE sql SECURITY DEFINER AS $$ SELECT 1 $$;", "SECURITY DEFINER"),
    ("COPY orders FROM PROGRAM 'cat /etc/passwd';", "COPY ... PROGRAM"),
    ("UPDATE orders SET id = 'WHERE';", "without WHERE"),
    ("UPDATE orders SET id = (SELECT id FROM x WHERE id = '1');", "without WHERE"),
    ("DELETE FROM orders -- WHERE id = '1'\n;", "without WHERE"),
    ("WITH gone AS (DELETE FROM orders RETURNING id) SELECT id FROM gone WHERE id = '1';", "without WHERE"),
    ("WITH x AS (SELECT 1 WHERE true) UPDATE orders SET id = '1';", "without WHERE"),
    ("BEGIN;", "one transaction"),
    ("COMMIT;", "one transaction"),
    ("ROLLBACK;", "one transaction"),
    ("CREATE INDEX CONCURRENTLY i ON orders (id);", "one transaction"),
    ("VACUUM orders;", "one transaction"),
    ("ALTER SYSTEM SET wal_level = 'logical';", "one transaction"),
    ("DO $$ BEGIN IF true THEN CREATE ROLE x; END IF; END $$;", "roles"),
    ("DO $do$ BEGIN EXECUTE 'GRANT SELECT ON orders TO x'; END $do$;", "rights"),
    ("DO 'BEGIN DELETE FROM orders; END';", "without WHERE"),
    ("/* a */ create\n  role x;", "roles"),
    ("SELECT E'it\\'s'; CREATE ROLE x; SELECT '';", "roles"),
    ("DO LANGUAGE plpgsql 'BEGIN GRANT SELECT ON orders TO x; END';", "rights"),
    ("DO /* a */ 'BEGIN GRANT SELECT ON orders TO x; END' LANGUAGE plpgsql;", "rights"),
    ("CREATE FUNCTION f() RETURNS void LANGUAGE plpgsql AS 'BEGIN DELETE FROM orders; END';", "without WHERE"),
    ("DO $$ DECLARE s text; BEGIN s := 'GRANT SELECT ON orders TO x'; EXECUTE s; END $$;", "rights"),
    ("/* /* */ -- */ GRANT SELECT ON orders TO x;", "rights"),
    ("DO $$ DECLARE r record; BEGIN FOR r IN DELETE FROM orders RETURNING id LOOP PERFORM 1 WHERE true; END LOOP; END $$;", "without WHERE"),
    ("CREATE FUNCTION f() RETURNS SETOF text LANGUAGE plpgsql AS $$ BEGIN RETURN QUERY UPDATE orders SET role = 'x' RETURNING id; END $$;",
     "without WHERE"),
    ("WITH gone AS (DELETE FROM orders RETURNING id) MERGE INTO orders o USING gone g ON o.id = g.id WHEN MATCHED THEN UPDATE SET role = 'x';",
     "without WHERE"),
])
@pytest.mark.parametrize("name", ["0003_new.up.sql", "0003_new.down.sql"])
def test_a_refused_statement_is_named(repo, sql, rule, name):
    put(repo, name, TABLE + sql)
    found = sql_check.findings(repo, "HEAD")
    assert len(found) == 1, found
    assert found[0].startswith(f"{FOLDER}/{name}: ") and rule in found[0]


@pytest.mark.parametrize("sql", [
    "-- GRANT ALL; CREATE ROLE x\n/* BEGIN; */ SELECT 1;",
    "INSERT INTO orders (id) VALUES ('GRANT ALL; CREATE ROLE x; BEGIN;');",
    "UPDATE orders SET role = CASE WHEN role = 'a' THEN 'b' ELSE 'c' END WHERE id = '1';",
    "DELETE FROM orders WHERE id IN (SELECT id FROM orders);",
    "INSERT INTO orders (id) VALUES ('1') ON CONFLICT (id) DO UPDATE SET role = 'x';",
    "CREATE TABLE t (id TEXT REFERENCES orders (id) ON DELETE CASCADE ON UPDATE CASCADE);",
    "ALTER TABLE orders DROP role;",
    "DO $$ BEGIN UPDATE orders SET role = 'x' WHERE id = '1'; END $$;",
    "CREATE TRIGGER t AFTER UPDATE OR DELETE ON orders FOR EACH ROW EXECUTE FUNCTION f();",
    "CREATE INDEX i ON orders (id);",
    "/* a /* GRANT ALL; */ CREATE ROLE x; */ SELECT 1;",
    "CREATE FUNCTION f() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'update of orders is not allowed'; END $$;",
    "CREATE FUNCTION f() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF true THEN RAISE EXCEPTION 'grant expired'; END IF; EXECUTE 'SELECT 1'; END $$;",
    "DO $$ BEGIN INSERT INTO orders (id) VALUES ('grant expired'); END $$;",
    "MERGE INTO orders o USING x ON o.id = x.id WHEN MATCHED THEN UPDATE SET role = 'a';",
    "DO $$ DECLARE r record; BEGIN FOR r IN DELETE FROM orders WHERE id = '1' RETURNING id LOOP NULL; END LOOP; END $$;",
])
def test_a_harmless_statement_is_accepted(repo, sql):
    put(repo, "0003_new.up.sql", sql)
    assert sql_check.findings(repo, "HEAD") == []


def edited(root):
    put(root, "0001_init.up.sql", TABLE + "SELECT 1;")


def renamed(root):
    git(root, "mv", f"{FOLDER}/0002_more.up.sql", f"{FOLDER}/0002_other.up.sql")


def deleted(root):
    git(root, "rm", "-q", f"{FOLDER}/0002_more.down.sql")


def lower(root):
    put(root, "0000_late.up.sql")


def same(root):
    put(root, "0002_twin.up.sql")


def unnumbered(root):
    put(root, "late.up.sql")


@pytest.mark.parametrize("committed", [False, True])
@pytest.mark.parametrize("change,named", [
    (edited, "0001_init.up.sql"), (renamed, "0002_more.up.sql"), (deleted, "0002_more.down.sql"),
    (lower, "0000_late.up.sql"), (same, "0002_twin.up.sql"), (unnumbered, "late.up.sql"),
])
def test_an_edited_or_out_of_order_file_is_refused(repo, change, named, committed):
    base = git(repo, "rev-parse", "HEAD")
    change(repo)
    if committed:
        save(repo)
    found = sql_check.findings(repo, base)
    assert found and found[0].startswith(f"{FOLDER}/{named}: "), found
    assert all(line.startswith(FOLDER) for line in found)


def test_merged_sql_is_not_checked_again(repo):
    put(repo, "0003_old.up.sql", "GRANT SELECT ON orders TO x;")
    save(repo)
    put(repo, "0004_new.up.sql")
    put(repo, "0001_init.up.sql", folder="contexts/ordering/migrations/invoice")
    assert sql_check.findings(repo, "HEAD") == []


@pytest.fixture
def before_the_move(tmp_path: Path) -> Path:
    git(tmp_path, "init", "-q", "-b", "main")
    put(tmp_path, "0001_init.up.sql", "CREATE ROLE x;\n" + TABLE, OLD_FOLDER)
    put(tmp_path, "0002_more.up.sql", "ALTER TABLE orders ADD note TEXT;", OLD_FOLDER)
    save(tmp_path)
    (tmp_path / FOLDER).mkdir(parents=True)
    git(tmp_path, "mv", f"{OLD_FOLDER}/0002_more.up.sql", FOLDER)
    return tmp_path


def test_a_file_that_moves_into_the_folder_is_checked_like_a_new_one(before_the_move):
    root = before_the_move
    assert sql_check.findings(root, "HEAD") == []
    git(root, "mv", f"{OLD_FOLDER}/0001_init.up.sql", FOLDER)
    found = sql_check.findings(root, "HEAD")
    assert len(found) == 1 and found[0].startswith(f"{FOLDER}/0001_init.up.sql: ") and "roles" in found[0]
    put(root, "0001_init.up.sql")
    assert sql_check.findings(root, "HEAD") == []


def test_the_command_fails_and_shows_no_password(repo):
    tool = [sys.executable, str(ROOT / "tools/asdlc/sql_check.py"), "--base"]
    good = subprocess.run([*tool, "HEAD"], cwd=repo, capture_output=True, text=True)
    assert (good.returncode, good.stderr) == (0, ""), good
    put(repo, "0003_new.up.sql", "ALTER ROLE x PASSWORD 'hunter2';")
    bad = subprocess.run([*tool, "HEAD"], cwd=repo, capture_output=True, text=True)
    assert bad.returncode == 1 and "0003_new.up.sql" in bad.stderr
    assert "hunter2" not in bad.stdout + bad.stderr
    assert subprocess.run([*tool, "no-such-ref"], cwd=repo, capture_output=True).returncode != 0


def test_the_repo_job_runs_the_check_against_the_base():
    text = (ROOT / "tools/asdlc/ci_local.sh").read_text()
    job = re.search(r"^job_repo\(\) \{\n(.*?)^\}", text, re.M | re.S)
    assert job and '$PY tools/asdlc/sql_check.py --base "$BASE_SHA"\n' in job.group(1)
