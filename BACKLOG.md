# Backlog

Open points that no active plan covers. Planned work is in `plans/<id>/` and `openspec/changes/<id>/`, not here.

- One line per point. A point that is done or no longer wanted is deleted; git history keeps it.
- A point waits until its trigger happens. Then it becomes an OpenSpec change.
- Ids are labels. `P`, `S`, `X` and `C` ids come from the review of 2026-12-23, `N` ids are newer. The next free one is N-39.
- The first product review is at the local git tag `archive/pm-review-2026-10`.

## Points

Every other point is planned in `plans/after-track-d/backlog.md` since 2026-12-24. The designs of the points below are there too, except for N-14 to N-19 and N-32 to N-38, which have no design yet.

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
| N-36 | Hide hand-off codes in the access logs of previews. A preview drops the ingress annotations of `buyer` and `seller`, and with them the log format that redacts the codes (`tools/devenv/agora_env.py`). | Owner | Somebody other than the owner can read the logs of a preview. |
| N-37 | One recommendation test of the AI service depends on real time: `test_service_built_with_a_disabled_flag_reports_no_arm...` in `test_factory.py` has a real stock budget of 15 ms and can turn red on a loaded machine. | Owner | The test turns red again, or the code of the recommendation service changes. |
| N-38 | Units take inputs from another context (mostly contract samples). PR 171 lists them as known exceptions, `BORROWED` in `tools/devenv/pipeline.py`. Package B3 of `plans/context-deploy` is meant to remove them. | Owner | B3 is done and the list is not empty. |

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
