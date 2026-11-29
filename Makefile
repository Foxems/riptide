BINARY  := riptide
PKG     := ./cmd/riptide
ifeq ($(origin VERSION),undefined)
VERSION := $(shell git describe --tags --exact-match 2>/dev/null || git describe --tags --always --dirty 2>/dev/null || echo dev)
else
# Command-line values are data, not recursive make or recipe source.
override VERSION := $(value VERSION)
endif
export VERSION
validate_version = case "$$VERSION" in ''|*[!a-zA-Z0-9._+-]*) echo "Invalid VERSION" >&2; exit 1;; esac
LDFLAGS := -s -w -X main.version=$$VERSION
DIST    := dist

TARGETS := linux/amd64   linux/arm64 \
           windows/amd64 windows/arm64 \
           darwin/amd64  darwin/arm64

.PHONY: all build install test test-race vet fmt check clean dist

all: build

build:
	@$(validate_version); go build -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

install:
	@$(validate_version); go install -ldflags "$(LDFLAGS)" $(PKG)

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

dist:
	@$(validate_version); mkdir $(DIST) || { echo "dist requires a fresh output directory" >&2; exit 1; }
	@set -eu; set --; for t in $(TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		bin=$(BINARY); [ "$$os" = "windows" ] && bin=$(BINARY).exe; \
		out=$(DIST)/$(BINARY)-$$os-$$arch; \
		echo ">> building $$os/$$arch ($$VERSION)"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" -o "$$out/$$bin" $(PKG) || exit 1; \
		cp LICENSE README.md "$$out/"; \
		if [ "$$os" = "windows" ]; then \
			(cd $(DIST) && zip -rq $(BINARY)-$$os-$$arch.zip $(BINARY)-$$os-$$arch); \
			set -- "$$@" "$(BINARY)-$$os-$$arch.zip"; \
		else \
			tar -C $(DIST) -czf $(DIST)/$(BINARY)-$$os-$$arch.tar.gz $(BINARY)-$$os-$$arch; \
			set -- "$$@" "$(BINARY)-$$os-$$arch.tar.gz"; \
		fi; \
		rm -rf "$$out"; \
	done; cd $(DIST); test "$$#" -eq 6; \
	if command -v sha256sum >/dev/null; then sha256sum "$$@"; else shasum -a 256 "$$@"; fi > checksums.txt
	@echo ">> dist ready in $(DIST)/ (with checksums.txt)"
