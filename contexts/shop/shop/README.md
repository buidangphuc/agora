# shop

The shop of a seller: name, slug, sending place, look and whether it is open (ADR-0026). A shop has its own id; one owner has one shop.

Port 50068, database `shop_db`, contract `platform.shop.v1`. It calls only `audit`. `ward_code` and the suspension reason code go only to the owner and to staff with `shop.view`, and the staff note only to staff with `shop.view`; a suspension needs `shop.suspend`, a reason code (a note of at most 500 characters, required for `other`) and is audited first. Name and tagline are refused when they hold contact details or a word of `packages/go/pkg/textcheck/words.txt`. Every refused rule sends an ErrorInfo reason of `contracts/testdata/refusal-reasons.json`.

## Erasure

The group `shop.erasure` reads `identity.events` from the start. It retries a failed `UserErased` without an end, so a database outage neither skips nor dead-letters it; only an unreadable record goes to the dead letters. A worker (every 30 s) deletes `<shop_id>/` in the bucket at once and again 5 minutes after the last upload link has expired, with a backoff of up to 1 hour. Hashes and applied event ids are deleted after 14 days.

## Announcing all shops again

`server resend` writes one `ShopChanged` with the present values and a new event id for every shop, in batches of 100 in shop id order, through the outbox; the running service sends the rows. It changes no shop and prints `shops=<n>`. Use it to fill an empty copy in a consumer. It takes the settings of the service.

## Data

| Table | Holds |
|---|---|
| `shops` | One row per shop, one per owner, with a version that grows with every change |
| `erased_owners` | SHA-256 of an erased owner id |
| `image_deletions` | Shops whose images still have to be deleted |
| `processed_events` | Events already applied |
| `outbox_events` | `ShopChanged` and `ShopErased` for `shop.events`, key shop id; a sent one is deleted after 7 days |

## Settings

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_URL` | required | `shop_db`, login `shop_app` |
| `KAFKA_BROKERS` | local default | Required in `staging` and `prod` |
| `UPSTREAM_AUDIT_ADDR` | required | Audit service |
| `STORAGE_ENDPOINT` | required | Object storage as the service reaches it |
| `STORAGE_PUBLIC_ENDPOINT` | `STORAGE_ENDPOINT` | Object storage as a browser reaches it |
| `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY` | required | Not `minioadmin` in `staging` and `prod` |
| `STORAGE_BUCKET` | `shop-images` | Bucket of the banners |
| `STORAGE_REGION`, `STORAGE_USE_SSL` | `us-east-1`, `false` | |
| `SHOP_EVENTS_TOPIC` | `shop.events` | Topic of the outbox |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Source of `UserErased` |
| `SHOP_ERASURE_CONSUMER_GROUP` | `shop.erasure` | |
| `SHOP_ERASURE_DLQ_TOPIC` | `identity.events.shop.dlq` | |

## Test

`go test ./contexts/shop/shop/...` needs Docker.
