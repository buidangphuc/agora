## Why

Vietnamese buyers write a budget as "1tr2", "1tr250", "1 triệu 200 nghìn" or "1.500k". The assistant reads no ceiling from
the first two, 1000000 from the third and 1500 from the last. The cards are then too expensive, or there is none at all.

## What Changes

- The budget phrase reads a million amount followed by its thousands, compact or spelled out, as one amount.
- A number grouped by thousands before a thousand unit is a grouped number: "1.500k" is 1500000. "1.5k" stays 1500.
- The check of the prices in a reply uses the same functions, so it reads "1.500k" the same way.

## Capabilities

### Modified Capabilities
- `ai-assistant-grounding`

## Impact

`contexts/ai/ai` only. No contract, data, event or configuration change.

## Non-goals

- "1 triệu 200" without a unit and "1 triệu rưỡi" still read as 1000000.
- A bare number after "dưới" stays an amount in dong, as in "under 300000".

## Non-functional requirements

- Parsing stays in process, with regular expressions of bounded repetition and no extra call.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The message is untrusted text. It only yields an integer ceiling or none; a malformed amount yields none and does not fail the call.
- Authorization is unchanged.
