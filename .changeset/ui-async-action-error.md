---
"@fe-platform/ui": minor
---

`useAsyncAction` logs a thrown task and passes it to the `onError` of the new `AsyncActionProvider`; a Next.js redirect or not-found is not reported. `run()` returns the same value as before.
