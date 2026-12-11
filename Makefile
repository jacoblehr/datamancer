.PHONY: dev build test lint go-build go-test ui-test install

# ── Dev ──────────────────────────────────────────────────────────────────────
dev:
	npm run dev

# ── Build ────────────────────────────────────────────────────────────────────
build:
	npm run build

go-build:
	node scripts/build-sidecar.mjs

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
