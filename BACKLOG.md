# Backlog

Open points that no active plan covers. Planned work is in `plans/<id>/` and `openspec/changes/<id>/`, not here.

- One line per point. A point that is done or no longer wanted is deleted; git history keeps it.
- A point waits until its trigger happens. Then it becomes an OpenSpec change.
- Ids are labels. `P`, `S`, `X` and `C` ids come from the review of 2026-12-23, `N` ids are newer. The next free one is N-55.
- The first product review is at the local git tag `archive/pm-review-2026-10`.

## Points

Every other point is planned in `plans/after-track-d/backlog.md` since 2026-12-24. The designs of the points below are there too, except for N-14 to N-19 and N-32 to N-49, which have no design yet.

| Id | Point | Owner | Trigger |
|---|---|---|---|
| P2-Q29 | Connect a real payment provider and compare its records with ours every day (package K5). The flow with a mock provider is planned. | Owner | A merchant account exists. |
| P2-Q28 | Check identities with a real eKYC vendor. An admin reviews the documents by hand today. | Owner | The owner decides to launch to the public. |
| P2-Q15 | Magic Listing reads the product photo (package P6). Prices from comparable listings are planned. | Owner | The ai service gets a model that reads images, and about 30 real product photos exist to judge it. |
| P2-Q26 | Rank search results with a model learned from impressions and clicks. | Owner | Real buyers search every day and their clicks are recorded. |
| P2-Q36 | Send reminders outside the app (flash sale, check-in, abandoned cart), by email first. | Owner | The owner has a real sender account. The password reset mail works since 2026-12-25, with the mock sender. |
| N-01 | Mobile app. The contract, tokens and validation can be shared; the screens cannot. | Owner | The owner decides to build one. Start with a trial of login, session refresh and one listing page. |
| N-14 | Separate switches for the shopping assistant and for each payment method. Today only checkout and flash sale can be turned off without a deploy (`checkout-enabled`, `flash-sale-enabled`). | Owner | A real payment provider or a real language model is to be connected. |
| N-15 | Rotate the JWT signing key without a break. ADR-0006 describes a key set that lists the old and the new key, but identity publishes only the key it signs with. | Owner | The owner plans a public launch, or the key must be replaced. |
| N-16 | A limit on what the AI may cost per day, in money. Today the chat has a limit per user in replies, and nothing adds up the cost. | Owner | A real language model is to answer buyers (package C7). |
| N-17 | Show which searches return nothing, and how often. The search report counts only searches that showed a result. | Owner | Real buyers search every day. |
| N-18 | Measure how fast the pages load and respond for real visitors (LCP, INP, CLS). | Owner | The owner plans a public launch. |
| N-19 | Delete old carts and uploaded images that no listing uses. Nothing removes them today. | Owner | The tables or the bucket grow noticeably, or a retention period is set. |
| N-32 | The buyer sees the discount of a bundle on each order line. Today the lines of the buyer's order pages show the price before the discount, so they do not add up to the total; the seller's pages show the net amount. | Owner | The owner wants both sides to show the same line amounts. |
| N-33 | A limit on how many images one seller can store, and a check that the content of an uploaded file matches its type. Today each file is limited to 10 MB, but not their number. | Owner | The bucket grows noticeably, or the owner plans a public launch. |
| N-34 | A Vietnamese title on the shopping assistant page. It shows "RAG AI COPILOT", although listing search in the AI service was removed. | Owner | The owner chooses the text. |
| N-35 | A backup of the databases. PR 171 removes the old backup job with the old cluster stack, and no environment gets a new one. Package C9 (restore drill, wave 9) was designed on that job and must be read again first. | Owner | An environment is to keep real data. |
| N-37 | One recommendation test of the AI service depends on real time: `test_service_built_with_a_disabled_flag_reports_no_arm...` in `test_factory.py` has a real stock budget of 15 ms and can turn red on a loaded machine. | Owner | The test turns red again, or the code of the recommendation service changes. |
| N-38 | Units take inputs from another context (mostly contract samples). PR 171 lists them as known exceptions, `BORROWED` in `tools/devenv/pipeline.py`. Package B3 of `plans/context-deploy` is meant to remove them. | Owner | B3 is done and the list is not empty. |
| N-39 | Try by hand that a review shown again after a hide reaches the warehouse export and the feature run. The tests cover each part; the whole way was never run (change `review-unhide`, task 5.3). | Owner | The export or the features of reviews are changed or used. |
| N-40 | A delivery service (`logistics`). Shipping is a stopgap in `order` since 2026-12-30: one fixed rule by province and region, no carrier, no weight, no rate that staff can edit. The order already keeps its sending province and promised day, and `CalculateShippingFee` is the only place with the rule. | Owner | The owner starts it, or a real carrier is chosen. |
| N-41 | A service `taxonomy` (context catalog) for categories with admin writes, then tags from Redis and `seed.py`, then colour and size lists; permissions `taxonomy.view`, `taxonomy.edit`. Today one vocabulary lies in four places that nobody can edit, and `category_id` is not checked. First of the services of ADR-0026. | Owner | The owner starts it. |
| N-42 | A service `monetisation` (context growth) for plans, subscriptions and ads, about 7,600 Go lines with tests; permissions `plan.*`, `ad.*`. Today an outage of `promotion` stops every new listing. | Owner | N-41 is done, or the owner starts it. |
| N-43 | A service `cases` (context community) for disputes, then support requests, reports, reasons and prohibited terms. `dispute.*` and `report.*` keep their names, `support.*` is new. Customer care cannot read chats or take support requests today. | Owner | N-42 is done, or the owner starts it. |
| N-44 | Rules that staff can edit, each a small change in its present service with a table, dates of validity, a screen and a permission: commission and payout rules (`payment`), return policy (`order`), legal documents (`identity`), message templates (`notification`), programmes, xu rules and banners (`promotion`). | Owner | Staff need to change one of them without a release. |
| N-45 | Employees of a shop, and several shops per owner. Employees: a table of members in `shop`, read by `canManage(principal, shop)`. Several shops: checkout, vouchers, follows, reviews and chat go by `shop_id` first, then the unique index on `owner_id` goes. | Owner | Sellers ask for it. |
| N-46 | A second person for actions that move money: a refund, a refund marked as paid by hand, a return, a dispute decided for the buyer, a large platform voucher. The service that owns the money gets a state "waiting for a second person"; the rule is "not the person who asked". | Owner | More than one person works on money. |
| N-47 | Finer staff rights: by category, region or amount, end dates of a membership, group leads who add members, an audit log that shows a team only its own area. | Owner | Two groups need a difference that the present permissions cannot make. |
| N-48 | `staging` is off since 2026-12-29 and holds an older release. Its listings have no shop, so a migration of `listing` fails there: reset its data before the next release. | Owner | The owner wants `staging` back. |
| N-49 | The CI tests `ai` only when a file of `ai` changes, so a change of `contracts/` can break its stubs or a test unseen. It happened with the shipping fee (PR 211). | Owner | The next change of a `.proto` that `ai` uses. |
| N-50 | Compare the warehouse with its sources every night: orders and stock of `order` and `listing` against `order_facts_net` and `stock_current`. The shared job needs Postgres, which `analytics` has not, so it belongs to `order`. Today a lost event is not noticed. | Owner | The owner starts it, or a figure of a seller does not match his orders. |
| N-51 | The demand forecast leaves out the days on which a product was sold out. It takes them as days without demand, so goods that often sell out are forecast too low. `stock_spells` has the days since 2027-01. | Owner | The warehouse has about two months of stock history. |
| N-52 | A longer window for cash orders in the reports of recommendations and search. An order that the timer completes, 7 days after the delivery, is never credited there, because the longest window is 168 hours. | Owner | The owner compares recommendation models by their sales. |
| N-53 | The stock report shows a unit that came back from a return both in the stock and in the units sold in 30 days, until all goods of its order are back. So the days that the stock lasts read too low for such a product. `analytics` reads the sums of an undo and not its lines (decided with M6). | Owner | A seller plans restocking by this figure and returns of some units are common. |
| N-54 | `AddToCart` of `order` accepts a listing with variants without a variant, or with an unknown one, and sells it at the price of the listing. The buyer app asks for the variant first; another client can skip that. | Owner | Before the first real order, or the next change of the cart. |

