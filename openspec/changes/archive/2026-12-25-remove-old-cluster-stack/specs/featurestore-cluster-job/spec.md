## MODIFIED Requirements

### Requirement: The cluster runs the featurestore before recsys trains

The GitOps repo SHALL define a `featurestore` CronJob that runs, in one pod and in this order, `materialize`, `parity`
and `dataset`, a step starting only after the previous one succeeded. The CronJob SHALL be scheduled earlier in the day
than the recsys CronJob, and SHALL forbid concurrent runs. No environment
deploys the two CronJobs today; the manifests are kept.

#### Scenario: The three steps run in order

- **WHEN** the featurestore CronJob manifest is rendered
- **THEN** its init containers run `materialize` then `parity`, and its main container runs `dataset`, all from the
  `featurestore` image, with `concurrencyPolicy` `Forbid`
- **VERIFIED BY**: `infra/gitops/tests/test_featurestore_manifests.py` `test_materialize_then_parity_then_dataset_without_overlap`

#### Scenario: The featurestore is scheduled before recsys

- **WHEN** the featurestore and recsys CronJobs are rendered
- **THEN** the featurestore schedule fires at an earlier time of day than the recsys schedule
- **VERIFIED BY**: `infra/gitops/tests/test_featurestore_manifests.py` `test_featurestore_is_scheduled_before_recsys`
