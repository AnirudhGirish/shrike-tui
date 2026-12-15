BINARY  := shrike
PKG     := github.com/AnirudhGirish/shrike-tui
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(PKG)/internal/cli.Version=$(VERSION)

.PHONY: build install test race vet lint fmt cross release clean

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY) ./cmd/shrike

install:
	go install -ldflags '$(LDFLAGS)' ./cmd/shrike

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

lint: vet
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	@command -v staticcheck >/dev/null && staticcheck ./... || echo "staticcheck not installed (go install honnef.co/go/tools/cmd/staticcheck@latest)"

# Cross-compile release binaries. The serial port enumerator uses cgo
# (IOKit) on macOS, so darwin targets must be built on a Mac.
cross:
	mkdir -p dist
	GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-linux-amd64       ./cmd/shrike
	GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-linux-arm64       ./cmd/shrike
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-windows-amd64.exe ./cmd/shrike
	@if [ "$$(go env GOOS)" = darwin ]; then \
		GOOS=darwin GOARCH=arm64 go build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-darwin-arm64 ./cmd/shrike; \
		GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 CC="clang -arch x86_64" go build -ldflags '$(LDFLAGS)' -o dist/$(BINARY)-darwin-amd64 ./cmd/shrike; \
	fi

# Release artifacts as published on GitHub (install.sh downloads these).
release: cross
	cd dist && (command -v sha256sum >/dev/null && sha256sum shrike-* || shasum -a 256 shrike-*) > checksums.txt
	@cat dist/checksums.txt

clean:
	rm -rf $(BINARY) dist
