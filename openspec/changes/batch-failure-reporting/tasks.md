## 1. platform-recsys

- [x] 1.1 Refresh the serving TTL when a run is refused or fails, test first
- [x] 1.2 Fail the run on a timestamp read error, test first
- [x] 1.3 Log failures after the serving switch and still apply the models, test first

## 2. platform-featurestore

- [x] 2.1 Refuse an empty required view and a sharp row drop in `materialize` and `parity`, test first
- [x] 2.2 `FEATURESTORE_MAX_ROW_DROP_PCT` in settings, compose and README
- [x] 2.3 Mark a refused run before the online write and record its threshold for `parity`, test first
- [x] 2.4 `platform-e2e`: accept an empty early snapshot in the nightly chain, test first; give the order and erasure scenarios a visitor's view
- [x] 2.5 Publish snapshots and online keys only for an accepted run, test first (with the recsys resolvers)
- [x] 2.6 Keep the accepted manifest when a repeat of the same `AS_OF` is refused, test first

## 3. Documentation

- [x] 3.1 READMEs, FEATURES.yaml entries and spec deltas
