# Runbook: failed migration

`deploy.py` ended with `migration of audit failed: database audit_db is dirty at version 2`. golang-migrate sets the dirty mark before it runs a file and removes it after that, so
file `0002` was refused, or its Job was stopped in the middle. The old pods still run. Until the mark is gone, every release and rollback of this context is refused before its tests. Nothing repairs it: you decide.
The steps under "Look" and "Reset a database of dev" were tried on kind on 2026-12-25; of "Keep the data" the first case was tried on 2026-12-26, the second was not.

**Better not switch the environment off while one of its databases is dirty.** The old pods stop, and they do not come back: `--running on` starts the migration Job before the pods, and the Job stops at the dirty mark. `--running off` is accepted and prints a warning with database and version.
Already off? Run `--running on`: the command ends with an error as soon as Postgres answers, and names database, version and service. The stores and the other services start without it. Then follow this runbook. After the mark is gone, start a sync with the third command under "Reset a database of dev", with the name of the environment. Tried in `staging` on 2026-12-26: `audit` was back after about 40 s.

## Look
```bash
ENV=dev; SVC=audit; DB=audit_db      # DB is `db` of the unit in units.yaml
kubectl -n agora-$ENV exec deploy/postgres -- psql -U postgres -d $DB -c 'SELECT version, dirty FROM public.schema_migrations'
kubectl -n agora-$ENV logs deploy/postgres
kubectl -n agora-$ENV get job $SVC-migrate
kubectl -n agora-$ENV logs job/$SVC-migrate --all-pods
```
The log of Postgres has the SQL error, as long as its pod was not replaced. It repeats SQL of the file: do not copy it into a ticket.

The last two commands usually fail with `NotFound` after the run ended: when the context was `restored` or `removed`, the Job is gone with its pods. It is still there in two cases:

- `deploy.py` still waits. The error is in the log of the first pod; later pods say only `Dirty database version 2`. ArgoCD starts the Job again a few times and deletes the one before it, so soon only that line is left.
  `Running` without that line means that the migration still works: wait.
- ArgoCD had given up by itself before `deploy.py` stopped. Then the Job of its last try stays, also after `restored`. It does nothing any more, and the next sync that migrates replaces it.

Then compare the database with the file `contexts/<context>/migrations/<unit>/0002_*.up.sql` (`\d` in `psql`):

| What you find | Meaning |
|---|---|
| Nothing of the file is there, and the log holds an SQL error | Postgres refused the file and undid all of it |
| Everything of the file is there | The Job was stopped after the SQL and before the mark was removed |
| Anything else | Do not guess: reset in `dev`, ask in `staging` |

## Reset a database of dev
All rows of this one service are lost. Other services keep their data, also ids that point to the lost rows.

```bash
kubectl -n agora-dev exec deploy/postgres -- psql -U postgres -c "DROP DATABASE $DB WITH (FORCE)"
kubectl -n agora-dev exec deploy/postgres -- sh /docker-entrypoint-initdb.d/init.sh
kubectl -n argocd patch application dev-$SVC --type merge -p '{"operation":{"sync":{}}}'
```
The second command creates what is missing, roles and the empty database, and changes nothing else. The third one runs the migrations of the current release from the start, within seconds, and the pod of the service keeps running.

Run the third command only when the end of the failed run said that this context was `restored`. After `no healthy release to restore`, `NOT restored` or `removed`, stop after the second one: the current release is still the
broken one, or there is none, and the same SQL would make the database dirty again. An empty database counts as clean, so the release of the fix is accepted.

## Keep the data
Only when the table above gives a clear answer. In `psql`:

- Nothing of file 2 was applied: `UPDATE public.schema_migrations SET version = 1, dirty = false`. The version is the number of the file before it; if there is none, `DELETE FROM public.schema_migrations`.
- All of file 2 was applied: `UPDATE public.schema_migrations SET dirty = false`.

## Release a fix
- The file has to be corrected, because a later file does not run before it. `sql_check.py` refuses every edit of a merged migration, so the `repo` job of that pull request is red and the owner decides. Edit a file only when it
  succeeded in no environment; otherwise their schemas differ.
- After the merge and its green build: `deploy.py dev <context>`. A file that failed in `dev` never reaches `staging`, because only a healthy release is promoted.
