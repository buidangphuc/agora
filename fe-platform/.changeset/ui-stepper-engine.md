---
"@fe-platform/ui": minor
---

Add `useStepperEngine`, a headless hook for multi-step client flows: one status union (`idle`, `validating`, `submitting`, `error`), per-step `validate` with an `AbortSignal`, ordered `next`/`back`/`goTo` that cannot skip an unvalidated step, `invalidateFrom`, a locked `submit`, and late results dropped after navigation, reset or unmount. It renders nothing; pair it with `Stepper`.
