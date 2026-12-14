<!-- generated-by: gsd-doc-writer -->
# Configuration reference

Refinery is configured through command-line flags, environment variables, and a per-data-directory assistant settings file. There is no repository-level `.env` file or general-purpose application config file.

## Environment variables

### Runtime settings

| Variable | Required | Default | Description |
|---|---|---|---|
| `REFINERY_DATA_DIR` | Optional | `~/.refinery` | Data directory for the desktop backend, `automate`, and restore operations. The directory contains the runtime-generated metadata database (refinery.db), dataset snapshots, temporary engine files, and the assistant settings file. These are created under the active data directory, not expected at repository checkout paths. |
| `REFINERY_DUCKDB_MEMORY` | Optional | Host-derived | DuckDB memory budget. Accepts a positive byte size such as `512MB` or `4GiB`. |
| `REFINERY_DUCKDB_THREADS` | Optional | Half the available CPUs, clamped to 2–8 | DuckDB thread budget. Must be a positive integer. |
| `REFINERY_DUCKDB_SPILL` | Optional | Host-derived | Maximum DuckDB temporary spill size. Accepts a positive byte size such as `2GB`. |

The DuckDB defaults are calculated from the host: one quarter of physical memory, half the CPUs, and half the free space under the spill directory. The implementation clamps memory to 256 MiB–8 GiB, threads to 2–8, and spill space to 1–64 GiB. These are cooperative limits, not operating-system limits. Invalid overrides are reported and ignored by the host-budget loader.

The headless `refinery-backend run` command uses a separate data directory. Its `--data-dir DIR` flag takes precedence; when omitted, it defaults to `~/.refinery-cli`. This is separate from the desktop directory and is not controlled by `REFINERY_DATA_DIR`.

### Assistant key variables

Refinery does not define a fixed API-key environment variable. In assistant settings, `keyEnv` may name an environment variable chosen by the user. The variable's value is read only when an API provider is created; the value is not written to the runtime-generated assistant settings file (assist.json under the active data directory), returned by the settings API, included in backups, or logged.

Use the operating-system keychain when available. The keychain service is `refinery-assist`, with the provider kind (`openai` or `anthropic`) as the account name. Supported platforms are macOS Keychain, Windows Credential Manager, and Secret Service implementations such as GNOME Keyring on Linux. If no keychain is available, configure `keyEnv` instead.

### Test and development controls

These variables affect tests, benchmarks, or development tooling rather than normal application operation:

| Variable | Used by | Description |
|---|---|---|
| `REFINERY_TEST_SEED` | Go and UI property tests | Reproducible property-test seed. |
| `REFINERY_PROPERTY_RUNS` | Go and UI property tests | Number of generated property-test cases. |
| `REFINERY_PROPERTY_PATH` | UI property tests | Optional fast-check path for replaying a failing case. |
| `REFINERY_BENCH_ROWS` | Large-data and expression-cost tests | Number of generated benchmark rows. |
| `REFINERY_UPDATE_GOLDEN` | Profiler golden test | Enables deliberate golden-file regeneration. |
| `REFINERY_TEST_WRITER_PROCESS` | Writer-lock test subprocesses | Internal test-process marker. |
| `REFINERY_TEST_MYSQL_DSN` | MySQL integration tests | Enables the MySQL test connection when set. |
| `REFINERY_TEST_POSTGRES_DSN` | PostgreSQL integration tests | Enables the PostgreSQL test connection when set. |
| `E2E_BACKEND_LOGS` | UI end-to-end fixtures | Prints backend stderr during browser tests when set. |
| `E2E_TRACE` | UI end-to-end fixtures | Prints request tracing during browser tests when set. |
| `UPDATE_SCREENSHOTS` | UI screenshot test | Enables screenshot regeneration when set. |
| `TAURI_ENV_DEBUG` | Vite configuration | Disables minification and enables source maps for the Tauri debug build. |
| `CI` | Playwright configuration | Selects CI reporting and disables reuse of existing servers. |

## Configuration files

### Assistant settings file (runtime-generated under the active data directory)

The assistant settings file, named assist.json, is stored in the active data directory; it is not a repository checkout file. It is written atomically with owner-only permissions (`0600`) and never contains an API key.

A minimal local OpenAI-compatible configuration is:

```json
{
  "kind": "openai",
  "model": "local-model",
  "baseUrl": "http://localhost:11434/v1",
  "localOnly": true
}
```

Supported fields are:

