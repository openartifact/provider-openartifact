# SPDX-FileCopyrightText: The OpenArtifact Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Provider build, test and package targets. Go tools (controller-gen, angryjet)
# are pinned by the tool directives of go.mod; golangci-lint and the Crossplane
# CLI are taken from PATH.

PROJECT_NAME := provider-openartifact
REGISTRY ?= ghcr.io/openartifact
IMAGE ?= $(REGISTRY)/$(PROJECT_NAME)
VERSION ?= $(shell git describe --tags --dirty --always 2>/dev/null || echo dev)
PLATFORMS ?= linux_amd64 linux_arm64

OUTPUT_DIR := _output
BIN_DIR := $(OUTPUT_DIR)/bin
GO_MODULE := github.com/openartifact/provider-openartifact
GO_LDFLAGS := -s -w -X $(GO_MODULE)/internal/version.Version=$(VERSION)

CONTAINER_TOOL ?= $(shell command -v podman 2>/dev/null || command -v docker 2>/dev/null)
CROSSPLANE ?= crossplane

.DEFAULT_GOAL := build

.PHONY: help
help: ## Show this help.
	@grep -E '^[a-zA-Z_.-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

.PHONY: generate
generate: ## Regenerate deepcopy methods, managed resource methodsets and CRDs.
	go generate -tags generate ./apis/...

.PHONY: check-diff
check-diff: generate ## Fail when generated files are stale.
	@git diff --exit-code -- apis package/crds || { echo 'generated files are stale: run make generate and commit'; exit 1; }
	@test -z "$$(git ls-files --others --exclude-standard -- apis package/crds)" || { echo 'untracked generated files: run make generate and commit'; exit 1; }

.PHONY: build
build: ## Build the provider binary for every platform in PLATFORMS.
	@for p in $(PLATFORMS); do \
		os=$${p%_*}; arch=$${p#*_}; \
		echo "building $$os/$$arch"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags '$(GO_LDFLAGS)' \
			-o $(BIN_DIR)/$$p/provider ./cmd/provider || exit 1; \
	done

.PHONY: test
test: ## Run the unit tests.
	go test ./...

.PHONY: lint
lint: ## Run golangci-lint.
	golangci-lint run ./...

.PHONY: reviewable
reviewable: generate lint test ## Everything a pull request has to pass.

.PHONY: image
image: build ## Build the runtime image for the host platform.
	$(CONTAINER_TOOL) build --build-arg TARGETOS=linux --build-arg TARGETARCH=$(shell go env GOARCH) \
		-t $(IMAGE):$(VERSION) -f cluster/images/$(PROJECT_NAME)/Dockerfile .

# The runtime image is embedded into the package as a tarball, so no daemon
# or registry is needed to build it.
.PHONY: xpkg
xpkg: image ## Build the Crossplane package (provider-openartifact-<version>.xpkg).
	mkdir -p $(OUTPUT_DIR)/xpkg
	rm -f $(OUTPUT_DIR)/xpkg/runtime.tar
	$(CONTAINER_TOOL) save $(IMAGE):$(VERSION) -o $(OUTPUT_DIR)/xpkg/runtime.tar
	$(CROSSPLANE) xpkg build --package-root=package --examples-root=examples \
		--embed-runtime-image-tarball=$(OUTPUT_DIR)/xpkg/runtime.tar \
		-o $(OUTPUT_DIR)/xpkg/$(PROJECT_NAME)-$(VERSION).xpkg

# End-to-end test on a kind cluster: needs kind, kubectl, helm, crossplane, curl,
# openssl and podman or docker (hack/e2e.sh). KEEP=1 leaves the cluster running.
E2E_VERSION ?= e2e

.PHONY: e2e
e2e: ## Run the end-to-end test on a kind cluster against a real OpenArtifact server.
	$(MAKE) xpkg VERSION=$(E2E_VERSION) PLATFORMS=linux_$(shell go env GOARCH)
	XPKG=$(OUTPUT_DIR)/xpkg/$(PROJECT_NAME)-$(E2E_VERSION).xpkg RUNTIME_IMAGE=$(IMAGE):$(E2E_VERSION) \
		CONTAINER_TOOL=$(CONTAINER_TOOL) E2E_KEEP=$(KEEP) hack/e2e.sh

.PHONY: e2e-clean
e2e-clean: ## Remove the kind cluster of the end-to-end test.
	CONTAINER_TOOL=$(CONTAINER_TOOL) hack/e2e.sh down

.PHONY: run
run: ## Run the provider out of cluster against the current kubeconfig context.
	go run ./cmd/provider --debug

.PHONY: clean
clean: ## Remove build output.
	rm -rf $(OUTPUT_DIR)
