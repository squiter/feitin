.DEFAULT_GOAL := help

GO ?= go
NPM ?= npm
GIT ?= git

.PHONY: help dev dev-backend dev-web install-cli testflight check-harness check-ios-harness check-ios check-android check-raycast check-backend-fast check-backend check-web-fast check-web check-fast check-affected check clean

DEV_AUTH_SECRET ?= local-dev-secret-do-not-use-in-production-0001

help: ## Show available Feitin commands.
	@awk 'BEGIN {FS = ":.*##"; printf "Feitin commands:\n"} /^[a-zA-Z0-9_-]+:.*##/ {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Build web PWA and run the full Feitin monolith locally at http://localhost:8080.
	@cd web && $(NPM) run build
	@cd backend && \
		FEITIN_ADDR=:8080 \
		FEITIN_PUBLIC_URL=http://localhost:8080 \
		FEITIN_DB_PATH=../data/feitin-dev.db \
		FEITIN_WEB_DIR=../web/dist \
		FEITIN_AUTH_SECRET=$(DEV_AUTH_SECRET) \
		$(GO) run ./cmd/feitin

dev-backend: ## Run Go backend for Vite hot-reload development (http://localhost:5173).
	@cd backend && \
		FEITIN_ADDR=:8080 \
		FEITIN_PUBLIC_URL=http://localhost:5173 \
		FEITIN_DB_PATH=../data/feitin-dev.db \
		FEITIN_AUTH_SECRET=$(DEV_AUTH_SECRET) \
		$(GO) run ./cmd/feitin

dev-web: ## Run Vite dev server with hot-reload at http://localhost:5173 (proxies /api to :8080).
	@cd web && $(NPM) run dev

install-cli: ## Install feitin-cli (terminal CLI + stdio MCP server) into GOPATH/bin.
	@cd backend && $(GO) install ./cmd/feitin-cli

testflight: ## Auto-bump iOS build number, archive Release, and upload to TestFlight.
	@bash scripts/testflight.sh

check-harness: ## Verify harness docs, .gitignore hygiene, and Go layer boundaries.
	@bash scripts/check-harness.sh

check-ios-harness: ## Verify iOS harness invariants, layer boundaries, and privacy.
	@bash scripts/check-ios-harness.sh

check-ios: check-ios-harness ## Run iOS harness checks and FeitinCore Swift tests.
	@cd ios/FeitinCore && swift test

check-android: ## Run Android JVM tests and assemble the debug APK (JDK 17, Android SDK 35).
	@cd android && ./gradlew :app:testDebugUnitTest :app:assembleDebug

check-raycast: ## Run Raycast extension typecheck, unit tests, and bundle build.
	@if [ -f raycast/package.json ]; then \
		cd raycast && $(NPM) run typecheck && $(NPM) test && $(NPM) run build; \
	else \
		echo "SKIP: raycast/package.json not scaffolded yet"; \
	fi

check-backend-fast: ## Run fast Go checks (vet + pure logic unit tests).
	@if [ -f backend/go.mod ]; then \
		cd backend && $(GO) vet ./... && $(GO) test ./internal/logic/...; \
	else \
		echo "SKIP: backend/go.mod not scaffolded yet"; \
	fi

check-backend: ## Run full Go verification (vet + race tests across unit and SQLite integration).
	@if [ -f backend/go.mod ]; then \
		cd backend && $(GO) vet ./... && $(GO) test -race -count=1 ./...; \
	else \
		echo "SKIP: backend/go.mod not scaffolded yet"; \
	fi

check-web-fast: ## Run fast web checks (typecheck + unit tests).
	@if [ -f web/package.json ]; then \
		cd web && $(NPM) run typecheck && $(NPM) test; \
	else \
		echo "SKIP: web/package.json not scaffolded yet"; \
	fi

check-web: ## Run full web verification (lint + typecheck + unit tests + production build).
	@if [ -f web/package.json ]; then \
		cd web && $(NPM) run lint && $(NPM) run typecheck && $(NPM) test && $(NPM) run build; \
	else \
		echo "SKIP: web/package.json not scaffolded yet"; \
	fi

check-fast: check-harness check-backend-fast check-web-fast ## Run fast local iteration checks.

check-affected: check-harness ## Run checks for areas modified in the current working tree / branch.
	@changed="$$($(GIT) status --porcelain 2>/dev/null | awk '{print $$NF}'; $(GIT) diff --name-only origin/main...HEAD 2>/dev/null || true)"; \
	if echo "$$changed" | grep -q '^backend/'; then $(MAKE) check-backend || exit 1; fi; \
	if echo "$$changed" | grep -q '^web/'; then $(MAKE) check-web || exit 1; fi; \
	if echo "$$changed" | grep -q '^raycast/'; then $(MAKE) check-raycast || exit 1; fi; \
	if echo "$$changed" | grep -q '^android/'; then $(MAKE) check-android; fi

check: check-harness check-backend check-web ## Run the full non-publishing quality gate.

clean: ## Remove local build artifacts.
	rm -rf bin dist build coverage.out .artifacts web/dist raycast/dist
