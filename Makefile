# ION Server — Makefile raíz (orquesta build/lint/test por subsistema)
# Estructura: codigo/ (fuente) y documentacion/ (docs + gobierno).
.PHONY: help validate deps-check proto lint build test race spike cluster rdma-test demo

help:
	@echo "Targets:"
	@echo "  validate    valida los artefactos de gobierno (suite del contrato)"
	@echo "  deps-check  invariante INV-3 (estático): codigo/dataplane no importa codigo/control-plane"
	@echo "  build       compila el código Go (control-plane + simulación DSM)"
	@echo "  test        ejecuta las pruebas Go (coherencia DSM, control-plane)"
	@echo "  race        ejecuta las pruebas con el detector de carreras (-race)"
	@echo "  lint        go vet + golangci-lint (si está instalado)"
	@echo "  spike       ejecuta el spike de DSM en memoria (Gate 0, simulación)"
	@echo "  cluster     ejecuta la DSM distribuida REAL (N nodos, transporte TCP)"
	@echo "  rdma-test   DSM sobre RDMA verbs (lab: cgo+librdmacm+rxe; ION_RDMA_IP=<ip>)"
	@echo "  demo        levanta 2 agentes + backend y muestra la vista agregada"
	@echo "  NOTA: kmod/qemu (datapath real) requieren kernel-build + lab (post Gate 0)."

# Gobierno (suite del contrato) — operativo
validate:
	cd documentacion/pmo/validation && python3 run_validation.py

# Invariante INV-3 (regla de dependencia ESTÁTICA; fuente canónica: test_strategy.yaml,
# 13_Plan_de_Pruebas). El INV-1 (independencia en RUNTIME: matar el plano de control
# no afecta al huésped) es un e2e que queda PENDIENTE post-Gate-0; este target NO lo cubre.
deps-check:
	@! grep -rEn "control-plane" codigo/dataplane/ --include=*.go --include=*.c --include=*.h 2>/dev/null \
		&& echo "OK: codigo/dataplane/ no depende de codigo/control-plane/" \
		|| (echo "VIOLACION INV-3: codigo/dataplane/ importa codigo/control-plane/" && exit 1)

# Código Go (lo construible en este entorno)
build:
	cd codigo && go vet ./... && go build ./...

test:
	cd codigo && go test ./...

# Detector de carreras: el spike valida coherencia BAJO concurrencia (su razón de
# ser), así que -race es obligatorio en CI. Requiere cgo (CGO_ENABLED=1 + un
# compilador C; en Linux/CI viene por defecto).
race:
	cd codigo && CGO_ENABLED=1 go test -race ./...

spike:
	cd codigo && go run ./cmd/dsm-spike -nodes 4 -pages 64 -ops 20000 -locality 0.9

# DSM distribuida REAL (transporte TCP en loopback): coherencia bajo red real.
cluster:
	cd codigo && go run ./cmd/dsm-cluster -nodes 4 -ops 2000

# DSM sobre RDMA verbs real (contrato FUTURO; ADR-009 hizo TCP/Ethernet el datapath
# primario). Solo en el lab: requiere
# cgo + librdmacm + un dispositivo RDMA (Soft-RoCE rxe o NIC). ION_RDMA_IP = IP del
# netdev del dispositivo. El build por defecto/CI NO usa esta etiqueta.
rdma-test:
	cd codigo && CGO_ENABLED=1 ION_RDMA_IP=$(ION_RDMA_IP) go test -tags rdma -race -run RDMA ./dataplane/dsm/...

# Demo end-to-end del plano de control (agentes + backend) — no requiere lab
demo:
	@cd codigo && bash ../codigo/tools/demo.sh

proto:
	@echo "TODO: buf generate (codigo/control-plane/proto) -> stubs gRPC Go/TS (requiere protoc; los tipos JSON ya están en proto/ion/v1/types.go)"

lint:
	cd codigo && go vet ./...
	@cd codigo && if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; \
		else echo "golangci-lint no instalado; solo go vet ejecutado (instálalo para el lint completo)"; fi
	@echo "TODO (post Gate 0): eslint (console), checkpatch (dataplane/kmod)"
