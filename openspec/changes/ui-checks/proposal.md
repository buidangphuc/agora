## Why

The shared controls replaced the copies, but nothing stops a new copy. The token lint passes `text-red-600`, raw controls and a direct `next/link`.
This is package CHECKS of `plans/ui-system/plan.md`, section 5.12.

initiative: ui-system

## What Changes

- `fe-checks ui` is part of `npm run check` of the four apps. It refuses raw palette classes, raw `textarea` and `select`, `confirm` of the browser, a hand-made `h1`, a second money formatter, a direct `next/link` and the spelling "Huỷ".
- One list, `EXCEPTIONS` in `packages/web/checks/src/ui.mjs`, holds each exception with its cause. An entry that nothing uses fails the tests.
- The places the rules found are fixed. New semantic colour tokens carry the brand and skeleton colours, and `BoxLink` of `ui` is the link that a screen lays out itself.
- A view may import the access sentences of the contract package.

## Capabilities

### New Capabilities

- `ui-checks`: what the web check refuses.

### Modified Capabilities

None.

## Impact

`packages/web/checks`, `packages/web/tokens`, `packages/web/ui`, and the four apps. No service, no proto.

## Non-goals

- A new look. Where a class had an opacity on a palette colour, the token has none.
- The catalogue of the adapters (finding library-11) is already built and tested.

## Non-functional requirements

- The check reads source files only and adds under a second to each app check.

## Data classification

No new data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The check itself | Tampering: a copy hides behind an exception | Each exception names file, rule and cause in one reviewed list, and a stale entry fails |
