## 1. Service

- [x] 1.1 Pin access per forwarded principal on the old service; verify `TestShareLinkAccessPerForwardedPrincipal`
- [x] 1.2 One initial migration; `pg_dump` of the old histories and of the new file are equal on Postgres 16
- [x] 1.3 Erasure of both in one transaction; verify `TestEraseUserBlanksTheCreatorAndKeepsTheLinks` and `TestEraseUserRollsBackBothWhenTheShareLinksFail`
- [x] 1.4 Move the RPC server, use case, store, settings and tests; delete `team-sharing`

## 2. Callers and deployment

- [x] 2.1 Gateway uses the referral address; verify `TestShareLinkCallsUseTheReferralAddress`
- [x] 2.2 Compose, Postgres init, topics, GitOps, image map and their tests
- [x] 2.3 e2e steps read `referral_db` and wait for the group `team-referral-erasure`

## 3. Documents

- [x] 3.1 ADR-0022, `contexts.yaml`, `CONTEXT_MAP.md`, `AGENTS.md`, READMEs, runbooks, `FEATURES.yaml`
- [x] 3.2 `openspec validate merge-sharing-into-referral --strict`, `spec_sync.py merge-sharing-into-referral --strict`
