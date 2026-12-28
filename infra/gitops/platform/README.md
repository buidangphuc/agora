# infra/gitops/platform

Raw manifests. The previews read the files of their stores directly. An environment renders the same files through `templates/stores.tpl`, which only takes the pods and Jobs away when the environment is off. `templates/storage-ingress.tpl` adds the public host of MinIO, `storage.<env>.localtest.me`, for an environment that has MinIO; a preview has no such host.

| Folder | Deployed by |
|---|---|
| `postgres`, `infra` | the environments (`envs/<env>/stores.yaml` names the files) and the previews (`tools/devenv/agora_env.py` names them) |
| `ingress-nginx` | `infra/cluster/kind/bootstrap.sh`, which puts the data of this ConfigMap into the upstream manifest. It holds the log format and the snippet permission that the Ingresses of `buyer` and `seller` need. A preview runs `buyer` without them: `agora_env.py` removes the annotations, so the access log of a preview is not redacted and shows hand-off codes |
| `analytics`, `featurestore`, `finetune`, `forecast`, `mlflow`, `modelserve`, `monitoring`, `recsys`, `search-indexer` | **Nothing.** The machine learning, data and monitoring manifests are kept as files, and their tests still check them |

Every store keeps its data on a claim; a test refuses one without a claim in an environment.
MinIO reads its login and the key for encrypted buckets from the Secret `minio-credentials`. `env-secrets.sh` generates it for an environment and gives `listing`, `shop` and `verification` the same login. `db-secrets.sh` creates it for a preview, with the login of compose, because a preview takes its settings from compose.

The kept folders still describe the cluster they ran on: the namespace `marketplace`, credentials from a Vault through External Secrets, and image tags of that time.
No cluster has these any more. Before one of them is deployed again, give it the namespace of its environment, a Secret, and images that were pushed.
