## Why

- The tracking report, the AI report and two fields of a tracking event carry fixed sets as text, so each reader copies the words.
- `analytics` types these words by hand in Go and in SQL.

## What Changes

- The tracking report fills `health`, `issues` and `tracked_type`; the AI report fills `ai_surface`. The text fields stay filled and are deprecated.
- `TrackingEvent` gets `payment_method` and `delivery_tier`; `analytics` reads them and falls back to the deprecated text.
- Enums `AiSurface` and `AiAction`. In `analytics`, the stored words are declared once and the SQL text takes them from those constants.
- `sqlguard` also reads columns named `verdict` and `mode`, text read from JSON and the form `'word' = ANY(column)`.

## Capabilities

### Modified Capabilities
- `tracking-data-quality`
- `analytics-experiment-reports`
- `edge-tracking-collector`
- `docs-ai-data-contract`

## Impact

`contracts` (additions and deprecations only), `packages/go/pkg/sqlguard`, `analytics`, `gateway`, `engagement`, `chat`, `eval`. No stored row, event payload, metric value or
migration changes. `analytics` is released together with `gateway`, which sends the new event fields.

## Non-goals

- Removing the deprecated text fields.
- A new refusal reason, or any change of `payment.proto`.

## Non-functional requirements

- No added query or round trip: the constants are put into the SQL text when it is built.

## Data classification

Nothing new is collected or stored.

## Threat model

- No new RPC, caller or permission.
- The new event fields are enums, so they carry no free text. The values put into SQL text are constants of the code, never input.
- A stored word outside an enum is answered as unspecified, with the text kept.
