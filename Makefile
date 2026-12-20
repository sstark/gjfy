PKGROOT=github.com/sstark/gjfy
VERSION_VAR=cmd.Version
VERSION=$(shell git describe --match="v*")
BIN_NAME=gjfy

# command that creates the tag, overridable for testing
GIT_TAG=git tag -s

.PHONY: all build build-debug clean test test-verbose test-coverage tag

all: build

build:
	go build -ldflags "-s -w -X $(PKGROOT)/$(VERSION_VAR)=$(VERSION)" -o $(BIN_NAME)

build-debug:
	go build -ldflags "-X $(PKGROOT)/$(VERSION_VAR)=$(VERSION)-debug" -o $(BIN_NAME)

clean:
	go clean

test:
	go test -race ./...

test-verbose:
	go test -v ./...

test-coverage:
	go test -cover ./...

# Create a signed release tag, e.g. "make tag V=2.0" creates tag v2.0.
# The binary takes its version from the tag via git describe.
tag: test
	@test -n "$(V)" || { echo 'usage: make tag V=<version>, e.g. V=2.0 or V=2.0-beta2'; exit 1; }
	@echo "$(V)" | grep -Eq '^[0-9]+\.[0-9]+(\.[0-9]+)?(-[0-9A-Za-z.]+)?$$' || \
		{ echo 'V must look like 2.0, 2.0.1 or 2.0-beta2, without the v prefix'; exit 1; }
	@git diff --quiet HEAD || { echo 'the working tree has uncommitted changes'; exit 1; }
	@! git rev-parse -q --verify "refs/tags/v$(V)" >/dev/null || { echo 'tag v$(V) exists already'; exit 1; }
	$(GIT_TAG) "v$(V)" -m "tag gjfy v$(V)"
	@echo "created tag v$(V) on $$(git rev-parse --abbrev-ref HEAD) at $$(git rev-parse --short HEAD), push it with: git push origin v$(V)"
