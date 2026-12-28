## 1. Checks of each part

- [ ] 1.1 `ci.yaml` of each part, `tools/ci/parts.py`, the job images, the workflow
- [ ] 1.2 `kfake` in testkit; tests that need a store are skipped without Docker
- [ ] 1.3 Every third-party image pinned, `tools/ci/images.py`

## 2. Push and merge

- [ ] 2.1 `tools/ci/push.py`, `gate_stamp.sh`, the hook
- [ ] 2.2 `pipeline.py ci` builds without tests; a merge of a green tree is not tested again

## 3. Dev

- [ ] 3.1 `dev: auto`, the settings for e2e, the e2e after a release

## 4. Documents

- [ ] 4.1 Specs, feature manifest, `docs/asdlc`, `infra/cluster/README.md`, skills

## 5. Proof on this machine

- [ ] 5.1 A change in one context starts only its jobs; a broken function in `packages/go` makes the compile red; no job starts a store
- [ ] 5.2 A red job stops the push to GitHub, and its fix opens it
- [ ] 5.3 A merge reaches `dev` without a form, and a broken flow makes the run red with the name of the scenario
