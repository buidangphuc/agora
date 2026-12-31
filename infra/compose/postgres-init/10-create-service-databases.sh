#!/bin/sh
set -e

SERVICES="identity listing search engagement order payment chat notification promotion audit referral verification eval shop logistics"

password() {
  case "$1" in
    eval_ro) echo "${EVAL_RO_PASSWORD:-eval_ro_local}" ;;
    *) echo "$1_pass" ;;
  esac
}

for unit in $SERVICES; do
  MIGRATOR_PASSWORD="$(password "${unit}_migrator")" APP_PASSWORD="$(password "${unit}_app")" \
    psql -q -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
    -v db="${unit}_db" -v owner="${unit}_owner" -v migrator="${unit}_migrator" -v app="${unit}_app" <<'SQL'
\getenv migrator_password MIGRATOR_PASSWORD
\getenv app_password APP_PASSWORD
SELECT format('CREATE ROLE %I %s', name, kind)
  FROM (VALUES (:'owner', 'NOLOGIN'), (:'migrator', 'LOGIN'), (:'app', 'LOGIN')) AS wanted (name, kind)
  WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = name)\gexec
ALTER ROLE :"migrator" PASSWORD :'migrator_password';
ALTER ROLE :"app" PASSWORD :'app_password';
GRANT :"owner" TO :"migrator";
ALTER ROLE :"migrator" SET role TO :"owner";
SELECT format('CREATE DATABASE %I OWNER %I', :'db', :'owner')
  WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'db')\gexec
\connect :"db"
SET client_min_messages TO warning;
SET ROLE :"owner";
CREATE TABLE IF NOT EXISTS public.schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL);
REVOKE ALL ON public.schema_migrations FROM :"app";
ALTER DEFAULT PRIVILEGES FOR ROLE :"owner" IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO :"app";
ALTER DEFAULT PRIVILEGES FOR ROLE :"owner" IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO :"app";
SQL
  if [ "$unit" = eval ]; then
    RO_PASSWORD="$(password eval_ro)" psql -q -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname eval_db <<'SQL'
\getenv ro_password RO_PASSWORD
SELECT 'CREATE ROLE eval_ro LOGIN' WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'eval_ro')\gexec
ALTER ROLE eval_ro PASSWORD :'ro_password';
SET client_min_messages TO warning;
SET ROLE eval_owner;
CREATE SCHEMA IF NOT EXISTS eval_dash;
GRANT USAGE ON SCHEMA eval_dash TO eval_ro;
ALTER DEFAULT PRIVILEGES FOR ROLE eval_owner IN SCHEMA eval_dash GRANT SELECT ON TABLES TO eval_ro;
SQL
  fi
  echo "database ready: ${unit}_db (${unit}_owner, ${unit}_migrator, ${unit}_app)"
done
