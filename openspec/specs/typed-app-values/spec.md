# typed-app-values Specification

## Purpose
Values with a fixed set, such as payout banks, audit actions, reward reasons and refusal reasons, travel as codes that both sides know; unknown codes are refused, and people read Vietnamese labels.

## Requirements

### Requirement: A refusal names its cause by a reason code

A refusal that an app has to tell apart from another one SHALL carry a `google.rpc.ErrorInfo` whose domain is the service and
whose reason is listed in `contracts/testdata/refusal-reasons.json`. `identity` SHALL send `CURRENT_PASSWORD_WRONG` with
`PERMISSION_DENIED` for a wrong current password of `ChangePassword` and `SetMyEmail`, `TERMS_OUTDATED`,
`PRIVACY_POLICY_OUTDATED` and `EMAIL_INVALID` with `INVALID_ARGUMENT` for `Register`, and one of `OPEN_ORDERS`, `OPEN_RETURNS`,
`WALLET_BALANCE`, `WALLET_DEBT` and `PENDING_PAYOUTS` for every blocker of an account deletion. The gateway SHALL forward the domain and the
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
with `INVALID_ARGUMENT` and store nothing. The services SHALL use the constants. A name that no service writes any more and that only rows of older versions carry SHALL stay in the list, named in the contract test with that reason. `/admin/audit` SHALL offer both filters as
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
- **WHEN** a service builds an audit event with a literal, or the shared list holds a name that no service writes and that is not listed with a reason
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
A tag bucket SHALL carry in `label` the name that the tag classifier gave the tag, and a bucket of the groups `color` and `size` the label of the
list of variant options; the slug stays the filter value. The buyer app
SHALL link `minPrice = price_from` and `maxPrice = price_to - 1` and SHALL show the label, or the slug as words when it is empty.
The facet groups of the classifier SHALL equal `contracts/testdata/facet-groups.json`, without `color` and `size`, and the app SHALL name each
of them.

#### Scenario: Typed values: The count of a price bucket is the number of its results
- **WHEN** a listing costs exactly the upper bound of the first bucket and a buyer picks that bucket
- **THEN** the results leave the listing out and their number is the count of the bucket
- **VERIFIED BY**: `contexts/catalog/search/internal/index/facets_integration_test.go` `TestIT_PriceFacetCountsFollowTheFilteredSet`, `apps/buyer/src/features/search/FilterSidebar.test.tsx` `reads the bounds of a price bucket and never its key`

#### Scenario: Typed values: A tag bucket carries its name
- **WHEN** a variant has the colour `den-nham` and the classified capacity "1 TB", and a later event finds the classifier down
- **THEN** the bucket `den-nham` has the label "Đen nhám" of the list and the bucket `1tb` the label "1 TB", before and after that event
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

A user, payout, dispute, report, shop, KYC or referral reward status, a dispute ruling, a discount type, an xu entry kind, a consent purpose, an alert type, an order, return, payment or provider refund status, an unmatched money reason or the state of a saga step that an app does not know SHALL be shown as "Không xác định" and SHALL offer no action that depends on that value. A saga step of a kind that an app does not know SHALL read "Bước không xác định". A screen
that reacts to the result of an action SHALL compare a code of the result and not its message.

#### Scenario: Typed values: An unknown status is not a normal one
- **WHEN** a user, payout, dispute or report has a status that this build does not know
- **THEN** it is shown as "Không xác định", and the row of the user and of the report offers no action
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `never shows the unknown status %s as an active account`, `apps/admin/src/features/admin/UsersErased.test.tsx` `says that a status is unknown and offers no status form for it`, `apps/admin/src/features/admin/ReportsView.test.tsx` `shows a status that this build does not know, without actions`, `packages/web/contract/src/views/enum-coverage.test.ts` `%s: a status that this build does not know is not shown as a normal one`, `apps/seller/src/lib/gateway/payment.test.ts` `maps the status and the reason and drops the account details`

