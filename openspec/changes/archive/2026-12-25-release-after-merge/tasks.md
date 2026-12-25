## 1. Cancelling on the host runner

- [x] 1.1 Trial on Gitea: a cancelled run stops its child processes; overlapping forms and merges lose no request

## 2. Which contexts are released

- [x] 2.1 [unit] Red tests: `ci.yaml`, independence, selection, failures
- [x] 2.2 `tools/devenv/pipeline.py`, the `ci.yaml` files and the check in the gate

## 3. Workflows

- [x] 3.1 [unit] Red tests: main workflow, forms
- [x] 3.2 `release.yaml`, `deploy.yaml`, `rollback.yaml`

## 4. Proof on kind with a runner

- [x] 4.1 A merge appears in `dev`; a merge during a release is not lost; a `manual` context waits for the form
- [x] 4.2 A rollback stops an automatic run, stays after the next automatic run, and the rest is made up for
- [x] 4.3 A broken build leaves the old version running and the run is red

## 5. Documents

- [x] 5.1 README, plan, feature manifest and floor
