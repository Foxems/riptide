BINARY  := riptide
PKG     := ./cmd/riptide
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null || git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

TARGETS := linux/amd64   linux/arm64 \
           windows/amd64 windows/arm64 \
           darwin/amd64  darwin/arm64

.PHONY: all build install test test-race vet fmt check clean dist

all: build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

install:
	go install -ldflags "$(LDFLAGS)" $(PKG)

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

check: vet test

clean:
	rm -f $(BINARY) $(BINARY).exe
	rm -rf $(DIST)

dist: clean
	@mkdir -p $(DIST)
	@for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		bin=$(BINARY); [ "$$os" = "windows" ] && bin=$(BINARY).exe; \
		out=$(DIST)/$(BINARY)-$$os-$$arch; \
		echo ">> building $$os/$$arch ($(VERSION))"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o "$$out/$$bin" $(PKG) || exit 1; \
		cp LICENSE README.md "$$out/" 2>/dev/null || true; \
		if [ "$$os" = "windows" ]; then \
			(cd $(DIST) && zip -rq $(BINARY)-$$os-$$arch.zip $(BINARY)-$$os-$$arch); \
		else \
			tar -C $(DIST) -czf $(DIST)/$(BINARY)-$$os-$$arch.tar.gz $(BINARY)-$$os-$$arch; \
		fi; \
		rm -rf "$$out"; \
	done
	@(cd $(DIST) && (sha256sum * 2>/dev/null || shasum -a 256 *) > checksums.txt)
	@echo ">> dist ready in $(DIST)/ (with checksums.txt)"
