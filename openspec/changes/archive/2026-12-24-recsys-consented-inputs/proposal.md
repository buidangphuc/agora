## Why

A buyer who refuses personalisation is still used to personalise. recsys trains on `als_interactions@v1` and
`rank_training@v1`, which have no consent filter, although filtered versions exist. The two-tower model also reads
`user_activity` and `user_preferences`, which have no filtered version at all. The same old versions count reviews that a
moderator hid.

The row count gate makes it worse: a wave of withdrawals looks like a broken export, so the run is refused and the online
features of the people who withdrew stay readable.

## What Changes

- `user_activity@v3` and `user_preferences@v2` use the consent boundary of `als_interactions@v3`: consented events after the
  user's latest refusal. In `user_activity` it also covers favourites, follows and paid orders. A user without a consented
  event has no row.
- Favourites and follows older than 13 months do not count, so that deleting an old refusal event cannot bring back what it
  excluded.
- The row count gate skips views keyed by user. An export that also loses item rows is still refused. When a
  user view loses all its rows the run is accepted and prints a warning.
- The replaced definitions are deleted: `als_interactions` 1 and 2, `rank_training` 1, `item_popularity` 1, `user_activity` 2
  and `user_preferences` 1.
- recsys reads `als_interactions@v3`, `rank_training@v2`, `item_popularity@v2`, `user_activity@v3` and `user_preferences@v2`.
  Compose and the CronJob no longer repeat these paths; the CronJob keeps `DATASET_DIR` for its freshness guard.
- The unused CVR ranker of recsys is deleted.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `recommendations`: a new requirement extends the consent rule to every per-user input; the versions the two-tower stage reads.
- `governed-datasets`: the dataset versions.
- `feature-materialization`: the view versions, one version per name, and the row count rule for per-user views.
- `gbdt-ranking-training`: the versions the ranker trains on.
- `hidden-review-exclusion`: the definitions that count hidden reviews are deleted.
- `ml-stores-erasure`: the versions, and the registry may change.
- `item-attributes`: the version of `user_preferences`.

## Impact

- `featurestore`, `recsys`, two comments in `ai`, the compose and GitOps files of recsys, the e2e job drivers and steps.
- `ai` reads the online item features through `fs:item_popularity:current`, so it follows the new version by itself.
- `analytics` is unchanged: the export already carries the consent columns.

## Non-goals

A consent filter on per-listing totals, which have no user key. The retention of tracking events. Refunded and cancelled
orders in `paid_orders_30d`. What a refused run does with the online keys of a user who withdrew.

## Non-functional requirements

- The two views read the export once per run and add one aggregate over the denied events; the job stays within its limits.
- A missing consent value or column counts as refused, so an old or broken export can only remove rows of users.
  An export that lost only the consent columns or the user keys is not refused: it empties the user views, with a warning.
- A definition is changed only through a new version and a new lock entry.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `user_activity` counts per user | featurestore volume, Redis DB 2 | personal, behavioural | recommendations, with consent | snapshots are kept; online keys 48 h |
| `user_preferences.preferred_categories` per user | featurestore volume, Redis DB 2 | personal, behavioural | recommendations, with consent | snapshots are kept; online keys 48 h |
| `als_interactions`, `rank_training` rows per user | featurestore volume | personal, behavioural | model training, with consent | snapshots are kept |

No field is added. Rows of users without consent are removed.

## Threat model

- Asset: the behaviour of a buyer who refused personalisation.
- Abuse: a job reads an old definition without the filter. The old definitions no longer exist, and a test compares every
  default path of recsys with the registry and its consent rule.
- Abuse: consent is taken from an event after the refusal of another device. The boundary is the latest refusal of the
  stitched user, so older activity never returns.
- Abuse: many withdrawals keep the online keys alive through a refused run. Per-user views cannot refuse a run.
- Residual risk: a run refused for an item view keeps the online keys until the next accepted run or their 48 h end.

## Rollout and rollback

- Local volumes keep old snapshots, old Redis keys and a promoted model that names `item_popularity@v1`. Recreate the features
  volume and run the nightly chain once after the merge.
- With little consented traffic the structural gate can reject the first model; the serving generation then stays.
- Rolling back is a revert. The next run writes the old versions again.
