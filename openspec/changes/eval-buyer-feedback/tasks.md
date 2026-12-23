## 1. Code track (team-frontend)

- [x] 1.1 Sync the generated `FeedbackService` client from `eval.v1` into `team-frontend/src/generated` once `eval-contract` has landed; add a `feedback` client in `src/lib/gateway/client.ts` (all scenarios)
- [x] 1.2 Tests first, red before code: `AssistantChatView.test.tsx` cases `shows thumbs to a consenting buyer`, `sends helpful true for thumbs up`, `changes the vote`, `ignores a repeated click`, `votes replies independently`, `hides thumbs without consent`, `rechecks consent at click`, `hides thumbs from a guest`, `no thumbs without a request id`, `fails silently and rolls back`, `stored false keeps the vote`, `a failed change keeps the earlier vote`, `ignores clicks while in flight`, `vote does not block chat`
- [x] 1.3 Tests first: `actions.test.ts` `feedback action rejects without a session` and `stored false counts as success` (scenarios: The Server Action rejects a call without a session, A response with stored false is treated as success)
- [x] 1.4 `src/lib/gateway/ai.ts` (or a sibling `feedback.ts`): `recordAssistantFeedback(requestId, helpful)` wrapper with plain view types (scenarios: Thumbs up sends the reply id and helpful true, The Server Action rejects a call without a session)
- [x] 1.5 `src/features/assistant/actions.ts`: `recordAssistantFeedbackAction`; reject with no token, no logging of ids, map `stored` false with OK to `ok = true`, swallow errors and timeouts into `ok = false` (scenarios: The Server Action rejects a call without a session, A response with stored false is treated as success, A failed vote is silent and rolls back)
- [x] 1.6 `AssistantChatView.tsx`: thumbs buttons with pressed state, `readConsent().analytics` at render and at click, optimistic update with rollback, one in-flight vote per reply, no toast; `(shop)/assistant/page.tsx` passes `signedIn` from the server session (scenarios: all UI scenarios)
- [x] 1.7 `npm run check` (lint, types, vitest) green in team-frontend; no comments or raw ids in logs

## 2. E2E track (platform-e2e)

- [x] 2.1 Scenarios in `buyer_ai_surfaces.feature`: `A consenting buyer rates an assistant reply`, `The feedback id equals the beacon impression id`, `A buyer without analytics consent sees no thumbs`, `A failed vote is silent` (the last stops the real team-eval container in the scenario and restores it in teardown, as other destructive e2e scenarios do; no route mocking, per the mock-data-not-mock-services rule); steps in the matching steps module; `FEATURES.yaml` entry is added by the e2e-author
- [x] 2.2 Run in a feature env via `agora_env.py` with team-eval, gateway routes and team-ai in mock mode; only the services under test; `buildlock.sh` for builds
- [x] 2.3 `openspec validate eval-buyer-feedback --strict`, `spec_lint.py eval-buyer-feedback`, pre-commit-ci
- [x] 2.4 e2e for `An early vote is kept` in `buyer_ai_surfaces.feature` (click right after render, before the snapshot poll; assert stored true, no rollback, label after the poll); needs a live run. Backend in eval-labeling-service task 1.18 (human-approved 2026-12-15)
