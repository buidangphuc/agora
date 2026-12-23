## 1. Lost refresh response (R1)

- [x] 1.1 Red test: a replay in the grace returns the successor of the lost response; verify `TestRefreshLostResponseReplayReturnsSameSuccessor`
- [x] 1.2 Successor token by HMAC, returned only when its hash is live, grace 60 s; verify `TestRefreshGraceReturnsSameSuccessor`, `TestRefreshGraceBoundary`, `TestRefreshGraceReplayAfterKeyChangeReturnsAccessOnly`
- [x] 1.3 `REFRESH_TOKEN_HMAC_SECRET` in config, example file, compose, Vault seed and README; verify `TestRefreshTokenSecretRequiredInEveryEnv`, `TestStrictEnvRefusesDevRefreshTokenSecret`, `test_vault_seed_generates_and_keeps_the_refresh_token_secret_for_identity_only`

## 2. Older generations (G19)

- [x] 2.1 Red test: a token two rotations old revokes the session once; verify `TestRefreshOlderGenerationRevokesSession`
- [x] 2.2 Migration `0025_used_refresh_tokens`, recording on rotation, purge by cascade; verify `TestUsedRefreshTokensArePurgedWithTheSession_Postgres`, `TestOlderGenerationConcurrentReplayWritesOneEvent_Postgres`, `TestOlderGenerationOnExpiredSessionChangesNothing_Postgres`, `TestMigration0025UpDown_Postgres`

## 3. Contract, frontend and e2e

- [x] 3.1 Proto comment in platform-core and every vendored copy, regenerated `api-client` stubs and tarballs; verify `TestRefreshSession_DocComment_Scenarios_ErrorContractAndGrace` and the consumer copy tests
- [x] 3.2 Check the refresh middleware of the three frontends and the fe-platform template against the new replay answer: a non-empty `refresh_token` replaces the cookie, an empty one keeps it, so no code change; verify the S5 and S19 tests of `team-frontend/src/middleware.test.ts` and the seller, admin and session package tests
- [x] 3.3 Update the reuse scenario to 61 s and turn the S19 journey into the renewed cookie, `scenario: "S27 Grace replay renews the refresh cookie"`; the suite runs once at the end of the plan
