## Why

An account can be erased, but the notes that staff typed about that person stay: in disputes, report decisions, referral reviews, parcel moves, refunds paid by hand and the audit log. The owner decided (2027-01-02, decision 17) to keep the code and delete the note, in the audit log too. The decision waits for the DPO, so it is one merge commit that can be reverted alone.

initiative: ui-system (wave R3, ERASE)

## What Changes

- `UserErased` empties the staff notes about the account in `engagement`, `referral`, `logistics` and `payment`. Codes, actor, time and money facts stay.
- `audit` consumes `identity.events` and empties the note keys of the audit metadata about the account.
- `engagement` keeps the seller of each published listing in `listing_owners`, which a take-down does not delete.
- `engagement` and `referral` write `about_user_ids` into the audit metadata of decisions that carry a note.
- `report.resolve` also writes `erasure_reporter_id`. `audit` shows it to no reader, removes it when the reporter is erased, and removes it after the term of closed reports. This changes `report-resolution`, which kept the reporter id out of the audit metadata (owner decision of 2027-01-02).

## Text typed about an account that can be erased

### Columns

| Column | Who types | On erasure of the account it is about |
|---|---|---|
| `order_db.order_undos.note` | seller or staff | emptied (before this change), buyer or seller |
| `order_db.order_undos.cash_close_note` | staff | emptied (before), buyer or seller |
| `order_db.order_dispute_holds.close_note` | staff | emptied (before), buyer or seller |
| `order_db.order_returns.reason` | buyer | emptied (before) for the buyer; kept when the seller is erased (the buyer's words) |
| `order_db.orders.shipping_address` (JSON: `recipient_name`, `phone`, `street`, `ward_name`, `province_name`) | buyer | emptied (before) |
| `order_db.seller_cod_flags.note` | staff | row deleted (before) |
| `engagement_db.disputes.resolution` | staff | **emptied now**, claimant or defendant |
| `engagement_db.disputes.reason` | claimant | emptied (before) for the claimant; kept for the defendant (the claimant's words) |
| `engagement_db.reviews.hide_reason` | staff | emptied (before), the author |
| `engagement_db.reports.resolution_note` | staff | **emptied now**, the seller of the reported listing |
| `engagement_db.reports.note` | reporter | row deleted (before) for the reporter; kept for the seller |
| `engagement_db.reviews.comment` | buyer | kept, author anonymised (`engagement-user-erasure`) |
| `engagement_db.product_questions.question_text`, `product_answers.answer_text` | buyer, seller | kept, author anonymised (`engagement-user-erasure`) |
| `engagement_db.review_replies.body`, `collections.name` | seller, buyer | row deleted (before) |
| `payment_db.provider_refunds.note` | staff | **emptied now**, the buyer of the money |
| `payment_db.provider_refunds.bank_reference` | staff | kept: the proof of a bank transfer |
| `payment_db.payout_requests.account_number`, `account_name` | seller | emptied (before) |
| `referral_db.referral_rewards.note` | staff | **emptied now**, referrer, referee or seller |
| `logistics_db.parcel_events.note` | staff | **emptied now**, buyer or seller of the parcel |
| `listing_db.listings.title`, `description`, `moderation_note` | seller, staff | listing deleted (before) |
| `listing_db.storefronts.config` (JSON), `bundles.title` | seller | bundles deleted (before); storefronts are the seller's content and are not part of this change |
| `shop_db.shops.name`, `tagline`, `theme`, `suspend_reason` | seller, staff | row deleted (before) |
| `identity_db.users.display_name`, `status_reason` (a code), `user_addresses.*` | person, staff | emptied or deleted (before) |
| `identity_db.staff_groups.description` | staff | kept: it is about a group, not a person |
| `verification_db.kyc_submissions` | person, staff code | row and documents deleted (before) |
| `chat_db.chat_messages.content`, `payload`, `sender_name`, `chat_threads.last_message_text` | buyer, seller | emptied (before) |
| `notification_db.notifications.title`, `body`, `params` (JSON) | service | rows of the user deleted, chat notices about a sender neutralised (before) |
| `search_db.saved_searches.query`, `filters` (JSON) | buyer | deleted (`search-user-erasure`) |
| `eval_db.eval_labels.critique`, `edited_answer` | labeller, about a conversation | rows of the buyer's traces deleted (before) |
| `eval_db.eval_review_items.question`, `answer`, `cards` (JSON), `reason`; `eval_items.question`, `answer` | person, staff | rows of the buyer's traces deleted (before) |
| `ai` chat history (Redis) | person | deleted (before) |

### Keys of `audit_db.audit_events.metadata`

| Action | Key with typed text | On erasure |
|---|---|---|
| `user.set_status` | `note` | **emptied now**, the target user |
| `listing.moderate` | `note` | **emptied now**, `seller_id` |
| `review.hide`, `review.unhide` | `reason` | **emptied now**, the author (`about_user_ids`) |
| `dispute.resolve` | `resolution` | **emptied now**, claimant or defendant (`about_user_ids`) |
| `report.resolve` | `resolution_note` | **emptied now**, the seller of the listing (`about_user_ids`) or the reporter (`erasure_reporter_id`, removed with it) |
| `referral.reward_resolve` | `note` | **emptied now**, referrer, referee or seller (`about_user_ids`) |

The other keys of every action hold codes, numbers and ids. `shop.set_suspension` holds the length of the note only; `reason` of the order, payment and parcel actions and `resolution` of a referral or provider refund are codes.

## Capabilities

### New Capabilities

- `staff-note-erasure`

### Modified Capabilities

- `engagement-user-erasure`: the resolution of a dispute is emptied.
- `report-resolution`: the audit metadata of a decision names the reporter for the erasure.

## Impact

`contexts/audit` (first consumer: `KAFKA_BROKERS`, `IDENTITY_EVENTS_TOPIC`, `AUDIT_ERASURE_CONSUMER_GROUP`, `AUDIT_ERASURE_DLQ_TOPIC`; first job: `REPORT_RETENTION_DAYS`, `REPORT_SWEEP_INTERVAL`, which must match `engagement`), `packages/go/pkg/auditx` (the key name), `contexts/community/engagement` (migration `0006`), `contexts/growth/referral` (migration `0003`), `contexts/logistics`, `contexts/payment` (migration `0016`), `infra` (topic, compose).

## Non-goals

- Text that another person typed in their own name, and content that the product keeps on purpose.
- A note typed after the account was erased.
- A report resolved between the erasure in `audit` and the erasure in `engagement`: the audit event keeps the hidden reporter id and the note; the id leaves after the term of closed reports.
- A report about a listing that `engagement` never saw as published when the note is typed has no seller in the audit log.
- The audit copy of a `report.resolve` note about a reporter whose account is erased after the term: the log no longer names the reporter then, as `reports` does not.
- A `listing.events` record published before the seller's erasure and applied after it. It stores the seller in `seller_listings` and `listing_owners` again; the later `DELETED` event clears only `seller_listings`, so the internal seller id, with no note, stays in `listing_owners`.
- Audit rows written before this change, which have no `about_user_ids`. There is no production data.

## Non-functional requirements

- One `UPDATE` per table inside the erasure of each context; a redelivery changes nothing.
- The audit erasure retries until it is stored; an unreadable record goes to `identity.events.audit.dlq`.

## Data classification

Personal data: free text about a person (staff notes), removed on erasure. `about_user_ids` is a new audit key with internal user ids (pseudonymous personal data), readable only with `audit.view`, which is what lets the erasure find a row. `erasure_reporter_id` is the internal id of a reporter (pseudonymous personal data): stored only for the erasure, answered to no reader, removed on erasure of the reporter or after the term of closed reports. No log line holds a user id; the consumer logs a fingerprint.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The audit trail | Tampering: a forged `UserErased` removes the notes of staff | Only `identity` may produce to `identity.events`; codes, actor and time are never changed |
| A decision | Repudiation: staff deny a decision after the note is gone | Action, actor, target, time and reason code stay |
| Staff notes | Information disclosure: a note about an erased person stays readable | Emptied in the owning store and in the audit log |
| The identity of a reporter | Information disclosure: staff or the seller learn who reported from the audit log | `audit` drops the key from every answer; only `engagement` writes it |

## Rollout and rollback

Released once with the pull request. Emptied text does not come back.

A database that ran this change is at payment version 16, engagement version 6 and referral version 3, and the migrator only goes up: an image without those files cannot start from that version. A revert of the merge commit therefore keeps `0016_erased_refund_notes`, `0006_listing_owners` and `0003_referee_note_index`; the old code runs on that schema. With the kept migrations, the revert also keeps the expected file list in `engagement` `migrations_pg_test.go`, the schema version 3 in `referral` `sharelinks_pg_test.go` and the READMEs that describe the migrations, or those tests fail. If the schema has to go as well, a new forward migration carries the SQL of the down file.

After a revert, the old `audit` would answer `erasure_reporter_id` of the events already written. Remove it in the same step: `UPDATE audit_events SET metadata = metadata - 'erasure_reporter_id' WHERE action = 'report.resolve'` (role `audit_app`).
