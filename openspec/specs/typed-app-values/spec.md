# typed-app-values Specification

## Purpose
Values with a fixed set, such as payout banks, audit actions, reward reasons and refusal reasons, travel as codes that both sides know; unknown codes are refused, and people read Vietnamese labels.

## Requirements

### Requirement: A refusal names its cause by a reason code

A refusal that an app has to tell apart from another one SHALL carry a `google.rpc.ErrorInfo` whose domain is the service and
whose reason is listed in `contracts/testdata/refusal-reasons.json`. `identity` SHALL send `CURRENT_PASSWORD_WRONG` with
`PERMISSION_DENIED` for a wrong current password of `ChangePassword` and `SetMyEmail`, `TERMS_OUTDATED`,
`PRIVACY_POLICY_OUTDATED` and `EMAIL_INVALID` with `INVALID_ARGUMENT` for `Register`, and one of `OPEN_ORDERS`, `OPEN_RETURNS`,
`WALLET_BALANCE` and `PENDING_PAYOUTS` for every blocker of an account deletion. The gateway SHALL forward the domain and the
reason of every `ErrorInfo` and SHALL drop its metadata. The apps SHALL compare the reason and never the text.

#### Scenario: Typed values: A wrong current password is not a lost session
- **WHEN** a labeler calls `ChangePassword` with a wrong current password
- **THEN** the call fails `PERMISSION_DENIED` with the reason `CURRENT_PASSWORD_WRONG`, and the password stays valid
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestChangePasswordNamesAWrongCurrentPassword`, `contexts/identity/identity/internal/rpc/forced_password_change_test.go` `TestForcedChange_WrongOldPasswordKeepsFlag`

#### Scenario: Typed values: Register names the refused field
- **WHEN** a visitor registers with an outdated terms version, an outdated privacy version or an invalid email
- **THEN** the call fails `INVALID_ARGUMENT` with `TERMS_OUTDATED`, `PRIVACY_POLICY_OUTDATED` or `EMAIL_INVALID`, and the sign-up form shows the reload message or marks the email field
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRegisterNamesTheRefusedField`, `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRegisterNamesARefusedEmail`, `apps/buyer/src/features/privacy/identityRefusals.contract.test.ts` `$reason has its own text`

#### Scenario: Typed values: Every blocker of a deletion is named
- **WHEN** a user with an open order, an open return, a balance and a pending payout asks for the deletion
- **THEN** the call fails `FAILED_PRECONDITION` with the four reasons and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRequestAccountDeletionNamesEveryBlocker`

#### Scenario: Typed values: The gateway forwards every reason
- **WHEN** an upstream refuses with two `ErrorInfo` details, one of them with metadata
- **THEN** the client receives both domains and reasons and no metadata
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestEveryReasonOfAnUpstreamReachesTheClient`

#### Scenario: Typed values: The reasons of identity are in the shared table
- **WHEN** `identity` sends a reason that `refusal-reasons.json` does not list, or the table lists one that no service sends
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`

### Requirement: The audit catalogue is closed

The actions and target types of an audit event SHALL be constants of `packages/go/pkg/auditx` that equal
`contracts/testdata/audit-catalogue.json`. `WriteAuditEvent` SHALL refuse any other action or target type, an empty one included,
with `INVALID_ARGUMENT` and store nothing. The services SHALL use the constants. `/admin/audit` SHALL offer both filters as
selects over the same lists with Vietnamese labels, and SHALL show the Vietnamese name beside the code in the table.

#### Scenario: Typed values: An unknown audit name is refused
- **WHEN** a service writes an event with the action `review.hidden`, the target type `Review` or no target type
- **THEN** the write fails `INVALID_ARGUMENT` and the log stays empty
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/catalogue_test.go` `TestWriteAuditEventRefusesANameOutsideTheCatalogue`, `contexts/audit/audit/internal/audit/audit_test.go` `TestWriteValidation`

#### Scenario: Typed values: Every name of the catalogue is accepted
- **WHEN** a service writes each action and each target type of the shared list
- **THEN** every write succeeds
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/catalogue_test.go` `TestWriteAuditEventAcceptsEveryNameOfTheCatalogue`, `packages/go/pkg/auditx/catalogue_test.go` `TestTheCatalogueIsTheSharedList`

#### Scenario: Typed values: No service writes a literal audit name
- **WHEN** a service builds an audit event with a literal, or the shared list holds a name that no service writes
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/audit_catalogue_contract_test.go` `TestEveryAuditEventUsesTheCatalogueConstants`

