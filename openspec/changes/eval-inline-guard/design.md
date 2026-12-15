## Context

Decisions for this change live in `proposal.md`; this file records later clarifications.

## Clarifications

- 2026-12-15 (human, Copilot review on `shopping.py`): the exported trace carries the card facts used for grounding in
  `output.cards` (the shape team-eval's snapshot reads: `{answer, cards}`), on both the direct and the deferred flag export,
  with titles through the same `RedactionPolicy`; the groundedness judge reads them from `{{output}}`. Card facts are
  listing data, not personal data. Open: `metadata.context` (see tasks 1.8).
