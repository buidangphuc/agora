## 1. Module

- [x] 1.1 Measure image size, cold build, one-line rebuild and SDK rebuild of the two pilot units as they were
- [x] 1.2 Root `go.mod`; move the SDK to `packages/go`; one template into `packages/go/gen`
- [x] 1.3 `ci_local.sh`, `red_first.sh`, `agora_env.py`, `repo_doctor.py`, `consumer_codegen_test.sh` and the root `Makefile` read the new layout
- [x] 1.4 ADR-0023

## 2. Image

- [x] 2.1 `infra/docker/go.Dockerfile` with its allow-list; compose and `make docker` use it
- [x] 2.2 `GRPC_PORT` of `order` in the chart values, because the shared image sets no port

## 3. Pilot units

- [x] 3.1 Move the audit service to `contexts/audit/audit`, then rename its runtime to `audit`
- [x] 3.2 Move the order service to `contexts/ordering/order`, then rename its runtime to `order`
- [x] 3.3 Tests, specs, `FEATURES.yaml`, READMEs, runbooks and skills follow the names
- [x] 3.4 Delete the one-off `cmd/resync-commits` of `order`, so the image holds one binary

## 4. The other units

- [x] 4.1 Move the 12 other services to their contexts and the gateway to `edge/gateway`, then rename their runtime
- [x] 4.2 Take the highest version of each dependency into the root `go.mod`; delete the per-unit modules, templates and Dockerfiles
- [x] 4.3 Let `migrate up` of `eval` start without `GRPC_PORT`, and set `GRPC_PORT` in every chart value file of a Go unit
- [x] 4.4 Move the contract to `contracts/` with one Go template; find the contract of the base commit by its `buf.yaml`
- [x] 4.5 Delete `outbox.UpgradeSQL`

## 5. Verification

- [x] 5.1 Measure again with the same method
- [x] 5.2 Suites of `packages/go` and every Go unit; `scripts/asdlc/tests`; `ci_local.sh specs features repo proto`
- [x] 5.3 No old name outside `plans/`, `metrics/`, archived changes and ADRs
