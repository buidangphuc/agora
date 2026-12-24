## REMOVED Requirements

### Requirement: Session acquisition context is an evaluated ranker training feature

**Reason**: The result could never be used. The serving ranker accepts only `RANKING_FEATURES`, `rank_training@v2` has no session columns, and the codes of the campaigns differed from run to run.

**Migration**: None. The run report loses `context_features`, `context_reason` and `context_metrics`, which nothing reads. "Exported tracking Parquet carries consent and context columns" stays as it is, so the data for a later version is still collected.
