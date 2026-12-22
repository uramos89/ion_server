# ION Server — root Makefile (orchestrates build/lint/test per subsystem)
# Layout: code/ (source) and docs/ (docs + governance).
.PHONY: help validate deps-check proto lint build test race spike cluster rdma-test demo

help:
	@echo "Targets:"
	@echo "  validate    validates the governance artifacts (contract suite)"
	@echo "  deps-check  invariant INV-3 (static): code/dataplane does not import code/control-plane"
	@echo "  build       builds the Go code (control-plane + DSM simulation)"
	@echo "  test        runs the Go tests (DSM coherence, control-plane)"
	@echo "  race        runs the tests with the race detector (-race)"
	@echo "  lint        go vet + golangci-lint (if installed)"
	@echo "  spike       runs the in-memory DSM spike (Gate 0, simulation)"
	@echo "  cluster     runs the REAL distributed DSM (N nodes, TCP transport)"
	@echo "  rdma-test   DSM over RDMA verbs (lab: cgo+librdmacm+rxe; ION_RDMA_IP=<ip>)"
	@echo "  demo        starts 2 agents + backend and shows the aggregated view"
	@echo "  NOTE: kmod/qemu (real datapath) require kernel-build + lab (after Gate 0)."

# Governance (contract suite) — operational
validate:
	cd docs/pmo/validation && python3 run_validation.py

# Invariant INV-3 (STATIC dependency rule; canonical source: test_strategy.yaml,
# 13_Plan_de_Pruebas). INV-1 (RUNTIME independence: killing the control plane
# does not affect the guest) is an e2e test that stays PENDING after Gate 0; this target does NOT cover it.
deps-check:
	@! grep -rEn "control-plane" code/dataplane/ --include=*.go --include=*.c --include=*.h 2>/dev/null \
		&& echo "OK: code/dataplane/ does not depend on code/control-plane/" \
		|| (echo "INV-3 VIOLATION: code/dataplane/ importa code/control-plane/" && exit 1)

# Go code (what is buildable in this environment)
build:
	cd code && go vet ./... && go build ./...

test:
	cd code && go test ./...

# Race detector: the spike validates coherence UNDER concurrency (its raison d'être,
# so -race is mandatory in CI. Requires cgo (CGO_ENABLED=1 + a
# C compiler; it ships by default on Linux/CI).
race:
	cd code && CGO_ENABLED=1 go test -race ./...

spike:
	cd code && go run ./cmd/dsm-spike -nodes 4 -pages 64 -ops 20000 -locality 0.9

# REAL distributed DSM (TCP transport over loopback): coherence over a real network.
cluster:
	cd code && go run ./cmd/dsm-cluster -nodes 4 -ops 2000

# DSM over real RDMA verbs (FUTURE contract; ADR-009 made TCP/Ethernet the datapath
# primary). Lab only: requires
# cgo + librdmacm + an RDMA device (Soft-RoCE rxe or NIC). ION_RDMA_IP = IP of the
# device's netdev. The default build/CI does NOT use this tag.
rdma-test:
	cd code && CGO_ENABLED=1 ION_RDMA_IP=$(ION_RDMA_IP) go test -tags rdma -race -run RDMA ./dataplane/dsm/...

# End-to-end demo of the control plane (agents + backend) — does not require the lab
demo:
	@cd code && bash ../code/tools/demo.sh

proto:
	@echo "TODO: buf generate (code/control-plane/proto) -> gRPC Go/TS stubs (requires protoc; the JSON types already exist in proto/ion/v1/types.go)"

lint:
	cd code && go vet ./...
	@cd code && if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; \
		else echo "golangci-lint not installed; only go vet was run (install it for full linting)"; fi
	@echo "TODO (post Gate 0): eslint (console), checkpatch (dataplane/kmod)"
