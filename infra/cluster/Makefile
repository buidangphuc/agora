# Local GitOps deploy plane (EKS/ECR/ALB/ArgoCD stand-ins). See README.md.
.PHONY: ci-up ci-down preview-cluster-up cluster-up cluster-down argocd-ui gitops-push status

GITEA := $(CURDIR)/../../tools/devenv/gitea.py

ci-up:                 ## Gitea outside the cluster, its runner and the poller of GitHub main
	python3 $(GITEA) up
	python3 $(GITEA) runner-install

ci-down:               ## stop Gitea, the runner and the poller; the data is kept
	python3 $(GITEA) down

preview-cluster-up:    ## kind + registry + ingress + argocd + gitea + only the e2e preview ApplicationSets
	bash kind/bootstrap.sh
	ROOT_APP=preview-root-app.yaml bash gitea/bootstrap-gitea.sh

cluster-up:            ## kind + registry + ingress + argocd + gitea + every environment of infra/gitops/envs (tools/devenv/deploy.py)
	bash kind/bootstrap.sh
	for stores in ../gitops/envs/*/stores.yaml; do bash env-secrets.sh "$$(basename "$$(dirname "$$stores")")" || exit 1; done
	ROOT_APP=environments-root-app.yaml bash gitea/bootstrap-gitea.sh

gitops-push:           ## publish infra/gitops to LOCAL Gitea only (scratch clone; no commit/push in the agora repo)
	bash gitea/publish-gitops.sh

argocd-ui:             ## port-forward ArgoCD UI to https://localhost:8083 (admin / printed pw)
	@kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo
	kubectl -n argocd port-forward svc/argocd-server 8083:443

status:                ## ArgoCD apps + pods of the environments and previews
	kubectl -n argocd get applications -o wide
	kubectl get pods -A | grep -E '^(NAMESPACE|agora-|e2e-)' || true

cluster-down:          ## delete the cluster; Gitea and the registry keep running
	kind delete cluster --name marketplace
