.PHONY: hub web test check pack-linux pack-linux-arm64

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')

hub:
	go run ./cmd/hub

web:
	cd web/frontend && npm install && npm run build

test:
	go test ./...

check: web test

pack-linux:
	GOOS=linux GOARCH=amd64 VERSION=$(VERSION) ./scripts/pack_linux.sh

pack-linux-arm64:
	GOOS=linux GOARCH=arm64 VERSION=$(VERSION) ./scripts/pack_linux.sh
