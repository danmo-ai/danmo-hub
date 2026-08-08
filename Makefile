.PHONY: hub web test check

hub:
	go run ./cmd/hub

web:
	cd web/frontend && npm install && npm run build

test:
	go test ./...

check: web test
