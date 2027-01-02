# infra/gitops/platform

Raw manifests. An environment renders these files through `templates/stores.tpl`, which only takes the pods and Jobs away when the environment is off. `templates/storage-ingress.tpl` adds the public host of MinIO, `storage.<env>.localtest.me`, for an environment that has MinIO.

| Folder | Deployed by |
|---|---|
| `postgres`, `infra` | the environments (`envs/<env>/stores.yaml` names the files) |
| `ingress-nginx` | `infra/cluster/kind/bootstrap.sh`, which puts the data of this ConfigMap into the upstream manifest. It holds the log format and the snippet permission that the Ingresses of `buyer` and `seller` need. |
| `analytics`, `featurestore`, `finetune`, `forecast`, `mlflow`, `modelserve`, `monitoring`, `recsys`, `search-indexer` | **Nothing.** The machine learning, data and monitoring manifests are kept as files, and their tests still check them |

Every store keeps its data on a claim; a test refuses one without a claim in an environment.
MinIO reads its login and the key for encrypted buckets from the Secret `minio-credentials`. `env-secrets.sh` generates it for an environment and gives `engagement`, `listing`, `shop` and `verification` the same login.

The kept folders still describe the cluster they ran on: the namespace `marketplace`, credentials from a Vault through External Secrets, and image tags of that time.
No cluster has these any more. Before one of them is deployed again, give it the namespace of its environment, a Secret, and images that were pushed.
