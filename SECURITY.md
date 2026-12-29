# Security

## Reporting a vulnerability

Please report suspected vulnerabilities privately through
[GitHub security advisories](https://github.com/jacoblehr/datamancer/security/advisories/new) rather than a public issue.
Include the affected version or commit, steps to reproduce, and the impact you observed.

For what Datamancer stores and how to remove it, see [data, privacy and security](docs/data-privacy-security.md).

## Threat model

Datamancer is a local desktop app and CLI. The Go backend listens on the loopback interface only, and every request
must carry a per-launch bearer token, which the desktop shell adds when it forwards the UI's requests. Anyone who can call the backend already
runs as the same operating system user, so the backend does not try to restrict which of that user's files they can
open. It does protect the data it owns, and keeps untrusted input such as recipes, archives and dataset contents from
reaching places the user did not choose.

### Files and folders

**Paths the user chooses** are used as given. This covers files to import, export destinations, reports, backup
archives and restore directories, watched inbox folders and project folders. Datamancer still:

- refuses every export, publish, report and backup destination that is its database, the database's side files or
  anything else in the private data folder, judged by the file reached (symlinks, hard links, letter case);
- writes exports and reports to a temporary file, then renames it into place, so it never writes through an existing
  link; unattended exports never replace an existing file;
- keeps automation output in a fixed directory outside the watched inbox, with placeholders allowed only in the
  filename.

**Paths Datamancer manages** are confined:

- A workflow's recipe file is always a single `.recipe.yaml` file directly in its own project's `workflows/` folder.
  Requests can't set it. Every read, write and delete goes through a handle opened on that folder, and a
  symlinked folder or recipe file is refused.
- Backup restore accepts only the metadata database and top-level `datasets/*.parquet` entries, written through a
  handle on the destination directory. Snapshot paths recorded in a restored database must be relative and top-level.
- Dataset snapshot file names are hashes of their IDs, so a dataset ID never becomes part of a path.

### SQL

- Identifiers (column, table and view names) are always double-quoted with embedded quotes doubled. Values are
  passed as bound parameters, or as single-quoted literals with embedded quotes doubled where DuckDB requires a
  constant (file paths in `read_parquet`, and the expression parser). Cast and SQL types come from fixed lists.
- **SQL users write on purpose** runs in isolation:
  - *SQL steps* run in a separate, single-use DuckDB database containing only the step's input, with external access
    and extension loading disabled and the configuration locked before the query runs.
  - *Expressions* (derived columns, filters and compare fields) must parse as a single allowed expression in a locked
    parser database before they are compiled into a step.
  - *SQLite import queries* run on a read-only connection with an authorizer that allows only reads from the main
    database. Writes, temporary objects, `ATTACH`, `PRAGMA` and extension loading are refused by SQLite itself, and
    connection options in the source path are rejected.

Code-scanning alerts that match these intentional behaviors are dismissed with a reference to this document. A
finding that doesn't fit one of them is treated as a bug.
