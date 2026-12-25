## Why

`eval` learns from a click on a product card whether an answer of the shopping assistant helped. It looks for a column
`action` and an event `card_click` in the Parquet export of `analytics`. Nothing in the repository writes either, so every pull
fails on the real export: no weak label is stored and the card click rate of the A/B dashboard stays empty.

The buyer app reports the cards of an answer as an item list, but not the click on one of them, so the placement
`assistant.suggestions` has impressions and never a click.

## What Changes

- The buyer app sends `select_item` when a buyer clicks a card in an answer, with the fields of the card impression: listing,
  position, placement `assistant.suggestions`, the id of the answer and the model version. `ai_interaction` stays as it is.
- `eval` reads `tracking_events.parquet` with the columns that `analytics` exports. A `click` with that placement is a card
  click, an `impression` with it is a shown card. Other files of the export folder are not read.
- A file written by the export of `analytics` is kept as a contract fixture. A test of `analytics` compares it with a fresh
  export, and a test of `eval` runs the pull on it.
- Compose mounts the export volume in `eval`, read-only.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `buyer-ai-surfaces-ui`: a card click is reported.
- `eval-covert`: which file and which rows of the export count.
- `tracking`: the exported rows of assistant cards are a contract.

## Impact

- `apps/buyer`, `contexts/ai/eval`, tests of `contexts/analytics/analytics`, `infra/compose/services.yaml`, `units.yaml` and
  the export helper of the eval e2e steps.
- No proto change and no new event type: `select_item` is the event of every other listing card, and the gateway maps it to
  `click`.
- The click also reaches the other readers of `click` and `select_item`: GA4 (with analytics consent), the comparison with
  GA4, the recommendation report, which now has a click rate for the placement, and, with consent to personalisation, the
  features and training data of recsys.

## Non-goals

Add to cart after an answer. `add_to_cart` is sent on the product page and carries no answer id, so it cannot be joined, and
the add-to-cart rate of an arm stays 0. Deploying `eval` on the cluster.

## Non-functional requirements

- One event per click, sent through the batched beacon queue, so navigation is not delayed.
- A pull reads four columns of the file instead of all of them.
- A click delivered twice is stored once by `event_id`, and an answer counts at most one click whatever the number of events.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `select_item` with listing, position, placement, answer id, model version | `analytics.events`, `tracking_events`, its Parquet export | personal, behavioural | analytics, quality of answers | 13 months (`TRACKING_RETENTION_MONTHS`) |
| Weak label and daily counts | `eval_labels`, `eval_ab_daily` | personal (label), aggregate (counts) | quality of answers | unchanged |

No question, answer text or contact data is sent. The user id comes only from the envelope, as for every tracking event.
Consent rules are unchanged: the gateway stamps the consent state, and `eval` uses only rows of users whose analytics consent
identity confirms.

## Threat model

- Asset: which products a buyer opened after a question.
- Abuse: a beacon carries free text. The event has only the fields above, and a test searches the wire for the question and
  the answer.
- Abuse: an erased buyer stays in the export. The erasure of `analytics` re-keys every tracking row of the user whatever its
  type, also one that arrives later; a test covers the click.
- Residual risk: a client can send a click with any answer id, as with every beacon. It can change one weak label, never a
  human label.

## Rollout and rollback

No migration. An export without clicks still reads. Rolling back is a revert; stored clicks stay valid tracking events.
