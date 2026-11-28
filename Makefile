VERSION ?= 0.1.0-beta.1
.PHONY: build test release dev clean
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/CrystalRockMarket/ember/internal/paths.Version=$(VERSION)" -o ember ./cmd/ember
test:
	go vet ./... && go test ./...
release:
	VERSION=$(VERSION) ./scripts/build-release.sh
# Run everything unprivileged under ./.dev (no systemd, no sandbox):
dev: build
	EMBER_ROOT=$(PWD)/.dev ./ember init --defaults
clean:
	rm -rf ember dist .dev
