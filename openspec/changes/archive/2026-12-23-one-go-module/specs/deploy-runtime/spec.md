## MODIFIED Requirements

### Requirement: One settings file per service

The settings of a service deployed by `charts/service` SHALL live in `platform-gitops/services/<svc>.yaml` and nowhere else. The ApplicationSet `marketplace-services` SHALL generate one local Application per file with a git files generator over `services/*.yaml`; `team-frontend-seller` and `team-frontend-admin` SHALL be excluded until they are deployed. No Application and no ApplicationSet SHALL carry inline chart values. Units deployed from raw manifests keep their own Application.

#### Scenario: The ApplicationSet serves every service file

- **WHEN** the files of `services/`, the ApplicationSets and the Applications of `argocd/apps` are read
- **THEN** every file except the two excluded frontends yields an Application named after the service, and no `Application` renders `charts/service`
- **VERIFIED BY**: `platform-gitops/tests/test_service_layout.py` `test_the_applicationset_serves_every_service_file`

#### Scenario: No ApplicationSet carries inline values

- **WHEN** the Helm sources of the local, staging and e2e preview ApplicationSets are read
- **THEN** none has `values`, `valuesObject` or `parameters`, each lists `services/<svc>.yaml`, and every listed file that is not written per preview exists
- **VERIFIED BY**: `platform-gitops/tests/test_service_layout.py` `test_no_applicationset_carries_inline_values_or_a_missing_file`

#### Scenario: Every Go unit is deployed or named as left out

- **WHEN** the Go units of `units.yaml` are compared with `services/`
- **THEN** each one has a file and is served by the ApplicationSet, except `analytics` (raw manifests) and `eval` (not in the cluster)
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_unit_is_deployed_or_named_as_left_out`
