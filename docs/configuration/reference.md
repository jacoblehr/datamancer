<!-- generated-by: gsd-doc-writer -->
# Configuration reference

Datamancer is configured through command-line flags and environment variables. There is no repository-level `.env` file or application config file.

## Environment variables

### Runtime settings

| Variable | Required | Default | Description |
|---|---|---|---|
| `DATAMANCER_DATA_DIR` | Optional | `~/.datamancer` | Data directory for the desktop backend, `automate`, and restore operations. The directory contains the runtime-generated metadata database (datamancer.db), dataset snapshots and temporary engine files. These are created under the active data directory, not expected at repository checkout paths. |
| `DATAMANCER_DUCKDB_MEMORY` | Optional | Host-derived | DuckDB memory budget. Accepts a positive byte size such as `512MB` or `4GiB`. |
| `DATAMANCER_DUCKDB_THREADS` | Optional | Half the available CPUs, clamped to 2–8 | DuckDB thread budget. Must be a positive integer. |
| `DATAMANCER_DUCKDB_SPILL` | Optional | Host-derived | Maximum DuckDB temporary spill size. Accepts a positive byte size such as `2GB`. |
| `DATAMANCER_PROJECTS_DIR` | Optional | `~/Datamancer` | Where new projects get their folder when none is chosen, and where samples are installed. Each project folder holds `workflows/` and `datasets/`. |

The DuckDB defaults are calculated from the host: one quarter of physical memory, half the CPUs, and half the free space under the spill directory. The implementation clamps memory to 256 MiB–8 GiB, threads to 2–8, and spill space to 1–64 GiB. These are cooperative limits, not operating-system limits. Invalid overrides are reported and ignored by the host-budget loader.

The headless `datamancer-backend run` command uses a separate data directory. Its `--data-dir DIR` flag takes precedence; when omitted, it defaults to `~/.datamancer-cli`. This is separate from the desktop directory and is not controlled by `DATAMANCER_DATA_DIR`.

### Test and development controls

These variables affect tests, benchmarks, or development tooling rather than normal application operation:

| Variable | Used by | Description |
|---|---|---|
| `DATAMANCER_TEST_SEED` | Go and UI property tests | Reproducible property-test seed. |
| `DATAMANCER_PROPERTY_RUNS` | Go and UI property tests | Number of generated property-test cases. |
| `DATAMANCER_PROPERTY_PATH` | UI property tests | Optional fast-check path for replaying a failing case. |
| `DATAMANCER_BENCH_ROWS` | Large-data and expression-cost tests | Number of generated benchmark rows. |
| `DATAMANCER_UPDATE_GOLDEN` | Profiler golden test | Enables deliberate golden-file regeneration. |
| `DATAMANCER_TEST_WRITER_PROCESS` | Writer-lock test subprocesses | Internal test-process marker. |
| `E2E_BACKEND_LOGS` | UI end-to-end fixtures | Prints backend stderr during browser tests when set. |
| `E2E_TRACE` | UI end-to-end fixtures | Prints request tracing during browser tests when set. |
| `UPDATE_SCREENSHOTS` | UI screenshot test | Enables screenshot regeneration when set. |
| `TAURI_ENV_DEBUG` | Vite configuration | Disables minification and enables source maps for the Tauri debug build. |
| `CI` | Playwright configuration | Selects CI reporting and disables reuse of existing servers. |
| `E2E_REUSE_SERVERS` | Playwright configuration | Set to `1` to opt in to reusing a server already on port 5173 or 4173. Off by default: each run starts its own server and fails if the port is occupied. |
| `E2E_DEV_PORT` | Playwright configuration | Rejected when set. The dev server port is fixed at 5173, because the backend trusts WebSocket origins only on that port. |
| `E2E_PREVIEW_PORT` | Playwright configuration | Rejected when set. The preview port is fixed at 4173 for the same reason. |

## Defaults and storage locations

| Setting | Default | Source |
|---|---|---|
| Desktop/automation data directory | `~/.datamancer` | `src/backend/main.go` |
| Headless CLI data directory | `~/.datamancer-cli` | `src/backend/main.go` `run` command |
| Metadata database filename (runtime-generated under the active data directory; also used as the backup archive member name) | datamancer.db | `src/backend/backup/backup.go` |

The desktop sidecar uses an OS-assigned loopback port and a per-launch bearer token. The port and token are passed from the backend to the Tauri shell at startup; they are not persistent configuration values.

Backups contain a consistent copy of the runtime metadata database (the archive member is named datamancer.db) and published dataset snapshots.

## Per-environment overrides

- **Desktop development:** `npm run dev` starts the Tauri shell and its Vite development server. Tauri uses `http://localhost:5173` for the UI in development; this is build configuration, not a user setting.
- **Production desktop use:** leave `DATAMANCER_DATA_DIR` unset to use `~/.datamancer`, or set it before starting the backend to select another data directory. Keep the directory private and do not run two writers against it simultaneously.
- **Headless or scheduled use:** pass `--data-dir` explicitly to `datamancer-backend run` when isolation from the default `~/.datamancer-cli` is needed. The desktop data directory and CLI data directory should not be shared by concurrently running processes.
- **Testing:** set the test variables only for the relevant command. Normal tests need no credentials or network access.

See [Getting Started](../guides/getting-started.md) for setup and [Development](../guides/development.md) for development commands.
