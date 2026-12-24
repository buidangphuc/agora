# Contract versioning

How the gRPC contract changes without breaking a client. Every package is `v1` today (`contracts/platform/<domain>/v1`); no
`v2` exists. The contract has one source, `contracts` ([ADR-0021](../adr/0021-one-proto-source.md)).

---

## 1. Rules inside a version

1. **Never remove, renumber or change the type of a field** within a package:
   ```protobuf
   // Wrong: a consumer built on the old file reads the wrong field.
   message Listing {
     string title = 2; // the number was changed from 1 to 2
   }

   // Right: add a new field with the next free number.
   message Listing {
     string id = 1;
     string title = 2;
     string brand = 12; // new field
   }
   ```
2. **`buf breaking` checks this.** The rule set is `FILE` (`contracts/buf.yaml`).
   - `make contract-breaking` compares the working tree with `HEAD`.
   - The `proto` job of the gate (`tools/asdlc/ci_local.sh`) compares it with the merge base of the branch and `origin/main`.
     A breaking change fails the gate. There is no hosted CI that would block the merge.
3. `contracts/wire_gates_test.sh` proves that lint, breaking changes and renumbering are really caught.

---

## 2. Moving to a new version (`v1` to `v2`)

This is the procedure for a change that cannot stay compatible. It has not been used yet, so the code below is an example.
Both versions run side by side until nobody calls the old one:

```
contracts/platform/listing/
├── v1/
│   └── listing.proto   # package platform.listing.v1; serves the existing clients
└── v2/
    └── listing.proto   # package platform.listing.v2; the new shape
```

### Step 1: add the `v2` package

Create `v2/listing.proto` with the package `platform.listing.v2`:

```protobuf
syntax = "proto3";

package platform.listing.v2;

service ListingService {
  rpc GetProduct(GetProductRequest) returns (GetProductResponse);
  rpc CreateProduct(CreateProductRequest) returns (CreateProductResponse);
}
```

### Step 2: serve both versions

The service registers both on the same gRPC port. In `listing` that is in `contexts/catalog/listing/internal/app/app.go`:

```go
listingv1.RegisterListingServiceServer(srv, v1Handler)
listingv2.RegisterListingServiceServer(srv, v2Handler)
```

### Step 3: route both and move the consumers

- The gateway needs a forwarder for the new service (`edge/gateway/internal/edge`, mounted in `server.go`). It then serves
  `/platform.listing.v1.ListingService/*` and `/platform.listing.v2.ListingService/*`.
- Add the new package to the list of each consumer that generates only what it uses: `paths` in
  `packages/web/contract/buf.gen.yaml` and the list in `contexts/ai/ai/scripts/gen_proto.py`. The Go code covers the whole
  contract.
- Move the consumers one at a time. The others keep calling `v1`.
- Kafka payloads carry the full type name in `EventEnvelope.type`, so an event in a new package needs a consumer that knows
  both names before the producer switches.

### Step 4: remove `v1`

1. Mark it with `option deprecated = true;`.
2. Check that nobody calls it: search the repository, and look at the call metrics of the gateway in Prometheus (compose
   profile `observability`).
3. Remove it. `buf breaking` fails on a deleted file, so do it in a pull request of its own that says so.

---

## 3. Regenerate after a change

Do not copy a `.proto` file into a unit (ADR-0021).

1. `make contract-check`: `buf lint`, `buf breaking` and the dashboard check.
2. Generate the code: `make proto` for all Go units, `npm run proto` in any one app for the three web apps,
   `make -C contexts/ai/ai proto` for `ai`.
3. `contracts/consumer_codegen_test.sh` generates and builds every consumer.
