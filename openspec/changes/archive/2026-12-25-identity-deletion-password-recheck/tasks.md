## 1. Identity

- [x] 1.1 Red test: a password replaced during the deletion request, with and without a pending deletion
- [x] 1.2 `ScheduleDeletion` compares the checked hash under the row lock; the service maps the difference to the wrong-password error

## 2. Specs and docs

- [x] 2.1 Delta, `FEATURES.yaml` and `README.md` of `identity`
- [x] 2.2 `openspec validate --strict` and `spec_sync.py --strict`
