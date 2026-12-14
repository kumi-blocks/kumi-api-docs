APITOOLS_VERSION := 0.1.0
APITOOLS_REPO ?= https://github.com/kumi-labs/kumi-tools.git
APITOOLS_CACHE := $(HOME)/.cache/kumi/tools/apitools-$(APITOOLS_VERSION)
APITOOLS_DIR ?= $(or $(wildcard ../tools/kumi-apitools),$(APITOOLS_CACHE)/kumi-apitools)

include $(APITOOLS_DIR)/mk/api.mk

$(APITOOLS_DIR)/mk/api.mk:
	git clone --quiet --depth 1 --branch kumi-apitools/v$(APITOOLS_VERSION) $(APITOOLS_REPO) $(APITOOLS_CACHE)

.DEFAULT_GOAL := bundle
SOURCES_ROOT ?= $(if $(wildcard ../services),..,.sources)
STRICT ?=

.PHONY: bundle bump lint test sources

sources:
	@test "$(SOURCES_ROOT)" != .sources || ./scripts/fetch-sources.sh $(SOURCES_ROOT)

bundle: $(APIDOCS) sources
	$(APIDOCS) bundle -manifest manifest.yaml -prefixes prefixes.yaml -root $(SOURCES_ROOT) -out . $(if $(STRICT),-strict)

bump: $(APIDOCS)
	@test -n "$(BLOCK)" -a -n "$(VERSION)" || { echo "usage: make bump BLOCK=<block> VERSION=X.Y.Z"; exit 2; }
	$(APIDOCS) bump -manifest manifest.yaml -block $(BLOCK) -version $(VERSION)

lint: $(APIDOCS) sources
	$(APIDOCS) bundle -manifest manifest.yaml -prefixes prefixes.yaml -root $(SOURCES_ROOT) -out out/lint $(if $(STRICT),-strict)

test: $(APIDOCS) sources
	./scripts/test-conflicts.sh $(APIDOCS) $(SOURCES_ROOT)
