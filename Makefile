# aditor build and check targets.
#
#   make            build ./aditor with the client and the guest embedded
#   make install    install to ~/.local/bin (PREFIX=/usr/local for all users)
#   make test       Go checks. This is the command that "pmm done" runs.
#   make check      Go checks and client checks

GO      ?= go
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)
LDFLAGS  = -s -w -X github.com/scuq/aditor/internal/version.Version=$(VERSION)
GOBUILD  = $(GO) build -trimpath -ldflags '$(LDFLAGS)'
GUEST    = internal/guestbin/bin/aditor-guest
DIST     = internal/web/dist

.PHONY: all build guest web install test integration check fmt-check clean

all: build

# aditor links libpam through cgo for the password login (ADR-005).
build: web guest
	CGO_ENABLED=1 $(GOBUILD) -o aditor ./cmd/aditor

# The guest runs in the container, which has the architecture of the host.
guest:
	CGO_ENABLED=0 $(GOBUILD) -o $(GUEST) ./cmd/aditor-guest

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

# The Go packages embed the client. Without a client build, a placeholder
# page lets the Go checks run.
$(DIST)/index.html:
	@mkdir -p $(DIST)
	@echo '<!doctype html><title>aditor</title><p>Run "make web".</p>' > $@

install: build
	install -d $(PREFIX)/bin
	install -m 0755 aditor $(PREFIX)/bin/aditor

fmt-check:
	@out="$$(gofmt -l cmd internal)"; if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

test: guest $(DIST)/index.html fmt-check
	$(GO) vet ./...
	$(GO) test ./...

# The threat-model suite starts real rootless containers from the image
# localhost/aditor:latest. It takes about a minute.
integration: guest $(DIST)/index.html
	$(GO) vet -tags integration ./internal/itest/
	$(GO) test -tags integration -count=1 -v ./internal/itest/

check: test web/node_modules
	cd web && npm run check && npm test

clean:
	rm -rf aditor $(DIST) internal/guestbin/bin
