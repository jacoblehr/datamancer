.PHONY: dev build test lint go-build go-test ui-dev ui-build

# ── Dev ──────────────────────────────────────────────────────────────────────
dev:
	npm run dev

# ── Build ────────────────────────────────────────────────────────────────────
build: go-build
	npm run build

go-build:
	go build -o src-tauri/binaries/refinery-backend-$(shell go env GOOS)-$(shell go env GOARCH) ./src/backend

# ── Test ─────────────────────────────────────────────────────────────────────
test: go-test ui-test

go-test:
	go test ./...

ui-test:
	npm test

# ── Lint ─────────────────────────────────────────────────────────────────────
lint:
	npm run lint
	go vet ./...

# ── Install ──────────────────────────────────────────────────────────────────
install:
	npm install
	go mod download
