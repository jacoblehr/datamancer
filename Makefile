.PHONY: notices vuln dev build test lint go-build go-test ui-test test-db bench-large install test-properties test-fuzz test-mutation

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

test-properties:
	go test -count=1 ./src/backend/binding
	go test -count=1 -run '^(TestGeneratedTransformParity|TestGeneratedJoinUnionAggregateMatchReferenceModels|TestSQLExpressionsThatAreRefused|TestSQLExpressionsCannotEscapeTheirPosition|TestSQLExpressionsAreBounded)$$' ./src/backend/duckdb
	npm test --workspace=src/ui -- src/views/grid/model.property.test.ts src/views/grid/filters.property.test.ts

test-fuzz:
	bash scripts/test-discovery.sh fuzz

test-mutation:
	bash scripts/test-discovery.sh mutation

# Exporter tests against disposable MySQL and Postgres containers.
test-db:
	bash scripts/test-db.sh

# Headless run over a generated ~1.3 GB CSV (20M rows); logs the engine budget
# and timings. Override the size with REFINERY_BENCH_ROWS.
bench-large:
	mkdir -p target/bench
	TMPDIR=$(CURDIR)/target/bench REFINERY_BENCH_ROWS=$${REFINERY_BENCH_ROWS:-20000000} \
		go test -count=1 -timeout 2h ./src/backend/server -run LargeDataEnvelope -v

# ── Lint ─────────────────────────────────────────────────────────────────────
notices:
	node scripts/third-party-notices.mjs

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
	npm audit --omit=dev --audit-level=high

lint:
	npm run lint
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...

# ── Install ──────────────────────────────────────────────────────────────────
install:
	npm install
	go mod download
