## Why

The cookie box is fixed over the product buy bar and the checkout bar, its buttons are lower than 44 px, and accept stands out over refuse. The project statement is a paragraph on every page.

initiative: ui-system (round R2, LEGAL). Decision 5 of the owner. It waits for whoever answers for the legal text, and is built as one branch so that one revert removes it.

## What Changes

- The first visit shows a compact box: one sentence that names the three purposes, a link to the privacy policy, and refuse and accept with equal weight. The groups and "Lưu lựa chọn" are one tap away under "Tùy chỉnh". The footer link opens them directly.
- The box stands above the bottom bar, on the notice layer.
- The project statement is one line with a link to `/thong-bao-du-an`, which holds the full text.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `consent`: the first view of the banner, its place, and the project notice.

## Impact

`apps/buyer`: `features/consent`, `features/notice`, the route `/thong-bao-du-an`, one line of the consumer shell. The e2e step of the banner. No service, no contract, no cookie format change.

## Non-goals

- The legal pages, the footer and the acceptance dialog.
- The bottom bars themselves.

## Non-functional requirements

- The buttons of the box and the link of the notice are at least 44 px high.
- The box is a fixed layer and does not shift the page.
- A box with its groups open does not grow higher than 24 rem or the screen above the bottom bar; its text and groups scroll and the three buttons stay.

## Data classification

No new personal data. The consent cookie and the ledger call are unchanged.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The buyer's choice | Tampering with the choice by design: accept is easier than refuse | Refuse and accept have the same look, size and place |
| Consent | Repudiation: something stored before a choice | No cookie and no ledger call until a button is used; `Escape` records nothing |

## Rollout and rollback

Released with the buyer app. Rollback is one revert of the branch.