#### Scenario: Typed values: A screen compares the code of a result
- **WHEN** the listing of a report is gone, or a labelling task is closed, and the message has other words
- **THEN** the report row says that the listing was removed, and the labelling page reloads
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `labels a removed listing (Moderation UI: Removed listing is labelled)`, `apps/admin/src/features/eval/LabelTask.test.tsx` `replaces a task that is gone with the next one (Labeling UI: A task that is no longer available is replaced)`

#### Scenario: Typed values: An unknown value of a shop, a KYC case, a reward or a ruling stays unknown
- **WHEN** a mapper receives a value that this build does not know for a shop status, a KYC status, a referral reward, an xu entry, a dispute ruling or a listing status
- **THEN** the view says unknown, and a deleted listing stays apart from it
- **VERIFIED BY**: `packages/web/contract/src/views/shops.test.ts` `shows a status that this build does not know as unknown`, `packages/web/contract/src/views/unknown-values.test.ts` `keeps an unknown ruling apart from no ruling yet`, `packages/web/contract/src/views/unknown-values.test.ts` `keeps a deleted listing apart from an unknown status`, `apps/admin/src/lib/gateway/unknownValues.test.ts` `does not read an unknown KYC status as pending`, `apps/admin/src/lib/gateway/unknownValues.test.ts` `does not read an unknown xu source as another source`, `apps/buyer/src/lib/gateway/unknownValues.test.ts` `does not read an unknown referral reward as pending`, `apps/buyer/src/lib/gateway/unknownValues.test.ts` `does not read an unknown xu entry as another change`

#### Scenario: Typed values: A screen offers nothing for an unknown value
- **WHEN** a screen shows a shop, KYC case, discount type, consent purpose or alert type that this build does not know
- **THEN** it reads "Không xác định" and offers no action that depends on it
- **VERIFIED BY**: `apps/admin/src/features/shops/ShopsView.unknown.test.tsx` `shows an unknown shop status as unknown and offers no action`, `apps/seller/src/features/seller/unknownValues.test.tsx` `shows an unknown KYC status as unknown with no upload form`, `apps/seller/src/features/seller/unknownValues.test.tsx` `offers neither close nor reopen for an unknown shop status`, `apps/seller/src/features/seller/unknownValues.test.tsx` `shows an unknown discount type as unknown and not as money`, `apps/buyer/src/features/privacy/unknownValues.test.tsx` `shows an unknown consent purpose as unknown and not as its code`, `apps/buyer/src/features/privacy/unknownValues.test.tsx` `shows an unknown alert type as unknown`

#### Scenario: Typed values: An unknown refund or order step reads as unknown
- **WHEN** a screen shows a refund, a payment, a return or an order step with a value that this build does not know
- **THEN** it reads "Không xác định", and an unknown step reads "Bước không xác định"
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `shows an unknown reason and status of a refund as unknown`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `shows an unknown step of an order as unknown`, `packages/web/contract/src/views/payment.test.ts` `reads an unknown method and status as unknown`, `packages/web/contract/src/views/orders.test.ts` `names every return status`

### Requirement: A closed value travels as an enum

A value with a fixed set SHALL travel as an enum of the contract, and the text field that carried it before SHALL be deprecated and
never read or set. This covers the voucher refusal, the plan limits, the saga step, the wallet entry, the moderation reason, the
screen flag, the report reason, the KYC document type and reject reason, and the share target. A service SHALL refuse
`UNSPECIFIED` and a number outside the enum with `INVALID_ARGUMENT` where the value is required. Where a table stores the value, it
SHALL store the lower-case name of `packages/go/pkg/enumtext` (older columns of `payment` keep upper case) and a CHECK SHALL refuse any other text.

#### Scenario: Typed values: Every closed set is an enum
- **WHEN** the contract test reads the messages that carried a closed set as text
- **THEN** each has a typed field beside a deprecated text field
- **VERIFIED BY**: `contracts/typed_sets_contract_test.go` `TestAFixedSetIsAnEnumAndItsTextFieldIsDeprecated`