## Questions for the DPO and legal

All questions are in one Vietnamese document that the owner sends: [docs/legal/cau-hoi-dpo-phap-che.md](docs/legal/cau-hoi-dpo-phap-che.md). The proof of each statement is in the [check table](docs/legal/cau-hoi-dpo-phap-che.check.md), which is not sent. A new question goes into these two files, not here. Read the check table again before the document is sent. An answer that changes the behaviour becomes an OpenSpec change.

| Questions | Group | Backlog ids | What follows the answer |
|---|---|---|---|
| PL-1, PL-4 | Law, deadlines, years to keep transactions | P2-TL-LAW.1, P2-TL-LAW.5 | A notice when an erasure is put off; purge jobs for orders, ledger, payouts, consents, chat and referrals |
| PL-2 | Seven legal texts, operator details, KYC consent | P1-07, P2-TL-LEGALTEXT, S-67 | The texts with a new version in the files and the build arguments together; a stored KYC consent |
| PL-3 | Prohibited goods | P1-15 | One list for `terms.txt` and the legal page |
| PL-5 to PL-8 | Xu and discounts paid by the platform | none | The programme text; the limits of xu at checkout (K8b to K8f); tax documents |
| DL-1 to DL-4 | Consent and tracking | P2-TL-LAW.2, P2-TL-LAW.3, P1-09.4, P1-09.10 | Which ids and events stay without consent; which cookies ask first |
| DL-5 to DL-9 | Erasure | P2-TL-LAW.4, P2-TL-IMAGES, X-46, P2-TL-LAW.8, P1-09.9 | Other ids in the kept rows, deletion of images, an end for training files |
| DL-10 to DL-15 | Retention and basis | P1-09.1, P1-09.2, P1-09.5, P1-09.11, P2-TL-LAW.7 | Purge jobs for the data without a limit; a record of exports; which fraud signals are allowed |
| DL-16 | Identity documents | P2-TL-LAW.6 | The retention of accepted and unreviewed documents |
| DL-17, DL-18 | Data to others and abroad | P1-09.3, P1-09.8 | Real GA4 keys; a real language model and labels on real conversations |
| DL-19 to DL-23 | Access by staff and sellers | P1-10, P1-09.6, P1-09.7, P1-09.12, P1-09.13 | A purge of the audit log, a minimum group size, rules for packing slips |
