#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

results="$PWD/.testing-results"
mkdir -p "$results"

echo "Commit: $(git rev-parse HEAD); seed: ${REFINERY_TEST_SEED:-131}"
go version
node --version

case "${1:-}" in
  fuzz)
    budget=${REFINERY_FUZZ_TIME:-500000x}
    status=0
    go test -count=1 -v -run '^TestBindingProperties$' ./src/backend/binding \
      2>&1 | tee "$results/binding-property.log" || status=1
    run_fuzz() {
      local package=$1 target=$2
      go test -count=1 -parallel=2 -timeout=5m -run '^$' -fuzz "^${target}$" \
        -fuzztime "$budget" "./src/backend/$package" 2>&1 | tee "$results/$target.log"
    }
    run_fuzz binding FuzzBindingProperties || status=1
    run_fuzz dsl FuzzParseValidateEval || status=1
    run_fuzz dsl FuzzComparisonOracle || status=1
    REFINERY_PROPERTY_RUNS=${REFINERY_PROPERTY_RUNS:-300} \
      go test -count=1 -run '^(TestGeneratedTransformParity|TestGeneratedJoinUnionAggregateMatchReferenceModels)$' ./src/backend/duckdb \
      2>&1 | tee "$results/transform-parity.log" || status=1
    REFINERY_PROPERTY_RUNS=${REFINERY_PROPERTY_RUNS:-3000} \
      npm test --workspace=src/ui -- src/views/grid/model.property.test.ts src/views/grid/filters.property.test.ts \
      2>&1 | tee "$results/grid-property.log" || status=1
    exit "$status"
    ;;
  mutation)
    # Gremlins v0.8.0 uses overlays instead of editing Go source in place.
    # Its build may select a newer Go toolchain; the binary runs our tests
    # with the project's Go from PATH.
    version=v0.8.0
    bin="$results/tools/$version"
    gremlins="$bin/gremlins"
    case "$(go env GOOS)" in windows) gremlins+=.exe ;; esac
    if [[ ! -x "$gremlins" ]]; then
      GOBIN="$bin" go install "github.com/go-gremlins/gremlins/cmd/gremlins@$version"
    fi
    rm -f "$results/mutation-go.json" "$results/mutation-go-dsl.json" "$results/mutation-ui.json"
    status=0
    "$gremlins" unleash ./src/backend/binding --workers 2 --test-cpu 1 \
      --timeout-min 5s --timeout-max 25s --output "$results/mutation-go.json" \
      --fail-on errored,timed-out 2>&1 | tee "$results/mutation-go.log" || status=1
    "$gremlins" unleash ./src/backend/dsl --workers 2 --test-cpu 1 \
      --timeout-min 5s --timeout-max 25s --output "$results/mutation-go-dsl.json" \
      --fail-on errored,timed-out 2>&1 | tee "$results/mutation-go-dsl.log" || status=1
    npm exec --workspace=src/ui --no -- stryker run \
      2>&1 | tee "$results/mutation-ui.log" || status=1
    exit "$status"
    ;;
  *)
    printf 'usage: %s {fuzz|mutation}\n' "$0" >&2
    exit 64
    ;;
esac