#### Scenario: Typed values: KYC tables refuse unknown texts
- **WHEN** a row is written with an unknown document type or reject reason
- **THEN** the table refuses it
- **VERIFIED BY**: `contexts/identity/verification/internal/store/documents_test.go` `TestTheTableKeepsOnlyKnownDocumentTypesAndRejectReasons`

#### Scenario: Typed values: The seller names the document type
- **WHEN** a seller submits a passport, then a submission without a type or with an unknown one
- **THEN** the first is stored and listed as a passport, and the others fail `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestSubmitKycKeepsTheChosenDocumentTypeAndRefusesUnknownOnes`

#### Scenario: Typed values: Every stored ledger text has a contract value

- **WHEN** the test walks every kind and account of the ledger and a seller lists a line of each
- **THEN** each line carries a type and a status of the contract, and a kind or account without one fails the test instead of being sent as unknown
- **VERIFIED BY**: `contexts/payment/payment/internal/store/ledger_lines_test.go` `TestTheLinesAddUpToTheBalance`, `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestEveryLineOfTheLedgerHasItsContractValue`

### Requirement: One list of reasons against a listing

Moderation decisions, buyer reports and the AI screen SHALL use the one enum `ModerationReason`. Every reason of a report SHALL
also be a reason of a decision. A screen flag SHALL name its source (keyword, AI, unreadable AI answer) and SHALL carry the keyword or the reason.

#### Scenario: Typed values: A flag names its source and its reason
- **WHEN** an admin reads the queue with a keyword hit, an AI reason and an unreadable AI answer
- **THEN** each flag carries its source with the keyword or the reason
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/screen_flags_test.go` `TestTheQueueNamesTheSourceAndReasonOfEveryFlag`, `contexts/catalog/listing/internal/listing/listing_test.go` `TestCreateWithEventKeepsThatTheAIAnswerWasUnreadable`

#### Scenario: Typed values: The prompt offers the reasons of the contract
- **WHEN** the screen builds its prompt
- **THEN** it names every reason that a report can have and never the reason of the server
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/screen/test_llm_screen.py` `test_the_prompt_names_every_reason_the_screen_may_give`, `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_screen_listing_sends_the_reasons_and_the_unreadable_mark`

#### Scenario: Typed values: A moderator can give the reason of a report
- **WHEN** the shared lists of report reasons and decision reasons are compared
- **THEN** every report reason is a decision reason, scam included, and only the reason of the server is missing from the decisions
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `lets a moderator give every reason a report can have`, `packages/web/contract/src/views/typed-sets.test.ts` `keeps only the reason of the server out of the moderation choices`

### Requirement: Voucher and referral codes have one spelling

`promotion` SHALL trim a voucher code and turn it into upper case when it creates a voucher and at every lookup by code; `referral`
SHALL do the same with a referral code. The tables SHALL refuse a code that is not trimmed upper case.

#### Scenario: Typed values: A voucher is found in any spelling
- **WHEN** a voucher `Sale10` is created and a buyer enters ` sale10 `
- **THEN** it is stored as `SALE10` and found, and a second `SALE10` is refused as a duplicate
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestAVoucherIsStoredInUpperCaseAndFoundInAnySpelling`, `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestTheSameCodeInAnotherSpellingIsADuplicate`, `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestTheVoucherTableKeepsOnlyTrimmedUpperCaseCodes`

#### Scenario: Typed values: A blank voucher code is a missing code
- **WHEN** a buyer sends a code of spaces
- **THEN** the refusal is `CODE_REQUIRED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_code_test.go` `TestABlankCodeIsRefusedAsMissing`

#### Scenario: Typed values: A referral code is found in any spelling
- **WHEN** a user redeems or registers with a code in lower case
- **THEN** the referral is attributed to its owner
- **VERIFIED BY**: `contexts/growth/referral/internal/referral/referral_test.go` `TestAReferralCodeIsUpperCaseAndFoundInAnySpelling`, `contexts/growth/referral/internal/consumer/identity_test.go` `TestUserRegisteredAttributesACodeInLowerCase`, `contexts/growth/referral/internal/store/typed_sets_pg_test.go` `TestTheTablesKeepOnlyUpperCaseCodesAndKnownTargets`

### Requirement: Plan limits are typed and say unlimited

`GetEntitlements` SHALL answer `plan_limits` with an allowance for listings and for featured listings (`unlimited`, or a `count`), the
analytics level and priority support. `ListPlans` SHALL send the same limits for each plan and no sentence, and the seller and admin apps SHALL write the benefits of a plan from them. No number SHALL stand for unlimited. The seller plan page SHALL show "Không giới hạn" for an
unlimited allowance and no line when the allowance could not be read.

#### Scenario: Typed values: The plan table keeps typed limits
- **WHEN** a plan row is written with a text number, a missing allowance, a negative count or an unknown analytics level
- **THEN** the table refuses it, and the seeded plans have typed limits
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestThePlanTableKeepsOnlyTypedLimits`, `contexts/growth/promotion/internal/store/typed_sets_pg_test.go` `TestTheSeededPlansHaveTypedLimits`

