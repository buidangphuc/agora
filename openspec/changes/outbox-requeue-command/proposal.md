## Why

An outbox row whose event the broker refuses for good is parked (`status = 'failed'`) and blocks every later event of the same aggregate. `Store.Requeue` and `Store.RequeueParked` put it back, but no program calls them. An operator writes SQL by hand and cannot see beforehand which rows a filter would match.

## What Changes

- `outbox.Store` gets two read-only methods: `ListParked` returns the parked rows that match a filter, oldest first, without payload and aggregate id, and `CountParked` returns their number.
- `RequeueFilter` gets the field `EventID`, so one row is listed and requeued through the same filter as many.
- The new command `packages/go/cmd/outbox-requeue` prints the matching rows and their number as JSON. With `-apply` it also requeues them.
- The READMEs of `packages/go`, `identity` and `chat` name the command instead of SQL.

## Capabilities

### Modified Capabilities
- `go-platform-sdk`: parked outbox rows can be listed and requeued by a command.

## Impact

`packages/go/pkg/outbox`, `packages/go/cmd/outbox-requeue`, three READMEs and the changelog. No contract, table, event or service setting changes. No image is rebuilt.

## Decisions

- A run without `-apply` changes nothing, because the command writes to a table of a service.
- The table name is a flag. The shared package knows no service.
- `-event-id` uses `RequeueParked` and not `Requeue`: `Requeue` also resets a row that is only backing off, which the dry run would not have shown.
- The command reads `DATABASE_URL` only. On a cluster it runs through a port-forward.

## Non-goals

- An admin screen, or a requeue without a person. Only a permanent record error parks a row, so it is rare and its cause must be fixed first.

## Non-functional requirements

- Safety: a published row and a row that is backing off are never changed.
- Performance: `-limit` (default 100) bounds the printed rows; the number of matching rows is always complete.

## Data classification

No new data is collected, stored or sent. The output holds event id, topic, event type, attempts, publish error and creation time. The payload and the aggregate id, which can name a person, are left out.

## Threat model

- Tampering: the command needs the database credentials of the service, which already allow the same change by SQL.
- Tampering: filter values are bound as query parameters, and the table name must be a lowercase identifier.
- Information disclosure: see Data classification.
