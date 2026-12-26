## 1. Certificate

- [x] 1.1 [unit] Red tests: hosts of every environment, a second run, a new environment, renewal, the key stays here, the controller serves it
- [x] 1.2 `infra/cluster/ingress-cert.sh` and `kind/bootstrap.sh`

## 2. Settings of staging

- [x] 2.1 [unit] Red tests: the seed, the limits, the windows
- [x] 2.2 `gateway.yaml` and `identity.yaml` of `staging`

## 3. Documents

- [ ] 3.1 READMEs, plan, feature manifest and floor

## 4. Proof on kind

- [ ] 4.1 https to `api.staging.localtest.me` works with the authority and fails without it, also after cluster-down and cluster-up; a second cluster-up restarts no controller
- [ ] 4.2 The scenarios that today's services can serve are green in `staging` over the public hosts
