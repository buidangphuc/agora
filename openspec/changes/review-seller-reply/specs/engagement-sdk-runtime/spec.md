## MODIFIED Requirements

### Requirement: Principals come from the SDK and every RPC keeps its present gate

The server SHALL resolve the caller from the gateway-forwarded `x-principal-*` metadata with `sdk/auth`. Each of the 36 `EngagementService` RPCs SHALL keep exactly the gate it has today, listed here; no RPC gains or loses a gate in this change:

| Gate | RPCs |
|---|---|
| `admin` (authenticated caller holding the `admin` scope; anonymous gets `Unauthenticated`, a caller without the scope `PermissionDenied`, both before request validation and before any upstream call) | `HideReview`, `UnhideReview`, `ListHiddenReviews`, `ResolveDispute`, `ListDisputes`, `ListReports`, `ResolveReport` |
| `engagement:write` (no principal gets `Unauthenticated`, a principal without the scope `PermissionDenied`, both before any store call) | `AddFavorite`, `RemoveFavorite`, `FollowSeller`, `UnfollowSeller`, `CreateReview`, `ReplyToReview`, `MarkReviewHelpful`, `AskQuestion`, `AnswerQuestion`, `CreateDispute`, `CheckIn`, `CreateReport`, `CreateCollection`, `AddToCollection`, `RemoveFromCollection` |
| `engagement:read` (same answers as above) | `IsFavorite`, `ListFavorites`, `IsFollowing`, `ListFollowedSellers`, `ListFollowedListings`, `GetDispute`, `ListOrderDisputes`, `GetLoyalty`, `ListCollections`, `ListCollectionItems` |
| none (public: no principal and no scope required, an anonymous caller is served) | `RecordView`, `GetRecentlyViewed`, `GetListingStats`, `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary`, `ListQuestionsByListing` |

The 5 + 14 + 10 + 7 rows cover all 36 RPCs. Behaviour of the public RPCs for an anonymous caller stays as today: `RecordView` counts the view with an empty user id, `GetRecentlyViewed` returns an empty list with no error, the others do not look at the caller. The gates are enforced with `auth.RequireScopes` and `auth.RequireAdmin`-equivalent helpers over `sdk/auth`; the client-visible text of an auth refusal MAY differ from today's text (`no principal on context`, `insufficient_scope: missing ...`), the codes SHALL NOT. Dispute reads and creation SHALL stay limited to the parties of the order and to admin; a stranger SHALL get the `NotFound` or `PermissionDenied` answers listed in the error table requirement, never a dispute row. `is_shop_reply` SHALL be honoured only for the listing owner; any other caller gets an ordinary answer (no denial), and an unknown question stays `NotFound`.

#### Scenario: Engagement SDK: Anonymous caller is unauthenticated on admin RPCs
- **WHEN** a call without principal metadata reaches each of the five admin RPCs
- **THEN** each returns `Unauthenticated` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAdminRpcsRejectAnonymous`

#### Scenario: Engagement SDK: Non-admin is denied on admin RPCs
- **WHEN** a user principal with scope `user` calls each of the five admin RPCs with an invalid request body
- **THEN** each returns `PermissionDenied` (not `InvalidArgument`) and no upstream is called
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAdminRpcsDenyNonAdminBeforeValidation`

#### Scenario: Engagement SDK: Read scope alone cannot write
- **WHEN** a user principal holding only scope `engagement:read` calls each of the 14 `engagement:write` RPCs, and a user holding only `engagement:write` calls each of the 10 `engagement:read` RPCs, with valid requests
- **THEN** all 24 calls return `PermissionDenied`, no store call is made and no `FavoriteAdded` row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestEngagementScopesAreEnforced`

#### Scenario: Engagement SDK: Anonymous caller is unauthenticated on scoped RPCs
- **WHEN** a call without principal metadata reaches each of the 14 `engagement:write` and 10 `engagement:read` RPCs
- **THEN** each returns `Unauthenticated` and no store call is made
- **VERIFIED BY**: `engagement` `internal/rpc` `TestScopedRpcsRejectAnonymous`

#### Scenario: Engagement SDK: Public RPCs serve anonymous callers
- **WHEN** a call without principal metadata and a call by a user holding no engagement scope reach each of `RecordView`, `GetRecentlyViewed`, `GetListingStats`, `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary` and `ListQuestionsByListing` with a valid request
- **THEN** all 14 calls return OK, and the anonymous `GetRecentlyViewed` returns an empty list
- **VERIFIED BY**: `engagement` `internal/rpc` `TestPublicRpcsServeAnonymousCallers`

#### Scenario: Engagement SDK: Every RPC has a classified gate
- **WHEN** the methods of the generated `EngagementService` descriptor are compared with the gate table of this requirement
- **THEN** the descriptor has 36 methods, each appears in exactly one row (5 admin, 14 write, 10 read, 7 public), and an unclassified method fails the test
- **VERIFIED BY**: `engagement` `internal/rpc` `TestEveryRpcHasItsGate`

#### Scenario: Engagement SDK: A stranger cannot open or read a dispute
- **WHEN** a user who is neither buyer nor seller nor admin calls `CreateDispute` for the order, then `GetDispute` for an existing dispute of it, then `ListOrderDisputes` for the order
- **THEN** `CreateDispute` returns `NotFound` `order not found` and no dispute row exists, `GetDispute` returns `NotFound` `dispute not found` with the same code and text as for a missing id, and `ListOrderDisputes` returns `PermissionDenied` `not a party to this order`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestDisputePartiesOnly`

#### Scenario: Engagement SDK: A non-owner's shop reply is downgraded to an ordinary answer
- **WHEN** a seller who does not own the listing answers a question on it with `is_shop_reply` set
- **THEN** the call returns OK, the stored answer is not marked as a shop reply and the question has that one ordinary answer
- **VERIFIED BY**: `engagement` `internal/rpc` `TestShopReplyOwnerOnly`
