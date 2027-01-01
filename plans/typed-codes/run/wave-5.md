# Wave 5 of typed codes, with R1 of logistics

Built 2027-01-01 on `main` after PR 236 (step M5 of the money design), branch `feat/old-shipment-removal`. C5b was built with M5.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| R1, the old shipment calls | `old-shipment-removal` | 1 | none | the refusal `TRACKING_CODE_NOT_ACCEPTED` goes too, nothing can raise it |
| C3, SQL of `order`; `subscription_plans.features` | `sql-from-constants` | 1 | none | the two moves of a state and the texts that need a partial index are built from constants, not bound as parameters |
| C6b, money and order labels | `money-words-in-one-table` | 1 | none | no real wallet name was left; the cancel notes stay in their own file |
| The merged branch | all | 2 lenses | 1 minor | - |

## Results

In the description of the PR. Not run, and why: the e2e runs on `dev` after the merge.

## Left open

| Point | Where it goes |
|---|---|
| The tables `shipments` and `shipment_checkpoints`, and the `ENUM_NO_DELETE` exception for `order.proto` | R2 of `plans/logistics/packages.md`, when this runs on `dev` |
| The SQL guard does not read `CASE $2 WHEN 3`, `$2 IS DISTINCT FROM 3` and `3 = $2` | listed under "Not read" in `packages/go/README.md`; no such text exists today |
| English mails | when an account has a language |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A count of typed state numbers by search gave 18, the widened guard found 60 | the guard is the measure | `packages/go/pkg/sqlguard` |
