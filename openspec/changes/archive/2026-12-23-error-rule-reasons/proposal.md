## Why

`grpcx.Rule` has only a target, a code and a message. Two refusals with the same code look alike to a client, so the buyer
app branches on message text and stops working when a message is reworded. team-payment and team-domain each build their own
`ErrorInfo` to avoid this. A matched rule also hides the wrapped cause from the caller without logging it.

## What Changes

- `grpcx.Rule` gains optional `Reason` and `Domain`. A matching rule that sets them attaches a `google.rpc.ErrorInfo` detail
  and logs the matched error once at Info with the method, code and reason.
- `grpcx.NewErrorTable` rejects a rule that sets only one of the two.
- A rule without a reason sends the same status as before and logs nothing.
- SDK release `v1.2.0`: README, CHANGELOG and release tests.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `go-platform-sdk`: "Error rules are ordered and can fix the client message" covers the reason and the log record.

## Impact

- `platform-core/packages/go-sdk/pkg/grpcx`, the SDK `README.md`, `CHANGELOG.md`, release tests and `go.mod`
  (`google.golang.org/genproto/googleapis/rpc` moves from indirect to direct at the same version).
- `platform-core/FEATURES.yaml`: four not-testable entries that name the unit tests.
- No service changes until it requires the `v1.2.0` tag.

## Non-goals

Giving team-order reasons, moving team-payment and team-domain onto the rule, changing the apps, and `ErrorInfo` metadata,
which no planned caller needs.

## Non-functional requirements

- Performance: work is added only on the error path, for a rule with a reason: one detail and one log record.
- Compatibility: no exported identifier is removed. A `grpcx.Rule` written without field names no longer compiles; the
  repository has none.
- Operability: the log record names the method, code and reason, so a refusal can be counted by cause.

## Data classification

No new data is collected or stored. The log record carries the error text, as the other `grpcx.Status` log records do. The
SDK adds no principal id, metadata or payload; the README rule against formatting ids into errors applies.

## Threat model

- Information disclosure to the caller: the detail holds only the constant reason and domain of the rule, never text from the
  wrapped error.
- Information disclosure through logs: an error with personal data formatted into it would be logged. Logging is limited to
  rules that opt in with a reason, and the CHANGELOG tells the author to check the error text first.
