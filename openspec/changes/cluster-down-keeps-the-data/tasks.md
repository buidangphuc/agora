## 1. Commands

- [x] 1.1 [unit] Red tests with a faked `docker`, `kind` and `kubectl`: stop, start, new cluster, wait for the node, delete
- [x] 1.2 `Makefile` and `kind/bootstrap.sh`

- [x] 1.3 [unit] Red tests, then code: `kind` that cannot list the clusters, and the warning about a prune

## 2. Documents

- [x] 2.1 READMEs, skill, plan, feature manifest and floor

## 3. Proof on kind

- [x] 3.1 `cluster-down` and `cluster-up` with `dev` and `staging` on: the node gets ready with the same API address, ingress and ArgoCD work, and Gitea and the registry are reachable from the cluster
  Evidence: 2026-12-26, the same API address, `api.dev` and `api.staging` answer 200, `cluster-up` applied the root Application from Gitea and the images came from the registry.
- [x] 3.2 After it all Applications are Healthy with the same image tags, a user registered before can log in, no value of a Secret changed, and Postgres and Redpanda started without a repair
  Evidence: 2026-12-26, all 14 Applications Healthy; images, hashes of all Secrets, claims, topics, offsets of `identity.events`, migration versions and user counts equal before and after; a user of each environment logs in. Both Postgres log `database system was shut down`, no recovery. For Redpanda only the topics and offsets were compared.
- [x] 3.3 While the cluster is stopped, `deploy.py dev audit` and an automatic run end within seconds and say that the environment does not run
  Evidence: 2026-12-26, `deploy.py dev audit` ends with rc 1 and `does not run on this machine`, `pipeline.py auto dev` with rc 0 and `nothing is released`, each in less than 1 s.
- [x] 3.4 The time of `cluster-up` after a stop, and the memory that is free after `cluster-down`
  Evidence: 2026-12-26, `cluster-up` 51 s, all Healthy within 3 minutes more; used memory of the Docker VM 4.0 GiB before and 1.3 GiB after `cluster-down`, which took 60 s because Docker had to kill the node.
