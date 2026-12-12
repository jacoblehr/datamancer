#!/usr/bin/env bash
# Runs the exporter integration tests against disposable MySQL and Postgres
# containers (compose.test.yaml), then removes them.
set -euo pipefail

cd "$(dirname "$0")/.."
compose=(docker compose -f compose.test.yaml)

cleanup() { "${compose[@]}" down -v >/dev/null 2>&1 || true; }
trap cleanup EXIT

"${compose[@]}" up -d --wait

export REFINERY_TEST_MYSQL_DSN='refinery:refinery@tcp(127.0.0.1:33306)/refinery_test'
export REFINERY_TEST_POSTGRES_DSN='postgres://refinery:refinery@127.0.0.1:35432/refinery_test?sslmode=disable'
go test -count=1 ./src/backend/exporter/ -run 'MySQL|Postgres' -v "$@"
