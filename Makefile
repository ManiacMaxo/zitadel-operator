# Image URL to use for building/pushing the manager image.
IMG ?= zitadel-operator:latest

# controller-gen is pinned as a `tool` dependency in go.mod (see `go get -tool`),
# so it is versioned with the module and run via `go tool`.
CONTROLLER_GEN ?= go tool controller-gen

# Use bash for recipes.
SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

##@ Development

.PHONY: manifests
manifests: ## Generate CRDs and RBAC manifests.
	$(CONTROLLER_GEN) rbac:roleName=manager-role crd paths="./..." \
		output:crd:artifacts:config=config/crd/bases \
		output:rbac:artifacts:config=config/rbac

.PHONY: generate
generate: ## Generate DeepCopy methods.
	$(CONTROLLER_GEN) object:headerFile="hack/boilerplate.go.txt" paths="./..."

.PHONY: fmt
fmt: ## Run go fmt.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet.
	go vet ./...

.PHONY: test
test: manifests generate fmt vet ## Run tests.
	go test ./... -coverprofile cover.out

##@ Build

.PHONY: build
build: manifests generate fmt vet ## Build the manager binary.
	go build -o bin/manager ./cmd

.PHONY: run
run: manifests generate fmt vet ## Run the controller locally against the current kubeconfig.
	go run ./cmd

.PHONY: docker-build
docker-build: ## Build the manager container image.
	docker build -t $(IMG) .

.PHONY: helm-sync
helm-sync: manifests ## Copy generated CRDs into the Helm chart.
	cp config/crd/bases/*.yaml charts/zitadel-operator/crds/

##@ Deployment

.PHONY: install
install: manifests ## Install CRDs into the current cluster.
	kubectl apply -f config/crd/bases

.PHONY: uninstall
uninstall: manifests ## Remove CRDs from the current cluster.
	kubectl delete --ignore-not-found -f config/crd/bases

.PHONY: deploy
deploy: manifests ## Deploy the operator (CRDs + RBAC + manager) to the cluster.
	kubectl apply -f config/crd/bases
	kubectl apply -f config/rbac
	kubectl apply -f config/manager

.PHONY: undeploy
undeploy: ## Remove the operator from the cluster.
	kubectl delete --ignore-not-found -f config/manager
	kubectl delete --ignore-not-found -f config/rbac
	kubectl delete --ignore-not-found -f config/crd/bases
