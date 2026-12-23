PROTO_DIR := platform-core/packages/proto
GO_SHARED := packages/go
LINT_CONFIG := $(CURDIR)/packages/go/.golangci.yml
PYTHON ?= python3

BIN_team-analytics := consumer
BIN_team-gateway := gateway
BIN ?= $(or $(BIN_$(UNIT)),server)

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN{FS=":.*?## "} /^[a-zA-Z_-]+:.*?## /{printf "  %-18s %s\n", $$1, $$2}' $(firstword $(MAKEFILE_LIST))

.PHONY: go-unit
go-unit:
	@test -n "$(UNIT)" || { echo "set UNIT=<directory of a Go unit>, e.g. UNIT=contexts/audit/audit" >&2; exit 2; }
	@test -f "$(UNIT)/go.mod" || test -d "$(UNIT)/cmd" || { echo "UNIT=$(UNIT): neither a go.mod nor a cmd/ there" >&2; exit 2; }

.PHONY: proto
proto: go-unit ## Generate the gRPC stubs of UNIT with buf (the shared ones for a unit of the root module)
	cd $(or $(patsubst %/buf.gen.yaml,%,$(wildcard $(UNIT)/buf.gen.yaml)),$(GO_SHARED)) && buf generate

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
	cd $(UNIT) && go run ./cmd/$(BIN) migrate up

.PHONY: tidy
tidy: go-unit ## Run go mod tidy in the module of UNIT
	cd $(UNIT) && go mod tidy

.PHONY: docker
docker: go-unit ## Build the image UNIT:dev (a unit of the root module from infra/docker/go.Dockerfile)
	docker build -t $(notdir $(UNIT)):dev $(if $(wildcard $(UNIT)/Dockerfile),--build-arg BIN=$(BIN) $(UNIT),-f infra/docker/go.Dockerfile --build-arg UNIT=$(UNIT) .)

.PHONY: contract-lint
contract-lint: ## Lint the proto contract
	cd $(PROTO_DIR) && buf lint

.PHONY: contract-breaking
contract-breaking: ## Fail on a breaking contract change against HEAD
	cd $(PROTO_DIR) && buf breaking --against "$$(git rev-parse --show-toplevel)/.git#ref=HEAD,subdir=$(PROTO_DIR)"

.PHONY: contract-proto
contract-proto: contract-lint contract-breaking ## Lint, compare and generate the contract into platform-core/gen
	cd $(PROTO_DIR) && buf generate

.PHONY: dashboards-check
dashboards-check: ## Validate the provisioned Grafana dashboards and datasources
	$(PYTHON) platform-core/infra/observability/check_dashboards.py

.PHONY: contract-check
contract-check: contract-lint contract-breaking dashboards-check ## Gate of platform-core: contract and dashboards
