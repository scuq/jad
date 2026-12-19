# jad build and check targets.
#
#   make            build ./jad with the client and the guest embedded
#   make install    install to ~/.local/bin (PREFIX=/usr/local for all users)
#   make test       Go checks. This is the command that "pmm done" runs.
#   make check      Go checks and client checks

GO      ?= go
# CGO=0 builds without the password login, as for macOS (ADR-015):
#   GOOS=darwin GOARCH=arm64 make build CGO=0
CGO     ?= 1
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)
LDFLAGS  = -s -w -X github.com/scuq/jad/internal/version.Version=$(VERSION)
GOBUILD  = $(GO) build -trimpath -ldflags '$(LDFLAGS)'
GUEST    = internal/guestbin/bin/jad-guest
DIST     = internal/web/dist

.PHONY: all build guest web install test integration check fmt-check clean

all: build

# jad links libpam through cgo for the password login (ADR-005).
build: web guest
	CGO_ENABLED=$(CGO) $(GOBUILD) -o jad ./cmd/jad

# The guest runs in the container, which has the architecture of the host,
# or on the host in a host repo. GOOS and GOARCH apply to it too.
guest:
	CGO_ENABLED=0 $(GOBUILD) -o $(GUEST) ./cmd/jad-guest

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

# The Go packages embed the client. Without a client build, a placeholder
# page lets the Go checks run.
$(DIST)/index.html:
	@mkdir -p $(DIST)
	@echo '<!doctype html><title>jad</title><p>Run "make web".</p>' > $@

install: build
	install -d $(PREFIX)/bin
	install -m 0755 jad $(PREFIX)/bin/jad

fmt-check:
	@out="$$(gofmt -l cmd internal)"; if [ -n "$$out" ]; then echo "gofmt needed on:"; echo "$$out"; exit 1; fi

test: guest $(DIST)/index.html fmt-check
	$(GO) vet ./...
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 $(GO) vet ./...
	$(GO) test ./...

# The threat-model suite starts real rootless containers from the image
# localhost/jad:latest. It takes about a minute.
integration: guest $(DIST)/index.html
	$(GO) vet -tags integration ./internal/itest/
	$(GO) test -tags integration -count=1 -v ./internal/itest/

check: test web/node_modules
	cd web && npm run check && npm test

clean:
	rm -rf jad $(DIST) internal/guestbin/bin
