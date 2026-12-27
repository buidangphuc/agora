# shop

The shop of a seller: name, slug, sending place, look and whether it is open (ADR-0026). A shop has its own id; one owner has one shop.

Port 50068, database `shop_db`, contract `platform.shop.v1`. It calls only `audit`. `ShopService` answers `Unimplemented` until its handlers land.

## Data

| Table | Holds |
|---|---|
| `shops` | One row per shop, one per owner, with a version that grows with every change |
| `erased_owners` | SHA-256 of an erased owner id |
| `image_deletions` | Shops whose images still have to be deleted |
| `processed_events` | Events already applied |
| `outbox_events` | `ShopChanged` and `ShopErased` for `shop.events`, key shop id |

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
