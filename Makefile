.PHONY: help build clean install setup

BINARY_NAME := kubelab
BUILD_DIR := .bin
GO := go
GOFLAGS := -v
INSTALL_PATH := $(GOPATH)/bin

ifeq ($(INSTALL_PATH),/bin)
	INSTALL_PATH := $(HOME)/go/bin
endif

help: ## Show available targets
	@echo "kubelab - Virtual cluster management tool"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2}'

build: ## Build the Go application
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	$(GO) build $(GOFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) .
	@echo "Build complete: $(BUILD_DIR)/$(BINARY_NAME)"

clean: ## Clean up local build artifacts
	@echo "Cleaning up..."
	rm -rf $(BUILD_DIR)
	rm -f kubeconfig.yaml
	$(GO) clean
	@echo "Clean complete"

install: build ## Install the Go application to GOPATH/bin
	@echo "Installing $(BINARY_NAME) to $(INSTALL_PATH)..."
	@mkdir -p $(INSTALL_PATH)
	cp $(BUILD_DIR)/$(BINARY_NAME) $(INSTALL_PATH)/
	@echo "Install complete: $(INSTALL_PATH)/$(BINARY_NAME)"

setup: ## Check and install prerequisites (kind, vcluster)
	@echo "Checking prerequisites..."
	@which kind > /dev/null || (echo "Installing kind..." && brew install kind)
	@which vcluster > /dev/null || (echo "Installing vcluster..." && brew install vcluster)
	@which kubectl > /dev/null || (echo "Installing kubectl..." && brew install kubectl)
	@echo "All prerequisites installed ✓"
