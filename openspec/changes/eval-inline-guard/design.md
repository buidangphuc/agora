## Context

Decisions for this change live in `proposal.md`; this file records later clarifications.

## Clarifications

- 2026-12-15 (human, Copilot review on `shopping.py`): the exported trace carries the card facts used for grounding in
  `output.cards` (the shape team-eval's snapshot reads: `{answer, cards}`), on both the direct and the deferred flag export,
  with titles through the same `RedactionPolicy`; the groundedness judge reads them from `{{output}}`. Card facts are
  listing data, not personal data.
- 2026-12-16 (human): `metadata.context` is dropped. team-ai does not export it (the Langfuse SDK drops propagated trace
  metadata values over 200 characters); team-eval and the judges read the grounding facts from `output.cards`.
- 2026-12-16 (human): stock is left out of the exported cards. Cards carry only what the reply is grounded on (listing id,
  redacted title, price, currency, image url); `ProductCard` has no stock and the reply does not use it.
