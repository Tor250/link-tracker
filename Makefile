COVERAGE_FILE ?= coverage.out
INTEGRATION_TEST_TIMEOUT ?= 25m

# Get all directories in cmd/ as available modules
MODULES := $(notdir $(wildcard cmd/*))

# Packages for unit test coverage. Excludes generated protobuf package and integration tests.
TEST_PACKAGES := $(shell go list ./... | grep -v '^link-tracker/api/grpc$$' | grep -v '^link-tracker/integration$$')

# Help target - display usage information
.PHONY: help
help:
	@echo "Available commands:"
	@echo "  \033[36mmake build\033[0m - Build all modules ($(MODULES))"
	@$(foreach mod,$(MODULES),echo "  \033[36mmake build_$(mod)\033[0m - Build $(mod) module";)
	@echo "  \033[36mmake test\033[0m - Run unit tests"
	@echo "  \033[36mmake test-integration-db\033[0m - Run postgres/repository integration tests"
	@echo "  \033[36mmake test-integration-app\033[0m - Run Bot<->Scrapper HTTP integration test"
	@echo "  \033[36mmake test-integration\033[0m - Run integration tests from ./integration/..."
	@echo "  \033[36mmake test-kafka-e2e\033[0m - Run Scrapper -> Kafka -> Bot integration test"
	@echo "  \033[36mmake test-agent-e2e\033[0m - Run Scrapper -> Agent -> Bot Kafka integration test"
	@echo "  \033[36mmake test-valkey-e2e\033[0m - Run Scrapper GET /list caching integration test"
	@echo "  \033[36mmake infra-up\033[0m - Start Postgres + Kafka + Valkey + monitoring stack for local run"
	@echo "  \033[36mmake monitoring-up\033[0m - Start Prometheus + Grafana + Pushgateway"
	@echo "  \033[36mmake load-test\033[0m - Run load test (use LOADTEST_ARGS for custom flags)"
	@echo "  \033[36mmake load-test-no-cache\033[0m - Load test scenario without Valkey"
	@echo "  \033[36mmake load-test-valkey\033[0m - Load test scenario with Valkey only"
	@echo "  \033[36mmake load-test-client-cache\033[0m - Load test scenario with Valkey + client-side cache"

.PHONY: build
build:
	@echo "Building all modules: $(MODULES)"
	@mkdir -p bin
	@$(foreach mod,$(MODULES),echo "Building module: $(mod)"; go build -o ./bin/$(mod) ./cmd/$(mod);)

# Convenience targets for building individual modules
.PHONY: $(addprefix build_,$(MODULES))
$(addprefix build_,$(MODULES)):
	@modulename=$(subst build_,,$@); \
	echo "Building module: $$modulename"; \
	mkdir -p bin; \
	go build -o ./bin/$$modulename ./cmd/$$modulename

## test: run unit tests
.PHONY: test
test:
	@go test $(TEST_PACKAGES) -race -count=1 -coverprofile=$(COVERAGE_FILE)
	@go tool cover -func=$(COVERAGE_FILE) | grep ^total | tr -s '\t'

## test-integration-db: run postgres/repository integration tests
.PHONY: test-integration-db
test-integration-db:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./internal/infrastructure/postgres ./internal/infrastructure/repository/postgres

## test-integration: run end-to-end integration tests from ./integration/...
.PHONY: test-integration
test-integration:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./integration/...

## test-integration-app: run Bot<->Scrapper HTTP integration
.PHONY: test-integration-app
test-integration-app:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./integration -run TestScrapperEndpoints_E2E

.PHONY: test-kafka-e2e
test-kafka-e2e:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./integration -run TestScrapperToKafkaToBot_Integration

.PHONY: test-agent-e2e
test-agent-e2e:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./integration -run TestAIAgentPipeline_KafkaIntegration

.PHONY: test-valkey-e2e
test-valkey-e2e:
	@go test -tags=integration -v -count=1 -timeout=$(INTEGRATION_TEST_TIMEOUT) ./integration -run TestValkeyCache_E2E

.PHONY: load-test
load-test:
	@go run ./tests/loadtest/main.go -addr=http://localhost:8080 -duration=5m -ramp-up=1m -workers=$$(($$(nproc)*2)) $(LOADTEST_ARGS)

.PHONY: load-test-no-cache
load-test-no-cache:
	@make load-test LOADTEST_ARGS="-mode=no-cache -report=tests/loadtest/no-cache.md"

.PHONY: load-test-valkey
load-test-valkey:
	@make load-test LOADTEST_ARGS="-mode=with-valkey -report=tests/loadtest/with-valkey.md"

.PHONY: load-test-client-cache
load-test-client-cache:
	@make load-test LOADTEST_ARGS="-mode=with-client-cache -report=tests/loadtest/with-client-cache.md"

.PHONY: infra-up
infra-up:
	@docker compose up -d postgres zookeeper kafka-1 kafka-2 kafka-3 schema-registry kafka-ui topic-init valkey-1 valkey-2 valkey-3 valkey-init pushgateway prometheus grafana

.PHONY: monitoring-up
monitoring-up:
	@docker compose up -d pushgateway prometheus grafana
