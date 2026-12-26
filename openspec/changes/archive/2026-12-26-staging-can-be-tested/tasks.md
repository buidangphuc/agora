## 1. Certificate

- [x] 1.1 [unit] Red tests: hosts of every environment, a second run, a new environment, renewal, the key stays here, the controller serves it
- [x] 1.2 `infra/cluster/ingress-cert.sh` and `kind/bootstrap.sh`

## 2. Settings of staging

- [x] 2.1 [unit] Red tests: the seed, the limits, the windows
- [x] 2.2 `gateway.yaml` and `identity.yaml` of `staging`

## 3. Documents

- [x] 3.1 READMEs, plan, feature manifest and floor

## 4. Proof on kind

- [x] 4.1 https to `api.staging.localtest.me` works with the authority and fails without it, also after cluster-down and cluster-up; a second cluster-up restarts no controller
  Evidence: 2026-12-26: curl and httpx get `ok` with the authority and refuse the host without it. A second cluster-up kept the certificate and the controller pod; cluster-down and cluster-up kept the certificate, and all 15 Applications were Healthy again. The first change of the
  controller took the address of the four Ingresses away for about 45 s; the hosts answered meanwhile.
- [x] 4.2 The scenarios that today's services can serve are green in `staging` over the public hosts
  Evidence: 2026-12-26, `identity` and `edge` released in `dev` and promoted, then 7 scenarios (referral voucher, new service, session revocation, banned user, account numbers, V28 stop from the list, labeler account) in 5 rounds of 13 to 18 s: 35 of 35 green, one round after a stop and start
  of the cluster, one with the authority that refuses IP addresses. This was a run by hand, one scenario after another.