#### Scenario: Typed values: An unread allowance is not shown
- **WHEN** the entitlements of the seller could not be read
- **THEN** the plan page shows no line "Số tin tối đa"
- **VERIFIED BY**: `apps/seller/src/app/seller/plans/page.test.tsx` `shows no allowance when it could not be read`

#### Scenario: Typed values: The plan catalogue sends the limits of each plan
- **WHEN** `ListPlans` is called
- **THEN** each of the three plans carries its limits
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/entitlements_contract_test.go` `TestListPlansSendsTheLimitsOfEveryPlan`

#### Scenario: Typed values: The apps write the plan benefits from the limits
- **WHEN** the seller or admin app shows a plan
- **THEN** it lists the listings, the featured listings (none for a count of 0), the analytics level and priority support, and no row for a missing limit or an unknown level
- **VERIFIED BY**: `packages/web/contract/src/views/plans.test.ts` `writes the free plan without a featured row`, `packages/web/contract/src/views/plans.test.ts` `gives no row for missing limits or an unknown analytics level`, `apps/seller/src/lib/gateway/promotion.test.ts` `Paid plan prices show as whole VND per term: termDays is mapped`, `apps/admin/src/lib/gateway/campaigns.test.ts` `maps tiers, prices and features`

### Requirement: People read a Vietnamese label for a closed value

The words of the closed sets that the views of `packages/web/contract` show SHALL stand in one table per language in
`packages/web/contract/src/views/labels`, Vietnamese and English, each exhaustive over the enum, and SHALL be read through one
function whose language is Vietnamese when none is given. A value that a build does not know SHALL show the text of the
unspecified value of its set, or a generic text of the language, never the number or a code.

#### Scenario: Typed values: Every value has its own label
- **WHEN** the shared label functions receive every named value of their enum
- **THEN** each has its own Vietnamese text
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `has its own Vietnamese text for every value of the contract`

#### Scenario: Typed values: An unknown value shows no code
- **WHEN** a label function receives a number that this build does not know
- **THEN** it answers the generic text and not the number
- **VERIFIED BY**: `packages/web/contract/src/views/typed-sets.test.ts` `shows a value that this build does not know as unknown`, `packages/web/contract/src/views/labels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Typed values: Each language covers every enum
- **WHEN** the tables of both languages are compared with the enums of the contract
- **THEN** each has a text for every value and no other key, and no English text has a Vietnamese letter
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`, `packages/web/contract/src/views/labels.test.ts` `has no Vietnamese letter in English`

#### Scenario: Typed values: Vietnamese is the default language
- **WHEN** a label is read without a language
- **THEN** the Vietnamese text is shown
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `read Vietnamese when no language is given`

#### Scenario: Typed values: The KYC form asks for the document type
- **WHEN** a seller opens the upload form
- **THEN** it offers the three document types with none chosen, and nothing can be sent until one is chosen
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `offers the three document types and sends nothing until one is chosen`, `apps/seller/src/features/seller/verification/actions.test.ts` `refuses a document type outside the contract before any call`

#### Scenario: Typed values: The order timeline names every step
- **WHEN** an order shows its saga steps
- **THEN** every step kind has a Vietnamese title and an unknown kind or status stays neutral
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `names every step of the contract in Vietnamese and keeps an unknown one neutral`

### Requirement: A fixed set travels as an enum

A value with a fixed set SHALL travel in the contract as an enum, and the reader SHALL look up its words. A service SHALL NOT
need to send a sentence to name such a value. A live `string` or `repeated string` field whose name is or ends in `status`,
`state`, `type`, `kind`, `reason`, `reasons`, `reason_code`, `role`, `roles`, `decision`, `source`, `placement`, `step`,
`surface`, `action` or `carrier` SHALL be listed in the contract test with a reason. A text field that got a typed field SHALL
be deprecated.

#### Scenario: Typed codes: A new text field of a fixed set fails
- **WHEN** a message of the contract gets a live text field with one of these names that the list does not hold
- **THEN** the contract test fails and names the field
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestAFixedSetDoesNotTravelAsText`

