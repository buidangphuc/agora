initiative: context-deploy

## Why

`make -C infra/cluster cluster-down` deletes the kind cluster, and with it the databases and generated Secrets of `dev` and `staging`. The cluster has to go down before every full e2e, because both do not fit in memory. The owner decided on
2026-12-25 that this command must not delete data.

## What Changes

- `cluster-down` stops the container of the kind node and keeps it.
- `cluster-up` and `preview-cluster-up` start a stopped cluster again, wait for the node, and go on as before.
- `cluster-delete` is new. It deletes the cluster only with `CONFIRM=marketplace` and says before that what is lost.
- `bootstrap.sh` names the cluster in every `kubectl` call. Between a stop and a start another cluster can be the current one, and the script would install ingress and ArgoCD there.

## Capabilities

### Modified Capabilities
- `local-ci-platform`

## Impact

`infra/cluster/Makefile`, `infra/cluster/kind/bootstrap.sh`, the documents that name the command.

## Decisions

- **The node is ready when it reported so after the start of its container.** After a start the API still holds the last state from before the stop, so `Ready` alone proves nothing.
- **60 seconds to stop**, so that the databases get more time to close than the 10 seconds of Docker.
- `deploy.py` needs no change: with a stopped node the port of the API refuses the connection at once, and the command says how to start the cluster.

## Non-goals

- A backup of the data. `cluster-delete`, a lost Docker volume and a reset of Docker still lose it.
- `agora_env.py preview up` does not start a stopped cluster; run `preview-cluster-up` first.
- `agora_env.py preview down` with a stopped cluster reports success, and the namespace stays on the node. The documents say to start the cluster first. A fix belongs into `agora_env.py`: stop with an error when the API does not answer.
- Protection from `docker system prune` and `docker container prune`. Both remove a stopped node, and the next `cluster-up` makes an empty cluster. A running node was safe from them. `cluster-down` and the documents warn.

## Non-functional requirements

- A stopped cluster uses no memory. It keeps its disk space.

## Data classification

Generated passwords and test data of a local cluster. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Data of the environments | Somebody deletes the cluster to free memory | `cluster-down` only stops it, and deleting needs the name of the cluster |
| Data of the environments | Somebody cleans up Docker while the cluster is stopped | Only a warning, printed by `cluster-down` and written in the documents |
| Another cluster of the user | The script writes to the current context | Every call names `kind-marketplace` |
| Generated Secrets | They stay on the disk while the cluster is stopped | Accepted: they are in the Docker volume of the node, as while it runs |
