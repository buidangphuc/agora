# Local GitOps deploy plane (EKS/ECR/ALB/ArgoCD stand-ins). See README.md.
.PHONY: ci-up ci-down preview-cluster-up cluster-up cluster-down cluster-delete argocd-ui gitops-push status

GITEA := $(CURDIR)/../../tools/devenv/gitea.py

ci-up:                 ## Gitea outside the cluster, its runners and the poller of GitHub main
	python3 $(GITEA) up
	for image in go apps; do docker build -t agora-ci-$$image:local - < ../docker/ci/$$image.Dockerfile || exit 1; done
	python3 $(GITEA) runner-install

ci-down:               ## stop Gitea, the runners and the poller; the data is kept
	python3 $(GITEA) down

preview-cluster-up:    ## kind (new, or the stopped one) + registry + ingress + argocd + gitea + only the e2e preview ApplicationSets
	bash kind/bootstrap.sh
	ROOT_APP=preview-root-app.yaml bash gitea/bootstrap-gitea.sh

cluster-up:            ## kind (new, or the stopped one) + registry + ingress + argocd + gitea + every environment of infra/gitops/envs (tools/devenv/deploy.py)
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

cluster-down:          ## stop the cluster and keep its data; cluster-up starts it again; Gitea and the registry keep running
	@clusters="$$(kind get clusters)" || exit 1; \
	if printf '%s\n' "$$clusters" | grep -qx marketplace; then \
		docker stop -t 60 marketplace-control-plane && \
		echo "The data is in the stopped container: no docker system prune or docker container prune until cluster-up, they remove it."; \
	else \
		echo "there is no cluster marketplace"; \
	fi

cluster-delete:        ## delete the cluster with all its data (CONFIRM=marketplace); Gitea and the registry keep running
	@if [ "$(CONFIRM)" != marketplace ]; then \
		echo "cluster-delete removes the databases, topics and generated Secrets of every environment and preview for good." >&2; \
		echo "To keep them, use cluster-down. To delete: make -C infra/cluster cluster-delete CONFIRM=marketplace" >&2; \
		exit 1; \
	fi
	kind delete cluster --name marketplace
