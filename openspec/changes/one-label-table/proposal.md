## Why

- The words of an enum stand in the views of the contract package and in copies in the apps, so one value can read two ways.
- The apps have no way to read a second language: every table holds Vietnamese text next to the code that uses it.

## What Changes

- A table per language, `views/labels/vi.ts` and `en.ts`, read through `labelOf`, with Vietnamese as default.
- The tables of the views of the contract package move there. Their functions take an optional language.
- A test walks the enum of every table in both languages.

## Capabilities

### Modified Capabilities
- `typed-app-values`

## Impact

`packages/web/contract`, and the callers of the voucher state words and of the screen flag text in `apps/admin` and `apps/seller`. No contract, SQL, event or configuration change.

## Non-goals

- No language switch on screen.
- No change to the words a screen shows.
- No change to order, shipment, return, payment and wallet words.
- Parcel states stay in `views/parcels`.

## Non-functional requirements

- Labels are constant tables; no new call and no new dependency. The tables import the enums as types only, so they add no generated message to a client bundle.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The codes come from the services. An unknown one is never echoed to the page; it reads as unknown, and a code that names an object property does too.
- The words decide nothing: actions stay bound to the codes.