#### Scenario: Typed codes: A stale entry of the list fails
- **WHEN** the list names a field that is gone, deprecated or no longer text
- **THEN** the contract test fails and names the entry
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestAFixedSetDoesNotTravelAsText`

#### Scenario: Typed codes: A replaced text field has a typed field beside it
- **WHEN** the contract test reads a message whose text field was replaced
- **THEN** the text field is deprecated and the typed field has the enum of the set
- **VERIFIED BY**: `contracts/typed_sets_contract_test.go` `TestAFixedSetIsAnEnumAndItsTextFieldIsDeprecated`

### Requirement: One code reads with the same words in every app

The state of a voucher SHALL be derived by one function of the shared contract package from `active`, `starts_at`, `ends_at`,
`used` and `quota`, in the order stopped, ended (from `ends_at` on), exhausted, upcoming and running, and SHALL read "Đã ngừng",
"Đã kết thúc", "Hết lượt", "Chưa bắt đầu" or "Đang chạy" in the admin and seller apps. An order status SHALL read "Chờ xử lý",
"Đã thanh toán", "Đang giao hàng", "Đã hoàn thành" or "Đã hủy" in badges, tabs, filters and steppers of all three apps, from one
table. A status that the table does not know SHALL NOT show its code and SHALL read "Không xác định". A listing, KYC, campaign,
plan, ad campaign, shop, account, report, dispute, referral, xu, alert, share target, consent and review sentiment value
SHALL read from the one label table in every app, and so SHALL every order, return, saga step, payment method, payment,
refund source, provider refund, unmatched money reason, payout, wallet entry, wallet transaction and cash flag value. A text of
the table SHALL NOT name a real wallet or card brand. For example, a flash sale reads "Sắp chạy" or "Đang chạy", a shop "Đang bán",
"Đã đóng" or "Tạm dừng", and a KYC case reads for staff as it reads for the seller.

#### Scenario: Words: A voucher with no use left
- **WHEN** a seller opens the vouchers of the shop and one voucher has `used` equal to `quota` inside its window
- **THEN** its row reads "Hết lượt", as in the admin app
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `a voucher with no use left reads as in admin`, `packages/web/contract/src/views/vouchers.test.ts` `reads a voucher %s`

#### Scenario: Words: An order status in the tabs and steps
- **WHEN** a buyer or a seller reads the order tabs or the seller reads the steps of an order
- **THEN** a completed order reads "Đã hoàn thành" and a shipped one "Đang giao hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/fulfilment.test.ts` `names each step with the order status words`, `apps/buyer/src/features/order/OrderStatusTabs.test.tsx` `links each tab to its status without a page and shows counts`

#### Scenario: Words: An order status that is not known
- **WHEN** the gateway maps an order whose status is unspecified or not in the table
- **THEN** its status reads "Không xác định" and not the code
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `names an order status it does not know`

