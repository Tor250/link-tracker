COVERAGE_FILE ?= coverage.out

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
	@echo "  \033[36mmake test-integration\033[0m - Run integration tests (tag: integration)"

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

## test-integration: run integration tests with Testcontainers (+10 bonus)
.PHONY: test-integration
test-integration:
	@echo "Building Docker image for Scrapper..."
	@docker build -t link-tracker-scrapper:latest -f cmd/scrapper/Dockerfile .
	@echo "Running integration tests..."
	@go test -tags=integration -v -count=1 ./internal/infrastructure/postgres ./internal/infrastructure/repository/postgres ./integration/...
