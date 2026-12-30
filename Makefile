BIN     := hc-deck
PKG     := ./cmd/hc-deck
PREFIX  ?= $(HOME)/.local
# The version comes from the first "## [x.y.z]" section of CHANGELOG.md.
# HASH: the make of macOS (3.81) takes a bare # inside $(shell) for a comment.
HASH    := \#
VERSION := $(shell sed -nE 's/^$(HASH)$(HASH) \[([0-9]+\.[0-9]+\.[0-9]+[^]]*)\].*/\1/p' CHANGELOG.md | head -n1)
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
	@if grep -rnE --include='*.go' --include='*.md' "$$(printf '\342\200\223|\342\200\224')" . ; then \
		echo 'em and en dashes are not allowed (pre-commit hook)'; exit 1; fi

install: build
	install -d $(PREFIX)/bin
	install -m755 $(BIN) $(PREFIX)/bin/$(BIN)