#### Scenario: Words: A set reads from the one table
- **WHEN** staff or a seller reads a flash sale status or a KYC status
- **THEN** both read the words of the table
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `maps campaign status and sold over cap`, `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows decided rows with status, reason code and no action buttons`, `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`

#### Scenario: Words: Money and order values read from the one table
- **WHEN** a person reads an order, a return, a payment, a refund, a payout, a wallet entry or a cash flag in an app
- **THEN** its words come from the one table in the language of the app, and a payment option has the words of the order page
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `has a text for every value of the contract and no other`, `apps/buyer/src/features/order/domain/paymentOptions.test.ts` `titles a method with the words of the order page`, `packages/web/contract/src/views/orders.test.ts` `reads the state of an order in English`, `packages/web/template/domain/views.test.ts` `labels every known status and no code for an unknown one`

#### Scenario: Words: No text names a real wallet or card brand
- **WHEN** every text of both languages of the table is read
- **THEN** none names a real wallet or card brand
- **VERIFIED BY**: `packages/web/contract/src/views/labels.test.ts` `names no real wallet or card brand`

### Requirement: Staff read words, not codes

The admin app SHALL show the reason of an account status, the health of a service and the status and reasons of tracking
quality with Vietnamese labels, and SHALL show "Không xác định" for a code it does not know. An empty status reason SHALL stay
empty.

#### Scenario: Words: The reason of a suspended account
- **WHEN** a member of staff reads the users list or the page of a customer whose status reason is `scam`
- **THEN** the reason reads "Lừa đảo" and the code is not shown
- **VERIFIED BY**: `apps/admin/src/app/admin/customers/[userId]/page.test.tsx` `names the reason of the account status`, `apps/admin/src/features/admin/domain/codeLabels.test.ts` `account status reason %j`

#### Scenario: Words: Service health and tracking quality on the cockpit
- **WHEN** the cockpit shows a degraded service and degraded tracking data
- **THEN** both read "Suy giảm" and each tracking reason has its own words
- **VERIFIED BY**: `apps/admin/src/lib/gateway/cockpit.contract.test.tsx` `shows every figure of a complete answer`, `apps/admin/src/features/admin/domain/codeLabels.test.ts` `tracking reason %j`

### Requirement: Identity, verification and referral answer with codes

`identity` SHALL fill `ConsentRecord.consent_source`. `verification` SHALL take the decision of a review from `review_decision` only and SHALL answer `INTERNAL` for a stored status that it does not know. Every `ErrorInfo` reason of `identity`, `promotion`, `referral` and `verification` SHALL be listed in `contracts/testdata/refusal-reasons.json`; a reason that no app shows names the audience `none`.

#### Scenario: Status codes: The source of a consent is typed
- **WHEN** a user lists a consent recorded from the banner
- **THEN** `consent_source` is BANNER
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_test.go` `TestPrivacyRecordConsentBannerStoresOneRowPerPurpose`

#### Scenario: Status codes: The text decision is not read
- **WHEN** `ReviewKyc` is called with the text `decision` and no `review_decision`
- **THEN** the call is `INVALID_ARGUMENT`, nothing is audited and the submission stays pending
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestReviewKycIgnoresTheTextDecision`

#### Scenario: Status codes: An unknown stored KYC status is an error
- **WHEN** a user whose stored submission has an unknown status asks for it
- **THEN** the call is `INTERNAL` and never answers PENDING
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/verification_audit_test.go` `TestAnUnknownStoredStatusIsAnErrorAndNeverPending`

#### Scenario: Status codes: Every refusal reason is in the table
- **WHEN** a service sends a reason that the table does not list, or the table lists one that no service sends
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`

### Requirement: The buyer app writes the words of a notice

The buyer app and the seller app SHALL write the title and the body of a notice from the label tables in the chosen language, with numbers formatted for that language, and SHALL fill the placeholders in one pass. A code that is unset or that the app does not know, or a missing value of a placeholder, SHALL give the text of the unset code, and no placeholder SHALL stay unfilled. A chat notice without a sender name SHALL be titled as a new message, and one of an erased sender SHALL also say that the content was deleted.