#### Scenario: Typed values: The audit filters are selects
- **WHEN** an admin opens the audit page for cancelled flash sales
- **THEN** both filters are selects that show "Flash sale" and "Hủy flash sale", and their options equal the shared list
- **VERIFIED BY**: `apps/admin/src/features/admin/AuditLogView.test.tsx` `offers the two fixed sets as selects with Vietnamese labels`, `apps/admin/src/features/admin/domain/auditCatalogue.contract.test.ts` `offers exactly the actions and target types that audit accepts`

### Requirement: The reward reason is an enum

`ReferralReward` SHALL carry `ReferralRewardReason reward_reason = 7`; the string `reason` is deprecated and never set. The column
SHALL accept only the known reasons. The buyer app SHALL show a Vietnamese title for the reason and a general title for an unknown one.

#### Scenario: Typed values: A reward has a typed reason
- **WHEN** a reward of a first order is listed, and a row with another reason is written
- **THEN** the reward has `REFERRAL_REWARD_REASON_INVITEE_FIRST_ORDER`, and the database refuses the other row
- **VERIFIED BY**: `contexts/growth/referral/internal/store/store_test.go` `TestMigrationsApplyAndPostgresRoundtrip`, `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestInitialMigrationSetsDefaultsChecksAndIndexes`

#### Scenario: Typed values: The reward history is in Vietnamese
- **WHEN** a buyer with a reward for a first order opens the referral page
- **THEN** the entry is titled "Bạn bè hoàn tất đơn hàng đầu tiên", and one with an unknown reason "Phần thưởng giới thiệu"
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/referral.test.ts` `S18 maps status and formats release_at as dd/MM/yyyy in Asia/Ho_Chi_Minh`

### Requirement: Search refuses a filter it does not know

`SearchListings` SHALL accept only the filter keys `category_id`, `seller_id`, `currency`, `status`, `in_stock`, `tag.<group>` and
`sku.<group>`; any other key SHALL fail with `INVALID_ARGUMENT` before the index is read. A saved search SHALL also accept
`min_price`, `max_price` and `min_rating`, whole numbers of 0 or more, and `RunSavedSearch` SHALL apply them as the price range and
the rating floor.

#### Scenario: Typed values: An unknown filter key is refused
- **WHEN** a client searches with the filter `category` or `min_price`
- **THEN** the call fails `INVALID_ARGUMENT` and the index is not read
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/filter_keys_test.go` `TestSearchRefusesAnUnknownFilterKey`, `contexts/catalog/search/internal/rpc/filter_keys_test.go` `TestSearchAcceptsEveryKnownFilterKey`

#### Scenario: Typed values: A saved search that cannot run is not saved
- **WHEN** a user saves a search with an unknown key or a price that is not a whole number, or runs one that was stored earlier
- **THEN** the call fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/filter_keys_test.go` `TestSaveSearchRefusesAFilterItCannotRun`, `contexts/catalog/search/internal/rpc/filter_keys_test.go` `TestRunSavedSearchRefusesAStoredUnknownKey`

#### Scenario: Typed values: A saved price range is applied
- **WHEN** a user runs a saved search with `min_price`, `max_price` and `min_rating`
- **THEN** the index gets the price range and the rating floor and no filter of these names
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/filter_keys_test.go` `TestRunSavedSearchAppliesTheStoredPriceRange`

### Requirement: Facet buckets carry numbers and names

A price-range bucket SHALL carry `price_from` (inclusive) and `price_to` (exclusive), absent when unbounded; its `key` is an opaque id.
A tag bucket SHALL carry in `label` the name that the tag classifier gave the tag; the slug stays the filter value. The buyer app
SHALL link `minPrice = price_from` and `maxPrice = price_to - 1` and SHALL show the label, or the slug as words when it is empty.
The facet groups of the classifier SHALL equal `contracts/testdata/facet-groups.json`, and the app SHALL name each of them.

#### Scenario: Typed values: The count of a price bucket is the number of its results
- **WHEN** a listing costs exactly the upper bound of the first bucket and a buyer picks that bucket
- **THEN** the results leave the listing out and their number is the count of the bucket
- **VERIFIED BY**: `contexts/catalog/search/internal/index/facets_integration_test.go` `TestIT_PriceFacetCountsFollowTheFilteredSet`, `apps/buyer/src/features/search/FilterSidebar.test.tsx` `reads the bounds of a price bucket and never its key`

