BINARY := infracost-parser-crossplane
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/haarchri/infracost-parser-crossplane/server.version=$(VERSION)

# Plugin dir for local development; export INFRACOST_CLI_PLUGIN_DIR=$(PLUGIN_DIR)
# when running infracost so it loads from here instead of the cache.
PLUGIN_DIR ?= $(HOME)/Library/Caches/infracost/plugins

.PHONY: build
build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

.PHONY: test
test:
	go test ./...

.PHONY: install
install: build
	mkdir -p $(PLUGIN_DIR)
	cp $(BINARY) $(PLUGIN_DIR)/

.PHONY: generate-mappings
generate-mappings:
	go run ./cmd/gen-mappings -provider aws

# Calibrates provider-internal type names against the official terraform
# parser plugin (must be installed, e.g. by a prior infracost run).
.PHONY: generate-typemap
generate-typemap:
	go run ./cmd/gen-typemap

.PHONY: e2e
e2e: install
	infracost plugin list
	cd e2e/fixtures && infracost breakdown --path . --log-level debug
