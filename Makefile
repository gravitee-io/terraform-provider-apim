APIM_USERNAME ?= admin
APIM_PASSWORD ?= admin
APIM_API1_USERNAME ?= api1
APIM_API1_PASSWORD ?= api1
APIM_SERVER_URL ?= http://localhost:30083/automation
APIM_OAS_BRANCH=master
# Tag of gravitee-gamma-module-aim the AI Management fragment is taken from. Bumped by hand:
# APIM master may pin an older aim than the one this provider is generated against.
AIM_OAS_REF ?= 6.0.0
# Tag of gravitee-gamma-module-authz the AuthZ fragment is taken from. Bumped by hand, as
# AIM_OAS_REF.
AUTHZ_OAS_REF ?= 3.25.3

.PHONY: speakeasy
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
lint: lint-commits lint-overlays ## Run speakeasy lint accepting no error or warning
	@echo "Checking OAS"
	@speakeasy lint openapi --schema automation-api-oas.yaml --max-validation-errors 0 --max-validation-warnings 0 --non-interactive
	@speakeasy lint openapi --schema automation-api-aim-oas.yaml --max-validation-errors 0 --max-validation-warnings 0 --non-interactive
	@hack/scripts/lint-oas.sh automation-api-authz-oas.yaml
	@echo "Checking Terraform fmt"
	@terraform fmt -recursive -check || (echo "Error: Above terraform files are not properly formatted. Please run 'terraform fmt -recursive' to fix formatting issues" && exit 1)

.PHONY: lint-overlays
lint-overlays: ## Fail when an overlay action targets nothing
	@echo "Checking overlay targets"
	@hack/scripts/check-overlay-targets.sh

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

# Every OAS is read through the GitHub API with the gh token, so a source repository turning private keeps working.
GH_RAW := gh api -H "Accept: application/vnd.github.raw"

.PHONY: sync-oas
sync-oas: ## Copy the APIM Automation OAS from gravitee-api-management at APIM_OAS_BRANCH (needs an authenticated gh)
	$(GH_RAW) "repos/gravitee-io/gravitee-api-management/contents/gravitee-apim-rest-api/gravitee-apim-rest-api-automation/gravitee-apim-rest-api-automation-rest/src/main/resources/open-api.yaml?ref=${APIM_OAS_BRANCH}" > automation-api-oas.yaml

.PHONY: verify-oas
verify-oas: sync-oas ## Fail when the APIM Automation OAS differs from gravitee-api-management at APIM_OAS_BRANCH (runs in CircleCI)
	@git diff --exit-code -- automation-api-oas.yaml || (echo "automation-api-oas.yaml differs from gravitee-api-management at ${APIM_OAS_BRANCH}" && exit 1)

.PHONY: sync-aim-oas
sync-aim-oas: ## Copy the AI Management OAS fragment from gravitee-gamma-module-aim (private: needs an authenticated gh)
	$(GH_RAW) "repos/gravitee-io/gravitee-gamma-module-aim/contents/src/main/resources/openapi/openapi-automation.yaml?ref=${AIM_OAS_REF}" > automation-api-aim-oas.yaml

.PHONY: verify-aim-oas
verify-aim-oas: sync-aim-oas ## Fail when the AI Management OAS fragment differs from gravitee-gamma-module-aim at AIM_OAS_REF (runs in CircleCI)
	@git diff --exit-code -- automation-api-aim-oas.yaml || (echo "automation-api-aim-oas.yaml differs from gravitee-gamma-module-aim at ${AIM_OAS_REF}" && exit 1)

.PHONY: sync-authz-oas
sync-authz-oas: ## Copy the AuthZ OAS fragment from gravitee-gamma-module-authz (private: needs an authenticated gh)
	$(GH_RAW) "repos/gravitee-io/gravitee-gamma-module-authz/contents/src/main/resources/openapi/openapi-automation.yaml?ref=${AUTHZ_OAS_REF}" > automation-api-authz-oas.yaml

.PHONY: verify-authz-oas
verify-authz-oas: sync-authz-oas ## Fail when the AuthZ OAS fragment differs from gravitee-gamma-module-authz at AUTHZ_OAS_REF (runs in CircleCI)
	@git diff --exit-code -- automation-api-authz-oas.yaml || (echo "automation-api-authz-oas.yaml differs from gravitee-gamma-module-authz at ${AUTHZ_OAS_REF}" && exit 1)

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
start-cluster: ## Create the test kind cluster with gck: APIM, AM as DCR provider, MCP server (APIM_UI=true: consoles)
	@cd hack/scripts && GCK="$(GCK)" GCK_VERSION=$(GCK_VERSION) LICENSE_FILE="$(abspath $(LICENSE_FILE))" npx zx start-cluster.mjs

.PHONY: stop-cluster
stop-cluster: ## Delete the test cluster, with the gck mirrors and preload registry
	@$(GCK) delete gravitee
