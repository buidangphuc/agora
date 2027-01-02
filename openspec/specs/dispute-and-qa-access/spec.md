# dispute-and-qa-access Specification

## Purpose
Defines who may open, read and resolve disputes, and when an answer is marked as a shop reply.

## Requirements

### Requirement: Shop replies are attributed only to the listing owner

An answer SHALL be stored as a shop reply only when the caller owns the question's listing. A request with
`is_shop_reply` from anyone else SHALL be stored as an ordinary answer.

#### Scenario: A non-owner cannot post a shop reply

- **WHEN** a buyer answers a question on another seller's listing with `is_shop_reply` set
- **THEN** the stored answer is not marked as a shop reply
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/authz_test.go` `TestIsShopReplyDerivedFromListingOwnership`

### Requirement: Disputes are tied to a real order and its two parties

`CreateDispute` SHALL name the caller as the buyer to `order`, which checks the return, its order and the buyer when it holds the money. It SHALL answer `not_found` when the return does not exist, belongs to another order or the caller did not place the order, and the same for each, so that ids cannot be probed. The defendant SHALL be the seller that `order` names.
`GetDispute` SHALL leave `evidence_urls` and `resolution` empty for everyone but the claimant and a user with `dispute.view`, and SHALL give both parties `reason_code` and `reason`. It SHALL return the dispute only to its claimant, its defendant or a user with `dispute.view`, and answer
`not_found` to anyone else. `ResolveDispute` SHALL require `dispute.decide`.

#### Scenario: The buyer opens a dispute against the order's seller

- **WHEN** the buyer of an order opens a dispute about a return of it
- **THEN** the dispute is created with the order's seller as the defendant, and both the buyer and the seller can read it
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/authz_test.go` `TestCreateDisputeVerifiesTheOrder`, `contexts/community/engagement/internal/rpc/authz_test.go` `TestGetDisputeOnlyForPartiesAndAdmin`

#### Scenario: The seller reads the reason but no pictures or staff note

- **WHEN** the buyer, the seller and a member with `dispute.view` call `GetDispute` for a dispute with a reason, a link and a resolution
- **THEN** the buyer and the member read all three, and the seller reads the same dispute with its status, ruling, award, limit and reason, and with the links and the resolution empty
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestTheSellerReadsTheReasonButNoPicturesOrStaffNote`

#### Scenario: A buyer cannot name a different defendant

- **WHEN** the buyer of an order opens a dispute
- **THEN** the request has no field for a defendant: the defendant is the order's seller, and another user cannot read the dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/authz_test.go` `TestCreateDisputeVerifiesTheOrder`

#### Scenario: A stranger cannot open a dispute on someone else's order

- **WHEN** a buyer who did not place the order opens a dispute on a return of it
- **THEN** the gateway answers HTTP 404
- **VERIFIED BY**: `e2e/tests/e2e/features/security/dispute_access.feature` `A stranger cannot open a dispute on someone else's order`; `contexts/community/engagement/internal/rpc/authz_test.go` `TestCreateDisputeVerifiesTheOrder`

#### Scenario: A stranger cannot read a dispute

- **WHEN** a logged-in user who is neither party nor staff with `dispute.view` calls `GetDispute` for an existing dispute
- **THEN** the gateway answers HTTP 404
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/authz_test.go` `TestGetDisputeOnlyForPartiesAndAdmin`
