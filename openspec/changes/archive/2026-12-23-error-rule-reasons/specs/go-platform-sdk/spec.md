## MODIFIED Requirements

### Requirement: Error rules are ordered and can fix the client message

`grpcx.ErrorTable` SHALL be an ordered list built with `grpcx.NewErrorTable(rules ...grpcx.Rule) (ErrorTable, error)`, which SHALL return an error for a rule with a nil `Target`, with `codes.OK`, or with only one of `Reason` and `Domain` set, where `Rule{Target error; Code codes.Code; Message string; Reason string; Domain string}`. `grpcx.Status` SHALL evaluate in this order: (1) an error that itself is a gRPC status with a code other than `Unknown` (the error value implements `GRPCStatus`, not merely wraps one) is returned unchanged; (2) `context.Canceled` and `context.DeadlineExceeded` map to `Canceled` and `DeadlineExceeded` and are logged at Info; (3) the first rule whose Target matches with `errors.Is` wins, so the order is the precedence; a matching rule with a Message SHALL use it as the status message, and an empty Message SHALL send `Target.Error()`, never the wrapped chain; (4) a Postgres unique violation `23505` maps to `AlreadyExists`; (5) an error that wraps a gRPC status SHALL be reported with that status's code and a fixed message when the code is `NotFound`, `InvalidArgument`, `FailedPrecondition`, `AlreadyExists`, `ResourceExhausted`, `Unavailable`, `DeadlineExceeded` or `Canceled`, and SHALL be logged at Warn with the full error; (6) every other error, including a wrapped status with any other code, becomes `Internal` with the fixed internal message and is logged at Error. No status produced by steps 2 to 6 SHALL contain text from the wrapped chain.

When the matching rule has a `Reason`, the status SHALL carry exactly one `google.rpc.ErrorInfo` detail with that reason and domain and no metadata, and the matched error SHALL be logged once at Info with the gRPC method, the code, the reason and the full error. The SDK SHALL NOT add the principal id, request metadata or payload to that record. When the matching rule has no `Reason`, the status SHALL carry no detail and nothing SHALL be logged for the match.

#### Scenario: Rule message replaces wrapped error text
- **WHEN** `fmt.Errorf("listing 7: %w", ErrNotFound)` matches `Rule{Target: ErrNotFound, Code: NotFound, Message: "not_found"}`
- **THEN** the status is NotFound with message `not_found`
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestStatusUsesRuleMessage`

#### Scenario: A rule without message sends the sentinel text, not the chain
- **WHEN** the same error matches `Rule{Target: ErrNotFound, Code: NotFound}`
- **THEN** the message is the sentinel's own text, not `listing 7: ...`
- **VERIFIED BY**: `TestStatusDefaultsToSentinelText`

#### Scenario: The first matching rule wins
- **WHEN** an error matches two rules of one table
- **THEN** the status carries the code of the rule listed first, on every call
- **VERIFIED BY**: `TestStatusFirstMatchingRuleWins`

#### Scenario: Context errors are not internal errors
- **WHEN** the error is `context.Canceled` or wraps `context.DeadlineExceeded`
- **THEN** the status is Canceled or DeadlineExceeded and nothing is logged at error level
- **VERIFIED BY**: `TestStatusMapsContextErrorsWithoutErrorLog`

#### Scenario: Bad rules are rejected
- **WHEN** `NewErrorTable` receives a rule with a nil `Target` or with `codes.OK`
- **THEN** it returns an error
- **VERIFIED BY**: `TestNewErrorTableRejectsBadRules`

#### Scenario: A direct status passes unchanged
- **WHEN** the error is `status.Error(codes.PermissionDenied, "forbidden")` itself
- **THEN** `Status` returns it unchanged
- **VERIFIED BY**: `TestStatusPassesDirectStatusUnchanged`

#### Scenario: A wrapped upstream status keeps a safe code and loses its text
- **WHEN** the error is `fmt.Errorf("get listing 7 from domain at 10.0.0.5:50051: %w", status.Error(codes.NotFound, "listing 7 not found in shard 3"))`
- **THEN** the status is NotFound with the message `not found`, and neither `10.0.0.5` nor `shard 3` appears in it
- **VERIFIED BY**: `TestStatusSanitisesWrappedSafeCode`

#### Scenario: A wrapped upstream status with an unsafe code becomes Internal
- **WHEN** the error wraps `status.Error(codes.PermissionDenied, "service principal lacks listing.read")`
- **THEN** the status is Internal with the fixed internal message and the error is logged at error level
- **VERIFIED BY**: `TestStatusHidesWrappedUnsafeCode`

#### Scenario: A table rule takes precedence over a wrapped status
- **WHEN** the error wraps both `ErrNotFound` and `status.Error(codes.Unavailable, "dial tcp")`, and the table has `Rule{Target: ErrNotFound, Code: NotFound, Message: "not_found"}`
- **THEN** the status is NotFound with message `not_found`
- **VERIFIED BY**: `TestStatusRuleBeatsWrappedStatus`

#### Scenario: A rule with a reason attaches ErrorInfo
- **WHEN** a handler returns `grpcx.Status` of an error that matches `Rule{Target: ErrTaken, Code: FailedPrecondition, Message: "price changed", Reason: "PRICE_CHANGED", Domain: "team-order"}`
- **THEN** the client receives FailedPrecondition with message `price changed` and one `google.rpc.ErrorInfo` detail with reason `PRICE_CHANGED`, domain `team-order` and no metadata
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestStatusRuleWithReasonAttachesErrorInfo`

#### Scenario: A rule with a reason logs the hidden cause once
- **WHEN** a call from principal `buyer-secret` fails with `fmt.Errorf("compare quote: %w", ErrTaken)`, which matches a rule with a reason, and the result passes through `grpcx.Status` a second time
- **THEN** exactly one Info record holds the method, the code, the reason and `compare quote: name taken`, and no record holds the principal id or the payload
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestStatusRuleWithReasonLogsCauseOnce`

#### Scenario: A rule without a reason is unchanged
- **WHEN** an error matches a rule that sets no `Reason`
- **THEN** the status has the rule's code and message and no detail, and nothing is logged
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestStatusRuleWithoutReasonIsUnchanged`

#### Scenario: A half-set reason is rejected
- **WHEN** `NewErrorTable` receives a rule with a `Reason` and no `Domain`, or a `Domain` and no `Reason`
- **THEN** it returns an error
- **VERIFIED BY**: `platform-core/packages/go-sdk/pkg/grpcx` `TestNewErrorTableRejectsHalfSetReason`
