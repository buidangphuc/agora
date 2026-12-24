## Why

The GBDT stage trains a second model to find out whether the acquisition source of a session helps ranking. Nobody can use the
answer: the serving ranker in `ai` accepts exactly `RANKING_FEATURES`, so the variant is never published. The dataset
`rank_training@v2` has no session columns, so on real data the run only trains the baseline variant once more. The variant could
not be served as it is either, because every run numbers the sources, media and campaigns anew.

## What Changes

- The GBDT stage no longer evaluates a session-context variant. A promotable run fits two models instead of three: one for the
  holdout, one that ships.
- **BREAKING**: the `gbdt` part of the run report loses `context_features`, `context_reason` and `context_metrics`. Nothing
  reads them.
- Session columns in a ranking dataset are ignored.
- The tracking export keeps its seven consent and context columns.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `recommendations`: the requirement on the evaluated session context is removed.
- `gbdt-ranking-training`: a new requirement states what one run fits and that it reads only the ranking features.

## Impact

- `recsys`: `recsys/ranker/stage.py`, `recsys/ranker/training.py`, tests, README, FEATURES.yaml.
- `ai`, `featurestore` and `analytics` do not change. The e2e check of the export columns stays.

## Non-goals

Campaign features in the served model. The README of `recsys` lists what a later version needs. The export columns and the GA4
session import stay.

## Non-functional requirements

- A promotable run makes one training fit less: two instead of three, and two instead of four with session columns.
- For the same dataset, snapshots and settings the published model and its metrics are the same as before.

## Rollout and rollback

Only the batch job changes. A model that was published before stays valid, since its format and feature list are unchanged. A
rollback is the previous image.

## Data classification

No field, store, event or log line is added. The job reads three columns less where a dataset has them.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Session source, medium and campaign of a visitor | They reach a trained model without a decision | Training selects a fixed list of dataset columns that does not contain them |
| The served ranking | The removal changes the published model | A test compares model and report with and without session columns |
