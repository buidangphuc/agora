## 1. Tests first

- [x] 1.1 `scripts/asdlc/tests/test_ci_local.py`: unknown base, default base, breaking proto change against `origin/main`
- [x] 1.2 `scripts/asdlc/tests/test_root_makefile.py`: unit guard, full gate per Go unit, no copies, contract gate

## 2. Change

- [x] 2.1 `ci_local.sh`: default base, unknown base, proto comparison
- [x] 2.2 Delete the templates, unused tools, hook, `deploy/docs`, stale documents and Sonar config
- [x] 2.3 Drop npm publishing; ADR-0004 and ADR-0009 status
- [x] 2.4 Remove RabbitMQ; amend ADR-0002
- [x] 2.5 Delete the nine compose files with their Makefile targets, readers and assertions
- [x] 2.6 Remove the e2e runner service; Grafana on 3003
- [x] 2.7 One root `Makefile` with `UNIT=`; delete the Go Makefiles, `go-service.mk` and `platform-core/Makefile`
- [x] 2.8 Correct `AGENTS.md`, `openspec/config.yaml`, `docs/agents/project.md` and READMEs

## 3. Verification

- [x] 3.1 `openspec validate delete-unused-platform-parts --strict`, `spec_sync.py delete-unused-platform-parts --strict`
- [x] 3.2 `ci_local.sh specs features repo proto`
- [x] 3.3 Unit suites of the touched units