| Field | Applies to | Description |
|---|---|---|
| `kind` | All | Empty string disables the assistant; otherwise `openai`, `anthropic`, or `cli`. |
| `model` | API providers; optional for CLI | Model identifier. It is required for `openai` and `anthropic`. |
| `baseUrl` | API providers | HTTP(S) provider address without embedded credentials. Defaults to the provider's built-in address when omitted. |
| `keyEnv` | API providers | Name of the environment variable containing the API key when a keychain entry is not used. This must be a variable name, not a value. |
| `command` | `cli` | Must be `claude` or `codex`. |
| `localOnly` | OpenAI-compatible provider | Refuses any provider that is not a loopback address on this machine. It cannot be used with Anthropic or CLI providers. |

For a hosted OpenAI-compatible provider, configure a model and either a keychain entry or a named key variable:

```json
{
  "kind": "openai",
  "model": "MODEL_NAME",
  "keyEnv": "OPENAI_API_KEY"
}
```

For the Anthropic API:

```json
{
  "kind": "anthropic",
  "model": "MODEL_NAME",
  "keyEnv": "ANTHROPIC_API_KEY"
}
```

The built-in API defaults are `https://api.openai.com/v1` for OpenAI-compatible settings and `https://api.anthropic.com` for Anthropic settings. <!-- VERIFY: confirm provider endpoint defaults against the provider documentation before production use -->

For a subscription CLI:

```json
{
  "kind": "cli",
  "command": "claude"
}
```

Only the allow-listed `claude` and `codex` commands are accepted. `claude` runs with tools disabled and no session persistence. `codex` runs in a read-only sandbox in a temporary directory, but its isolation is weaker because the CLI has no switch to remove its shell tool.

## Required and optional settings

- With no `kind`, the assistant is disabled and Refinery behaves without a provider.
- API providers require a non-empty `model` and a valid HTTP(S) `baseUrl` if one is supplied.
- Non-local API providers require a key from the OS keychain or the environment variable named by `keyEnv`.
- Local OpenAI-compatible loopback servers do not require a key.
- CLI providers require `command` to be exactly `claude` or `codex`; `model` is optional.
- `localOnly` requires an OpenAI-compatible loopback URL. It rejects cloud URLs, Anthropic, and CLI providers.
- URLs containing embedded user information or unsupported schemes are rejected.

Assistant requests are opt-in. Before a refinement request, the UI displays the exact payload. The payload contains the schema/profile, issue information, catalog, and draft recipe, but no cell values; the server binds the submitted request to the displayed prompt hash. Provider replies are validated before any step can be offered for acceptance.

## Defaults and storage locations

| Setting | Default | Source |
|---|---|---|
| Desktop/automation data directory | `~/.refinery` | `src/backend/main.go` |
| Headless CLI data directory | `~/.refinery-cli` | `src/backend/main.go` `run` command |
| Assistant settings filename (runtime-generated under the active data directory) | assist.json | `src/backend/assist/settings.go` |
| Metadata database filename (runtime-generated under the active data directory; also used as the backup archive member name) | refinery.db | `src/backend/backup/backup.go` |
| Assistant API request timeout | 240 seconds | `src/backend/assist/provider.go` |
| Maximum provider reply size | 1 MiB | `src/backend/assist/provider.go` |

The desktop sidecar uses an OS-assigned loopback port and a per-launch bearer token. The port and token are passed from the backend to the Tauri shell at startup; they are not persistent configuration values.

Backups contain a consistent copy of the runtime metadata database (the archive member is named refinery.db) and published dataset snapshots. The assistant settings file and keychain entries are outside the backup archive, so restore does not recreate provider credentials or assistant configuration.

## Per-environment overrides

- **Desktop development:** `npm run dev` starts the Tauri shell and its Vite development server. Tauri uses `http://localhost:5173` for the UI in development; this is build configuration, not a user setting.
- **Production desktop use:** leave `REFINERY_DATA_DIR` unset to use `~/.refinery`, or set it before starting the backend to select another data directory. Keep the directory private and do not run two writers against it simultaneously.
- **Headless or scheduled use:** pass `--data-dir` explicitly to `refinery-backend run` when isolation from the default `~/.refinery-cli` is needed. The desktop data directory and CLI data directory should not be shared by concurrently running processes.
- **Local model use:** set an OpenAI-compatible `baseUrl` to a loopback address and enable `localOnly`. This prevents the assistant from accepting a non-loopback provider configuration.
- **Hosted provider use:** select a provider, set its model, and provide a keychain entry or a user-selected `keyEnv`. Do not place key material in the runtime-generated assistant settings file (assist.json under the active data directory), recipe files, backups, or shell history.
- **Testing:** set the test variables only for the relevant command. Database integration tests require disposable services configured through `compose.test.yaml` and a DSN variable; normal tests do not require provider credentials or network access.

See [Getting Started](../guides/getting-started.md) for setup and [Development](../guides/development.md) for development commands.