#### Scenario: Typed values: The buyer app writes the words of a coded notice
- **WHEN** a notice with a code and its parameters is listed
- **THEN** the app shows a title and a body that hold the values
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `writes every code with its parameters in %s`; `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `writes the words of a coded notice`; `packages/web/contract/src/views/notifications.test.ts` `maps every parameter of the contract`

#### Scenario: Typed values: A notice the app cannot write shows no placeholder
- **WHEN** a notice has a code that the app does not know, or lacks a value
- **THEN** the app shows the text of the unset code in its place
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `shows no placeholder when a value is missing in %s`, `writes the text of an unknown code for a code it does not know`, `writes the text of an unknown code for a missing value`

### Requirement: Payment compares codes and not words

`payment` SHALL use the enums of the contract for its statuses, reasons and kinds, SHALL keep each set of them once in Go, and SHALL give them to SQL as parameters. Whether a seller is banned SHALL be decided by the enum of the event and never by a word cut from its name.

#### Scenario: Typed values: The SQL of payment types no code

- **WHEN** the guard reads the SQL in the Go sources of `payment`
- **THEN** no status, type, kind or reason is compared with or set to a number or word typed there
- **VERIFIED BY**: `contexts/payment/payment/internal/store/sql_words_test.go` `TestNoSQLOfThePaymentServiceTypesACode`

#### Scenario: Typed values: Every account status decides by its enum

- **WHEN** `UserStatusChanged` arrives with each value of `UserStatus` and with a number that the build does not know, and the seller asks for a payout after each
- **THEN** only BANNED refuses the payout, and the unknown number changes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_test.go` `TestOnlyTheBannedStatusHoldsAPayout`

### Requirement: The words of a parcel notice

The app SHALL write the title and body of every parcel notice from its code and parameters, with the shipping brand, the tracking code and the reason in words. The notice to a buyer whose order ended SHALL say what will be given back only when there is money or xu, and SHALL NOT say that it was given back. The notice to the seller SHALL name no money.

#### Scenario: Typed values: A parcel notice names the brand and the reason

- **WHEN** the app writes the notice of a handed over order and of a failed delivery
- **THEN** the first names Chuồn Chuồn and the tracking code, and the second says the reason in words, also for a reason this build does not know
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `names the shipping brand and the reason of a failed delivery`

#### Scenario: Typed values: The money sentence stands only with money or xu

- **WHEN** the app writes the notice to a buyer whose order ended, with money, xu, both or none
- **THEN** the body says "Bạn sẽ được hoàn" with what goes back, and with none it has no money sentence and is still readable
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `adds what will be given back for %o`

#### Scenario: Typed values: The seller reads what happens to the stock

- **WHEN** the app writes the notice to the seller of a lost parcel
- **THEN** the body says that the stock is not added back and names no money
- **VERIFIED BY**: `packages/web/contract/src/views/notifications.test.ts` `tells the seller what happens to the stock and no money`

### Requirement: The reason explains a cancelled order

The web contract SHALL hold one text for every `CancelReason`, per reader and per language, and the apps SHALL explain a cancelled order with no other words; the choices a buyer picks from are not part of this.

| Reason | Buyer reads | Seller reads |
|---|---|---|
| unspecified | the order was cancelled | this order was cancelled |
| changed mind, wrong item, damaged, delivery delay, other | the stock was returned to the seller | the buyer cancelled, the stock was added back |
| payment expired | the payment time ran out | the buyer did not pay in time, the stock was added back |
| admin force fail | Agora cancelled the order | Agora cancelled the order |
| seller unavailable | the seller cannot deliver | the shop cannot deliver |
| parcel returned, lost, damaged, pickup failed | the `deliveryEndBuyer` words of the notice | the `deliveryEndSeller` words of the notice |

No text SHALL say that stock was added back for a lost or damaged parcel, a forced cancel or an unspecified reason. The note SHALL name no money and no xu; the stage of the cancel does (`undo-words`).

