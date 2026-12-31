# Wave 4 of typed codes: texts leave the services

Built 2026-12-31 on `main` after PR 221 (step M2 of the money design).

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| C5a step 0, contract and label sets | none | 1 | none | A contract test pins the new fields |
| C5a lane A, notices | notices-as-codes | 1, then two minor fixes | none | A missing value replaces only the text that needs it |
| C5a lane B, plans, chat, reviews | texts-as-codes | 2 | 4 findings, all fixed: the copilot fell back to an empty preview; a log test that could not fail | The copilot button is also disabled while a thread loads |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` with stores: notification, chat, engagement, promotion, gateway | in the description of the PR |
| `next build` of buyer, seller, admin | in the description of the PR |
| `tools/ci/parts.py repo` | green |
| Search for Vietnamese sentences in non-test Go outside ordering, payment and the order notices | only the account mails, the word lists of the text checks and the category names |

Not run, and why: the e2e runs on `dev` after the merge. To look at there: `shop/shop_everywhere`, `notification/{alerts,mark_read,order_work}`, `seller/listing_moderation`, `chat/{chat_thread,chat_live_push}`, `domain/seller_erasure`, `order/{direct_refund,banned_seller_orders}`, `identity/display_name`, `seller/{seller_plans,review_reply}`, `admin/review_moderation`.

Release: contexts `messaging`, `community`, `growth`, `edge` and the web apps in one release. While an old `notification` runs beside the new one, or after a rollback, the erasure of the old one leaves `params` of a chat notice as they are; `dev` has no real data.

## Left open

| Point | Where it goes |
|---|---|
| The notices about orders, returns, refunds and payouts still have `title` and `body` | C5b, built with step M5 of the money design |
| The column `subscription_plans.features` is not read any more | a migration `promotion/0005` or later, one release after this one |
| English mails | when an account has a language |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| `make contract-breaking` compares with HEAD, so on a committed branch it proves nothing | dropped here: the CI compares with `main`; the reviewer compared with the base by hand | none |
| The second reader of the package text found 10 errors before a line was written, two of which would have corrupted notices | rule kept: a package text is checked against the code before the build | this folder |
