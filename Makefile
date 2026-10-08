# Winchy Makefile — run with GNU make (Git Bash / MSYS2 / WSL on Windows).
# Primary GUI build hides the console window (-H=windowsgui); CLI output
# still works via inherited handles. Use build-console for a
# console-subsystem binary (shows a window, handy for CLI debugging).

BINARY       := winchy.exe
GO           := go
LDFLAGS_GUI  := -H=windowsgui

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@echo "Usage: make <target>"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "} {printf "  %-13s %s\n", $$1, $$2}'

.PHONY: build
build: ## Build GUI-subsystem exe (no console window)
	$(GO) build -ldflags "$(LDFLAGS_GUI)" -o $(BINARY) .

.PHONY: build-console
build-console: ## Build console-subsystem exe (for CLI debugging)
	$(GO) build -o $(BINARY) .

.PHONY: run
run: build ## Build and launch the tray app
	./$(BINARY)

.PHONY: status
status: build ## Show service states
	./$(BINARY) status

.PHONY: sites
sites: build ## List configured sites
	./$(BINARY) sites

.PHONY: vhosts
vhosts: build ## Regenerate apache/nginx configs
	./$(BINARY) vhosts

.PHONY: test
test: ## Run tests
	$(GO) test ./...

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: fmt
fmt: ## Format sources
	$(GO) fmt ./...

.PHONY: tidy
tidy: ## Tidy go.mod/go.sum
	$(GO) mod tidy

.PHONY: check
check: vet test ## Vet + test

.PHONY: clean
clean: ## Remove build output
	$(GO) clean
	rm -f $(BINARY)
