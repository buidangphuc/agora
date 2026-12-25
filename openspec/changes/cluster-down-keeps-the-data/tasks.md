## 1. Commands

- [x] 1.1 [unit] Red tests with a faked `docker`, `kind` and `kubectl`: stop, start, new cluster, wait for the node, delete
- [x] 1.2 `Makefile` and `kind/bootstrap.sh`

- [x] 1.3 [unit] Red tests, then code: `kind` that cannot list the clusters, and the warning about a prune

## 2. Documents

- [x] 2.1 READMEs, skill, plan, feature manifest and floor

## 3. Proof on kind

- [ ] 3.1 `cluster-down` and `cluster-up` with `dev` and `staging` on: the node gets ready with the same API address, ingress and ArgoCD work, and Gitea and the registry are reachable from the cluster
  Open: a kind node after `docker stop` and `docker start` was not tried. Look at a changed address of the container.
- [ ] 3.2 After it all Applications are Healthy with the same image tags, a user registered before can log in, no value of a Secret changed, and Postgres and Redpanda started without a repair
  Open: for the next run on a cluster.
- [ ] 3.3 While the cluster is stopped, `deploy.py dev audit` and an automatic run end within seconds and say that the environment does not run
  Open: only a refused port was measured without a cluster (0.4 s, 2026-12-25).
- [ ] 3.4 The time of `cluster-up` after a stop, and the memory that is free after `cluster-down`
  Open: for the next run on a cluster.
