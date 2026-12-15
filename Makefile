APITOOLS_VERSION := 0.1.0
APITOOLS_REPO ?= https://github.com/kumi-labs/kumi-tools.git
APITOOLS_CACHE := $(HOME)/.cache/kumi/tools/apitools-$(APITOOLS_VERSION)
APITOOLS_DIR ?= $(or $(wildcard ../tools/kumi-apitools),$(APITOOLS_CACHE)/kumi-apitools)

include $(APITOOLS_DIR)/mk/api.mk

$(APITOOLS_DIR)/mk/api.mk:
	git clone --quiet --depth 1 --branch kumi-apitools/v$(APITOOLS_VERSION) $(APITOOLS_REPO) $(APITOOLS_CACHE)

export GOWORK := off

.DEFAULT_GOAL := bundle
SOURCES_ROOT ?= $(if $(wildcard ../services),..,.sources)
STRICT ?=
EDGE_ROUTES := out/edge-routes.yaml

.PHONY: bundle bump lint test sources check check-bundle docs-generate docs-check docs-dev docs-mint $(EDGE_ROUTES)

sources:
	@test "$(SOURCES_ROOT)" != .sources || ./scripts/fetch-sources.sh $(SOURCES_ROOT)

bundle: $(APIDOCS) sources
	$(APIDOCS) bundle -manifest manifest.yaml -prefixes prefixes.yaml -root $(SOURCES_ROOT) -out . $(if $(STRICT),-strict)

bump: $(APIDOCS)
	@test -n "$(BLOCK)" -a -n "$(VERSION)" || { echo "usage: make bump BLOCK=<block> VERSION=X.Y.Z"; exit 2; }
	$(APIDOCS) bump -manifest manifest.yaml -block $(BLOCK) -version $(VERSION)

lint: $(APIDOCS) sources
	$(APIDOCS) bundle -manifest manifest.yaml -prefixes prefixes.yaml -root $(SOURCES_ROOT) -out out/lint $(if $(STRICT),-strict)
	test -z "$$(gofmt -l cmd)" || (gofmt -l cmd && exit 1)
	go vet ./...
	golangci-lint run ./...
	bash -n scripts/*.sh

test: $(APIDOCS) sources $(EDGE_ROUTES)
	./scripts/test-conflicts.sh $(APIDOCS) $(SOURCES_ROOT)
	go test -race -count=1 -cover ./...
	./scripts/test-docsite.sh $(EDGE_ROUTES)
	$(MAKE) check STRICT=1

$(EDGE_ROUTES): sources
	./scripts/edge-routes.sh $(SOURCES_ROOT) $@ $(STRICT)

docs-generate:
	go run ./cmd/docsgen generate

docs-check: $(EDGE_ROUTES)
	go run ./cmd/docsgen check -routes $(EDGE_ROUTES)

node_modules: package.json package-lock.json
	npm ci --no-audit --no-fund
	@touch $@

docs-dev: node_modules
	npm run dev

docs-mint: node_modules
	npm run validate
	npm run broken-links

check-bundle: bundle
	git diff --exit-code -- openapi errors || { echo "openapi/ or errors/ differ from the released contracts in manifest.yaml: run make bundle STRICT=1 and commit"; exit 1; }

check: check-bundle docs-check
