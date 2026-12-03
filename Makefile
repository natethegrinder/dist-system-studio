SHELL := /bin/zsh
NVM_BIN := $(shell ls -d $(HOME)/.nvm/versions/node/*/bin 2>/dev/null | tail -n 1)
export PATH := $(NVM_BIN):/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$(PATH)

.PHONY: help setup dev daemon web test test-daemon test-curriculum test-web clean

help:
	@echo "DistSys Studio — Local Development Commands"
	@echo "  make setup   Install Go & Node dependencies across daemon, curriculum, and web"
	@echo "  make dev     Start Go Execution Daemon (:8080) and Next.js Player (:3000) concurrently"
	@echo "  make test    Run all Go -race tests (daemon + simnet + mini-labs) and Next.js typecheck/build"
	@echo "  make daemon  Start only the local Go Execution Daemon on localhost:8080"
	@echo "  make web     Start only the Next.js Course Player on localhost:3000"
	@echo "  make clean   Remove build artifacts and temporary test caches"

setup:
	cd daemon && go mod tidy
	cd curriculum && go mod tidy
	cd web && npm install

daemon:
	cd daemon && go run ./cmd/server --addr :8080 --curriculum ../curriculum --data-dir ./data --workspaces-dir ./workspaces

web:
	cd web && npm run dev

dev:
	@echo "Starting DistSys Studio (Daemon -> http://localhost:8080 | Web Player -> http://localhost:3000)..."
	@trap 'kill 0' INT TERM EXIT; \
	(cd daemon && go run ./cmd/server --addr :8080 --curriculum ../curriculum --data-dir ./data --workspaces-dir ./workspaces) & \
	(cd web && npm run dev) & \
	wait

test-daemon:
	cd daemon && go build ./... && go test -race -v ./...

test-curriculum:
	cd curriculum && go test -race -v ./pkg/... \
		./phase-01-foundations/minilabs/.../solution \
		./phase-02-consensus/minilabs/.../solution \
		./phase-03-sharding-tx/minilabs/.../solution \
		./phase-04-caching-consistency/minilabs/.../solution

test-web:
	cd web && npm run typecheck && npm run build

test: test-daemon test-curriculum test-web
	@echo "All DistSys Studio verification checks passed!"

clean:
	rm -rf web/.next daemon/bin