#### Scenario: Typed values: A tag bucket carries its name
- **WHEN** listings are classified with "Màu Đen Nhám", and a later event finds the classifier down
- **THEN** the bucket `den-nham` has the label "Màu Đen Nhám" before and after that event
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_FacetsCarryTheNameOfTheTaxonomy`, `contexts/catalog/search/internal/taxonomy/classifier_test.go` `TestClassify_KeepsTheNamesOfTheTags`

#### Scenario: Typed values: The filters show the names of the taxonomy
- **WHEN** a buyer opens the filters and picks a colour
- **THEN** the bucket and the active filter read the label of the response, and every facet group has a Vietnamese title
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `renders one group per dynamic facet with counts, variant groups win over a same-named tag group`, `apps/buyer/src/features/search/ActiveFilters.test.tsx` `shows one removable chip per selected tag value and a clear-all link`, `apps/buyer/src/features/search/domain/attributeLabels.contract.test.ts` `all have a Vietnamese title, and no other group has one`, `contexts/ai/ai/tests/unit/modules/tag_classifier/test_facet_groups_contract.py` `test_the_facet_groups_are_the_list_the_buyer_app_names`

#### Scenario: Typed values: A price bucket without bounds is not offered
- **WHEN** the response holds a price bucket with neither `price_from` nor `price_to`
- **THEN** the page does not offer it, because its key is not a valid source of a price
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `reads the bounds of a price bucket and never its key`

### Requirement: The seller filters by every listing status

The status filter of `/seller` SHALL offer published, draft, pending review, rejected, held and banned with the labels of the status
tag. The options, the request and the tag SHALL come from one table keyed by `ListingStatus`.

#### Scenario: Typed values: A listing under review can be filtered
- **WHEN** a seller picks "Chờ duyệt", "Tạm ẩn" or "Bị khóa"
- **THEN** `ListMyListings` is called with that status and the option stays selected
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Every listing status can be filtered] status=%s is offered and sent`

#### Scenario: Typed values: An invalid status in the URL is not sent
- **WHEN** a seller opens `/seller?status=bogus`
- **THEN** no status is sent and the filter shows "Tất cả"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/listParams.test.ts` `falls back for invalid values without throwing`

### Requirement: A payout goes to a bank of the list

The banks of a payout SHALL be `contracts/testdata/payout-banks.json`. `RequestPayout` SHALL refuse any other `bank_code` with
`INVALID_ARGUMENT` before the verification gate and the debit. The seller app and the admin app SHALL show the name of the bank, and
"Ngân hàng không xác định" with the code for an unknown one.

#### Scenario: Typed values: An unknown bank is refused before the debit
- **WHEN** a seller requests a payout to the bank code `Vietcombank`, `vcb` or `XYZ`
- **THEN** the call fails `INVALID_ARGUMENT`, no payout is stored and the balance is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/bank_test.go` `TestRequestPayoutRefusesAnUnknownBankBeforeTheDebit`, `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go` `TestPayoutKycGate_InvalidAmountIsRejectedBeforeTheGate`

#### Scenario: Typed values: The admin sees the name of the bank
- **WHEN** an admin opens the payout queue with a payout to `CTG`
- **THEN** the row and the transfer dialog read "VietinBank"
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `names the bank in the list and in the transfer dialog`, `packages/web/contract/src/views/payout-banks.test.ts` `are the list that the payment service accepts`

### Requirement: The apps do not guess

A user, payout, dispute or report status that an app does not know SHALL be shown as "Không xác định" and SHALL offer no action. A screen
that reacts to the result of an action SHALL compare a code of the result and not its message.

#### Scenario: Typed values: An unknown status is not a normal one
- **WHEN** a user, payout, dispute or report has a status that this build does not know
- **THEN** it is shown as "Không xác định", and the row of the user and of the report offers no action
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `never shows the unknown status %s as an active account`, `apps/admin/src/features/admin/UsersErased.test.tsx` `says that a status is unknown and offers no status form for it`, `apps/admin/src/features/admin/ReportsView.test.tsx` `shows a status that this build does not know, without actions`, `packages/web/contract/src/views/enum-coverage.test.ts` `%s: a status that this build does not know is not shown as a normal one`, `apps/seller/src/lib/gateway/payment.test.ts` `maps the status and the reason and drops the account details`

#### Scenario: Typed values: A screen compares the code of a result
- **WHEN** the listing of a report is gone, or a labelling task is closed, and the message has other words
- **THEN** the report row says that the listing was removed, and the labelling page reloads
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `labels a removed listing (Moderation UI: Removed listing is labelled)`, `apps/admin/src/features/eval/LabelTask.test.tsx` `replaces a task that is gone with the next one (Labeling UI: A task that is no longer available is replaced)`
