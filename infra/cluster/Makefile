# Local GitOps deploy plane (EKS/ECR/ALB/ArgoCD stand-ins). See README.md.
.PHONY: ci-up ci-down cluster-up preview-cluster-up dev-cluster-up cluster-down images argocd-ui gitops-push smoke status release-tag smoke-staging status-staging

GITEA := $(CURDIR)/../../tools/devenv/gitea.py

ci-up:                 ## Gitea outside the cluster, its runner and the poller of GitHub main
	python3 $(GITEA) up
	python3 $(GITEA) runner-install

ci-down:               ## stop Gitea, the runner and the poller; the data is kept
	python3 $(GITEA) down

cluster-up:            ## kind + registry + ingress + argocd + gitea + app-of-apps
	bash kind/bootstrap.sh
	bash gitea/bootstrap-gitea.sh

preview-cluster-up:    ## kind + registry + ingress + argocd + gitea + only the e2e preview ApplicationSets (no marketplace stack)
	bash kind/bootstrap.sh
	ROOT_APP=preview-root-app.yaml bash gitea/bootstrap-gitea.sh

dev-cluster-up:        ## kind + registry + ingress + argocd + gitea + only the `dev` environment (tools/devenv/deploy.py)
	bash kind/bootstrap.sh
	bash dev-secrets.sh
	ROOT_APP=dev-root-app.yaml bash gitea/bootstrap-gitea.sh

images:                ## retag local service images -> registry (ECR) and push
	bash images/images.sh push

release-tag:           ## retag images with the commit sha + bump the tags in infra/gitops/envs  (TAG=<sha> RELEASE_ENV=staging|local DRY_RUN=1)
	bash images/images.sh release

gitops-push:           ## publish infra/gitops to LOCAL Gitea only (scratch clone; no commit/push in the agora repo)
	bash gitea/publish-gitops.sh

argocd-ui:             ## port-forward ArgoCD UI to https://localhost:8083 (admin / printed pw)
	@kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo
	kubectl -n argocd port-forward svc/argocd-server 8083:443

status:                ## ArgoCD apps + marketplace pods
	kubectl -n argocd get applications -o wide
	kubectl -n marketplace get pods 2>/dev/null || true

smoke:                 ## run e2e smoke against the cluster ingress
	bash smoke.sh local

status-staging:        ## staging overlay on kind (ns marketplace-staging)
	kubectl -n argocd get applications -o wide | grep -E 'NAME|-staging' || true
	kubectl -n marketplace-staging get rollout,deploy,pods 2>/dev/null || true

smoke-staging:         ## wait for the staging overlay to be Healthy, then run e2e smoke against it
	kubectl --context kind-marketplace -n marketplace-staging rollout status deploy/buyer --timeout=180s
	kubectl --context kind-marketplace -n marketplace-staging wait --for=jsonpath='{.status.phase}'=Healthy rollout/gateway --timeout=180s
	bash smoke.sh staging

cluster-down:          ## delete the cluster; Gitea and the registry keep running
	kind delete cluster --name marketplace
