BIN     := hc-deck
PKG     := ./cmd/hc-deck
PREFIX  ?= $(HOME)/.local
# The version comes from the first "## [x.y.z]" section of CHANGELOG.md.
VERSION := $(shell sed -nE 's/^## \[([0-9]+\.[0-9]+\.[0-9]+[^]]*)\].*/\1/p' CHANGELOG.md | head -n1)
COMMIT  := $(shell git rev-parse --short --verify -q HEAD || echo unknown)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

.PHONY: build test lint install

build:
	go build -ldflags '$(LDFLAGS)' -o $(BIN) $(PKG)

test:
	go vet ./...
	go test -race ./...

lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	@if grep -rnP --include='*.go' --include='*.md' '[\x{2013}\x{2014}]' . ; then \
		echo 'em and en dashes are not allowed (pre-commit hook)'; exit 1; fi

install: build
	install -Dm755 $(BIN) $(PREFIX)/bin/$(BIN)
