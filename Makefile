PROTO_DIR := contracts
LINT_CONFIG := $(CURDIR)/packages/go/.golangci.yml
PYTHON ?= python3

BIN_analytics := consumer
BIN ?= $(or $(BIN_$(notdir $(UNIT))),server)
MIGRATIONS = $(dir $(UNIT))migrations/$(notdir $(UNIT))

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN{FS=":.*?## "} /^[a-zA-Z_-]+:.*?## /{printf "  %-18s %s\n", $$1, $$2}' $(firstword $(MAKEFILE_LIST))

.PHONY: go-unit
go-unit:
	@test -n "$(UNIT)" || { echo "set UNIT=<directory of a Go unit>, e.g. UNIT=contexts/audit/audit" >&2; exit 2; }
	@test -d "$(UNIT)/cmd" || { echo "UNIT=$(UNIT): no cmd/ there" >&2; exit 2; }

.PHONY: proto
proto: ## Generate the Go code of the contract into packages/go/gen, for every Go unit
	cd $(PROTO_DIR) && buf generate

.PHONY: build
build: go-unit ## Build all packages of UNIT
	cd $(UNIT) && go build ./...

.PHONY: run
run: go-unit ## Run cmd/BIN of UNIT (BIN defaults to the main binary)
	cd $(UNIT) && go run ./cmd/$(BIN)

.PHONY: test
test: go-unit ## Test UNIT with the race detector (DOCKER_HOST from the docker context if unset)
	@h="$${DOCKER_HOST:-$$(docker context inspect -f '{{.Endpoints.docker.Host}}' 2>/dev/null)}"; \
	if [ -n "$$h" ]; then export DOCKER_HOST="$$h"; fi; \
	cd $(UNIT) && go test -race ./...

.PHONY: lint
lint: go-unit ## Run golangci-lint on UNIT with the shared .golangci.yml
	cd $(UNIT) && go tool golangci-lint run --config $(LINT_CONFIG) ./...

.PHONY: check-env
check-env: go-unit ## Check that .env.example of UNIT matches its config struct
	cd $(UNIT) && go test ./internal/config -run TestEnvExampleInSync

.PHONY: check
check: go-unit ## Gate of UNIT: vet, lint, test and check-env (Docker tests must run, not skip)
	cd $(UNIT) && go vet ./...
	$(MAKE) lint UNIT=$(UNIT)
	GO_SDK_REQUIRE_DOCKER=1 $(MAKE) test UNIT=$(UNIT)
	$(MAKE) check-env UNIT=$(UNIT)

.PHONY: migrate
migrate: go-unit ## Apply the migrations of UNIT to DATABASE_URL
	@test -d "$(MIGRATIONS)" || { echo "UNIT=$(UNIT): no $(MIGRATIONS)" >&2; exit 2; }
	go run ./packages/go/cmd/migrate $(MIGRATIONS)

.PHONY: tidy
tidy: ## Run go mod tidy in the root module
	go mod tidy

.PHONY: docker
docker: go-unit ## Build the image agora-<unit>:dev, from the Dockerfile of UNIT or else the shared one
	docker build -t agora-$(notdir $(UNIT)):dev -f $(or $(wildcard $(UNIT)/Dockerfile),infra/docker/go.Dockerfile --build-arg UNIT=$(UNIT)) .

.PHONY: contract-lint
contract-lint: ## Lint the proto contract
	cd $(PROTO_DIR) && buf lint

.PHONY: contract-breaking
contract-breaking: ## Fail on a breaking contract change against HEAD
	cd $(PROTO_DIR) && buf breaking --against "$$(git rev-parse --show-toplevel)/.git#ref=HEAD,subdir=$(PROTO_DIR)"

.PHONY: contract-proto
contract-proto: contract-lint contract-breaking proto ## Lint, compare and generate: Go into packages/go/gen, the other languages into contracts/gen
	cd $(PROTO_DIR) && buf generate --template buf.gen.languages.yaml

.PHONY: dashboards-check
dashboards-check: ## Validate the provisioned Grafana dashboards and datasources
	$(PYTHON) infra/observability/check_dashboards.py

.PHONY: contract-check
contract-check: contract-lint contract-breaking dashboards-check ## Gate of the contract and the dashboards