#### Scenario: Cancel words: every reason has its text
- **WHEN** an app asks for the text of any cancel reason in Vietnamese or English
- **THEN** both readers have a text
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `has words for every reason in %s`

#### Scenario: Cancel words: an unknown reason reads as unspecified
- **WHEN** an app asks for the text of a reason it does not know
- **THEN** it gets the text of the unspecified reason
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `has words for every reason in %s`

#### Scenario: Cancel words: lost goods are not said to be back in stock
- **WHEN** an order was cancelled because its parcel was lost or damaged
- **THEN** neither the buyer nor the seller reads that the stock was added back
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `a lost or damaged parcel does not say that stock went back`

#### Scenario: Cancel words: a parcel reason reads as its notice
- **WHEN** an order was cancelled by a parcel reason
- **THEN** each reader reads the same sentence as in the notice
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `a parcel reason reads as its notice in %s`

#### Scenario: Cancel words: the note names no money
- **WHEN** a parcel reason cancels a paid order, a cash order, a cash order with xu, a paid order with xu, and a paid order with a goodwill refund
- **THEN** the buyer note is the text of the reason alone for each of the five, without an amount and without a promise
- **VERIFIED BY**: `packages/web/contract/src/views/cancelReasons.test.ts` `names no money for any order`

### Requirement: Every notice is a code with parameters

`notification` SHALL store and answer every notice, also those of parcels, orders and money, as a `NotificationCode` and `NotificationParams`, and SHALL write no sentence. A stored parameter that a version does not know SHALL be skipped, and a value that cannot be read SHALL be an error.

#### Scenario: Typed values: A notice keeps its code and every parameter
- **WHEN** a notice with a code and every parameter is stored and listed, among them a stock of 0 and an amount above 2^53
- **THEN** the code and the parameters read back unchanged
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestANoticeKeepsItsCodeAndEveryParameter`

#### Scenario: Typed values: Parameters of a newer version are read
- **WHEN** a stored notice has a parameter that this version does not know, and another has a value that is no set of parameters
- **THEN** the first is listed with the known parameters and the second is an error
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/notice_code_pg_test.go` `TestStoredParametersOfANewerVersionAreRead`

#### Scenario: Typed values: An order notice is a code too
- **WHEN** each event of an order that tells somebody is consumed
- **THEN** the notice has a code and parameters, and no sentence
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_build_test.go` `TestEveryNoticeOfAnOrderIsACode`

### Requirement: The SQL of a service types no code value

The SQL in the Go sources of `order`, `audit`, `shop` and `notification` SHALL NOT compare or set a status, type, kind, state, reason or method with a number or word typed there, also where a query parameter stands left of it with `=`, `<>`, `!=` or `IN`. A statement that a partial index serves SHALL keep its literal, built from the constant.

#### Scenario: Typed values: The guard reads the SQL of order, audit, shop and notification
- **WHEN** the guard reads the SQL in the Go sources of `order`, `audit`, `shop` and `notification`
- **THEN** it finds no typed code value
- **VERIFIED BY**: `contexts/ordering/order/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/audit/audit/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/shop/shop/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`; `contexts/messaging/notification/internal/store/sqlguard_test.go` `TestNoSQLOfTheServiceTypesACodeValue`

#### Scenario: Typed values: A typed value beside a parameter is refused
- **WHEN** a statement compares a parameter with a typed number or word
- **THEN** the guard reports it
- **VERIFIED BY**: `packages/go/pkg/sqlguard/sqlguard_test.go` `TestACodeColumnComparedWithATypedValueIsFound`

#### Scenario: Typed values: A sweep keeps its partial index
- **WHEN** the statements of the sweeps are planned without values for their parameters
- **THEN** each plan names its partial index
- **VERIFIED BY**: `contexts/ordering/order/internal/store/index_plan_pg_test.go` `TestTheSweepsWithALiteralUseTheirPartialIndex`; `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheSweepUsesItsIndex`, `TestTheSweepOfCancelledOrdersUsesItsIndex`
