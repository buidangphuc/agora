# infra/gitops/platform

Raw manifests. The previews read the files of their stores directly. An environment renders the same files through `templates/stores.tpl`, which only takes the pods and Jobs away when the environment is off.

| Folder | Deployed by |
|---|---|
| `postgres`, `infra` | the environments (`envs/<env>/stores.yaml` names the files) and the previews (`tools/devenv/agora_env.py` names them) |
| `ingress-nginx` | Nothing yet. Its ConfigMap holds the log format and the snippet permission that the Ingresses of `buyer` and `seller` need. A preview runs `buyer` without them: `agora_env.py` removes the annotations, so the access log of a preview is not redacted and shows hand-off codes. Apply it with the first environment that keeps the annotations |
| `analytics`, `featurestore`, `finetune`, `forecast`, `mlflow`, `modelserve`, `monitoring`, `recsys`, `search-indexer` | **Nothing.** The machine learning, data and monitoring manifests are kept as files, and their tests still check them |

Data on a claim: `postgres`, `infra/redpanda.yaml`, `infra/flipt.yaml` and `infra/qdrant.yaml`. **No claim yet:** `infra/minio.yaml` and `infra/opensearch.yaml` (`emptyDir`) and `infra/valkey.yaml` (no volume).
No environment runs these three; a test refuses a store without a claim in an environment, so add the claim with the first context that needs it.

The kept folders still describe the cluster they ran on: the namespace `marketplace`, credentials from a Vault through External Secrets, and image tags of that time.
No cluster has these any more. Before one of them is deployed again, give it the namespace of its environment, a Secret, and images that were pushed.
