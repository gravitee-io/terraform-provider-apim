APIM_USERNAME ?= admin
APIM_PASSWORD ?= admin
APIM_API1_USERNAME ?= api1
APIM_API1_PASSWORD ?= api1
APIM_SERVER_URL ?= http://localhost:30083/automation
APIM_OAS_BRANCH=4.12.x

.PHONY: speakeasy
# The Go of go.mod, as in CI: Speakeasy's lint step fails on a newer local Go.
speakeasy: export GOTOOLCHAIN = go$(shell awk '/^go /{print $$2}' go.mod)
speakeasy: ## Run speakeasy generation with curated examples and docs
	@rm -f terraform-provider-apim
	@mv ~/.terraformrc ~/.terraformrc.keep 2>/dev/null || true
	@terraform fmt -recursive > /dev/null
	@make doc-gen
	speakeasy run --output console --skip-versioning --skip-upload-spec
	@rm -rf examples/data-sources docs/data-sources examples/README.md USAGE.md > /dev/null
	@mv ~/.terraformrc.keep ~/.terraformrc 2>/dev/null || true
	@go build

.PHONY: lint
lint: lint-commits ## Run speakeasy lint accepting no error or warning
	@echo "Check OAS"
	@speakeasy lint openapi --schema automation-api-oas.yaml --max-validation-errors 0 --max-validation-warnings 0 --non-interactive
	@grep "// BEGIN GRAVITEE CLOUD INIT" internal/provider/provider.go > /dev/null || (echo "Cloud initializer code snippet appear to be missing" && exit 1)
	@terraform fmt -recursive -check || (echo "Error: Above terraform files are not properly formatted. Please run 'terraform fmt -recursive' to fix formatting issues" && exit 1)

.PHONY: lint-commits
lint-commits: node_modules ## Validate commit messages on the current branch (same range as CI)
	@echo "Check commitlint"
	@git fetch origin main 2>/dev/null || true
	@FROM=$$(git merge-base origin/main HEAD 2>/dev/null || git merge-base main HEAD 2>/dev/null); \
	if [ -z "$$FROM" ]; then \
	  echo "Could not find merge base with main; run: git fetch origin main"; \
	  exit 1; \
	fi; \
	npm exec -- commitlint --from "$$FROM" --to HEAD

node_modules: package.json package-lock.json
	@npm ci

.PHONY: lint-fix
lint-fix: ## Fix issues that can be found
	@terraform fmt -recursive

.PHONY: sync-oas
sync-oas: ## Copy OAS from APIM assuming the project is in ../gravitee-apim-management
	curl -fsSL "https://raw.githubusercontent.com/gravitee-io/gravitee-api-management/refs/heads/${APIM_OAS_BRANCH}/gravitee-apim-rest-api/gravitee-apim-rest-api-automation/gravitee-apim-rest-api-automation-rest/src/main/resources/open-api.yaml" -o automation-api-oas.yaml

PRE_TEST_DIR = "$(shell pwd)/examples/use-cases/application-simple"

.PHONY: local-test-setup
local-test-setup:
	@./tests/examples/setup-local-provider.sh
	@go build

.PHONY: pre-test
pre-test: local-test-setup
	@echo "Validating resource creation with user ${APIM_USERNAME}"
	@cd $(PRE_TEST_DIR) && rm -rf terraform.state terraform.state.backup .terraform && \
	terraform apply -auto-approve 2>&1 > /tmp/tf.log || \
	(echo "Can't do terraform apply with ${APIM_USERNAME}" && cat /tmp/tf.log && exit 1)

	@echo "Validating resource destruction with user ${APIM_USERNAME}"
	@cd $(PRE_TEST_DIR) && \
	terraform apply -auto-approve -destroy 2>&1 > /tmp/tf.log || \
	(echo "Can't do terraform destroy with ${APIM_USERNAME}" && cat /tmp/tf.log && exit 1)

.PHONY: acceptance-tests
acceptance-tests: ## Run acceptance tests
	@APIM_USERNAME=${APIM_USERNAME} APIM_PASSWORD="$${APIM_PASSWORD}" APIM_SERVER_URL=${APIM_SERVER_URL} TF_ACC=1 go test -count=1 -p 2 -v ./tests/acceptance


.PHONY: examples-tests
examples-tests: local-test-setup ## Run acceptance tests using examples
	@APIM_USERNAME=${APIM_USERNAME} APIM_PASSWORD="$${APIM_PASSWORD}" APIM_SERVER_URL=${APIM_SERVER_URL} TF_ACC=1 go test -count=1  -v ./tests/examples

.PHONY: unit-tests
unit-tests: ## Run unit tests
	@go test -count=1 ./internal/... ./tests/utils/...


.PHONY: doc-gen
doc-gen: ## Generate Terraform examples docs
	@docker run --rm -u $$(id -u) -v ./.docgen/config:/config -v ./:/plugin graviteeio/doc-gen

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

# gck creates the test cluster. Its registry contexts are read from the same module version, so a bump moves
# the binary and the APIM, AM and MongoDB definitions together. GCK names another binary when set (e.g. GCK=gck).
# v1.7.0 is the first whose APIM contexts set the jwtSecret the 4.15 chart requires and restore the
# user, api1 and application1 in-memory users it dropped.
GCK_VERSION ?= v1.7.0
GCK ?= go run github.com/gravitee-io-labs/gck@$(GCK_VERSION)
LICENSE_FILE ?= $(HOME)/opt/gravitee/license.key

.PHONY: start-cluster
start-cluster: ## Create the test kind cluster with gck: APIM, AM as DCR provider (APIM_UI=true: consoles)
	@cd hack/scripts && GCK="$(GCK)" GCK_VERSION=$(GCK_VERSION) LICENSE_FILE="$(abspath $(LICENSE_FILE))" npx zx start-cluster.mjs

.PHONY: stop-cluster
stop-cluster: ## Delete the test cluster, with the gck mirrors and preload registry
	@$(GCK) delete gravitee
