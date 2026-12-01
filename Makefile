.DEFAULT_GOAL := start

GO_BIN      := backend/bin/illuminate
HUD_BIN     := mac/illuminate-hud
PLUGIN_SRC  := .agents/plugins/illuminate
PLUGIN_DEST := $(HOME)/.gemini/config/plugins/illuminate
SKILLS_SRC  := .agents/skills
SKILLS_DEST := $(HOME)/.gemini/config/skills
SKILL_NAMES := pray godspeed fin
GO_SRCS     := $(shell find backend -name '*.go' -not -name '*_test.go')
PREFIX      ?= $(HOME)/.local
ADDR        ?= 127.0.0.1:17171

.PHONY: start serve build test s1 bloat install uninstall clean help

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  make %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

$(GO_BIN): $(GO_SRCS) backend/go.mod
	@mkdir -p backend/bin
	go -C backend build -o bin/illuminate ./cmd/illuminate

$(HUD_BIN): mac/main.swift
	swiftc -O -framework Cocoa -framework WebKit mac/main.swift -o $(HUD_BIN)

build: $(GO_BIN) $(HUD_BIN) ## Build Go daemon and native macOS WKWebView HUD

start: build ## Build (if stale) and launch the native macOS HUD
	ILLUMINATE_ADDR=$(ADDR) ./$(HUD_BIN)

serve: $(GO_BIN) ## Build Go daemon (if stale) and run headless on http://$(ADDR)
	./$(GO_BIN) serve --addr $(ADDR)

test: ## Run go vet, go test, and UI JS syntax checks
	go -C backend vet ./...
	go -C backend test ./...
	@if command -v node >/dev/null 2>&1; then \
		for f in ui/js/*.js; do node --check "$$f" || exit 1; done; \
		echo "ui/js syntax: ok"; \
	fi

s1: ## Start local Clef-Flash System-1 server (llama serve on :8080)
	@if curl -sf http://127.0.0.1:8080/health >/dev/null 2>&1; then \
		echo "Clef-Flash already running on http://127.0.0.1:8080"; \
		exit 0; \
	fi; \
	LLAMA_BIN="$${ILLUMINATE_LLAMA_BIN:-$$(command -v llama || ls /opt/homebrew/bin/llama /usr/local/bin/llama 2>/dev/null | head -n 1)}"; \
	if [ -z "$$LLAMA_BIN" ]; then \
		echo "llama binary not found (install llama.cpp or set ILLUMINATE_LLAMA_BIN)" >&2; \
		exit 1; \
	fi; \
	MODEL="$${ILLUMINATE_S1_MODEL:-$$(find "$$HOME/.cache/huggingface/hub/models--ggml-org--Clef-Flash-GGUF/snapshots" -name 'Clef-Flash-Q4_K_M.gguf' 2>/dev/null | head -n 1)}"; \
	if [ -z "$$MODEL" ]; then \
		echo "Clef-Flash GGUF not found in HF cache (set ILLUMINATE_S1_MODEL=/path/to/model.gguf)" >&2; \
		exit 1; \
	fi; \
	echo "Starting Clef-Flash: $$LLAMA_BIN serve -m $$MODEL"; \
	exec "$$LLAMA_BIN" serve -m "$$MODEL" --no-mmproj --host 127.0.0.1 --port 8080 -b 8192 -ub 8192 --sleep-idle-seconds 60

bloat: ## Print LOC and % share per subsystem
	./scripts/bloat.sh

install: build ## Install illuminate binaries (~/.local/bin), top-level skills (/pray, /godspeed, /fin), and agy /fin hook plugin
	@mkdir -p "$(PREFIX)/bin" "$(dir $(PLUGIN_DEST))" "$(SKILLS_DEST)"
	ln -sf "$(CURDIR)/$(GO_BIN)" "$(PREFIX)/bin/illuminate"
	ln -sf "$(CURDIR)/$(HUD_BIN)" "$(PREFIX)/bin/illuminate-hud"
	rm -rf "$(PLUGIN_DEST)"
	ln -s "$(CURDIR)/$(PLUGIN_SRC)" "$(PLUGIN_DEST)"
	@for s in $(SKILL_NAMES); do \
		rm -rf "$(SKILLS_DEST)/$$s"; \
		ln -s "$(CURDIR)/$(SKILLS_SRC)/$$s" "$(SKILLS_DEST)/$$s"; \
	done
	@echo "Installed binaries to $(PREFIX)/bin/illuminate{,-hud}"
	@echo "Installed top-level skills (/pray, /godspeed, /fin) to $(SKILLS_DEST)"
	@echo "Installed agy hook plugin (Stop/PreToolUse/PreInvocation) to $(PLUGIN_DEST)"

uninstall: ## Remove installed illuminate binaries, skills, and agy plugin symlinks
	rm -f "$(PREFIX)/bin/illuminate" "$(PREFIX)/bin/illuminate-hud"
	rm -rf "$(PLUGIN_DEST)"
	@for s in $(SKILL_NAMES); do rm -rf "$(SKILLS_DEST)/$$s"; done
	@echo "Removed illuminate binaries, skills, and agy plugin"

clean: ## Remove compiled binaries
	rm -rf backend/bin $(HUD_BIN)
