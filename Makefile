BINARY := bin/turn
PKG := ./cmd/turn
BUILD_VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
ifeq ($(BUILD_VERSION),)
BUILD_VERSION := 1.0.0
endif
LDFLAGS := -s -w -X activator/internal/updater.CurrentVersion=$(BUILD_VERSION)

.PHONY: help build test test-race lint check hooks release

help:
	@echo "Turn development targets:"
	@echo "  make build                   Build $(BINARY) (version: $(BUILD_VERSION))"
	@echo "  make lint                    Verify gofmt, go vet, go mod verify, and bash -n turn.sh"
	@echo "  make test                    Run unit test suite"
	@echo "  make test-race               Run unit test suite with Go race detector"
	@echo "  make check                   Run lint + test-race + build"
	@echo "  make hooks                   Enable repository .githooks/ via git core.hooksPath"
	@echo "  make release VERSION=vX.Y.Z  Verify clean main, tag, and push release"

build:
	@mkdir -p bin
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) $(PKG)

lint:
	@test -z "$$(gofmt -l .)" || (echo "Unformatted files:" && gofmt -l . && exit 1)
	go mod verify
	go vet ./...
	bash -n turn.sh

test:
	go test -v ./...

test-race:
	go test -race -v ./...

check: lint test-race build

hooks:
	git config core.hooksPath .githooks
	@chmod +x .githooks/pre-commit .githooks/pre-push
	@echo "✔ Enabled git hooks from .githooks/"

release:
	@if [ -z "$(VERSION)" ]; then \
		echo "Usage: make release VERSION=vX.Y.Z"; exit 1; \
	fi
	@TAG="$(if $(filter v%,$(VERSION)),$(VERSION),v$(VERSION))"; \
	if ! echo "$$TAG" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$$'; then \
		echo "✖ Invalid SemVer tag: $$TAG (expected vX.Y.Z)"; exit 1; \
	fi; \
	if [ "$$(git rev-parse --abbrev-ref HEAD)" != "main" ]; then \
		echo "✖ Switch to 'main' branch before releasing."; exit 1; \
	fi; \
	if [ -n "$$(git status --porcelain)" ]; then \
		echo "✖ Working tree is dirty. Commit or stash changes first."; exit 1; \
	fi; \
	git fetch origin main --quiet; \
	if [ "$$(git rev-parse HEAD)" != "$$(git rev-parse origin/main)" ]; then \
		echo "✖ Local main is not in sync with origin/main. Pull/push first."; exit 1; \
	fi; \
	$(MAKE) lint test-race; \
	git tag -a "$$TAG" -m "Release $$TAG"; \
	git push origin "$$TAG"; \
	echo "✔ Tagged and pushed $$TAG — GitHub Actions Release workflow triggered."
