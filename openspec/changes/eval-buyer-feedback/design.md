## Context

Decisions for this change live in `proposal.md`; this file records later clarifications.

## Clarifications

- 2026-12-15 (human, Copilot review on `team-frontend/src/features/assistant/actions.ts`): a vote sent before team-eval has
  snapshotted the reply is no longer NOT_FOUND. team-eval keeps it pending (eval-labeling-service ER-34, ER-39..ER-42) and
  answers `stored: true`, so the existing success path keeps the button pressed; the frontend needs no change (its rollback
  only runs when the call fails).
