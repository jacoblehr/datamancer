# Data, privacy and security

This describes Datamancer 0.1.1 and later, from its source code. File modes were checked on Linux only.
To report a vulnerability, and for the threat model, see [SECURITY.md](../SECURITY.md).

## Where processing happens

Datamancer processes your data on your machine. It has no accounts, telemetry or update check, and the Go backend
makes no HTTP requests of its own.

DuckDB's extension autoinstall and autoload are off everywhere the backend opens DuckDB, and there is no setting to
turn them on, so DuckDB does not fetch or load an extension on its own. An operation that needs an extension that is
not built in fails instead.

That is **not** a promise that nothing uses the network. The network behaviour of the system webview (WebView2 on
Windows, WebKit on macOS and Linux) has not been examined, and no network trace has been run.

The desktop app talks to its backend over plain HTTP on `127.0.0.1`, on a random port, with a random token made for
each launch. `datamancer-backend serve` prints that token and port on standard output for the desktop shell to read,
so running it yourself shows them in your terminal.

## Credentials

Datamancer stores no credentials. It has no connectors to network databases (the only database source and target is
a SQLite file) and no accounts to sign in to. The launch token is not saved by Datamancer.

## No encryption at rest

Datamancer does not encrypt anything it writes. The metadata database, data snapshots, backups, exports, reports and
recipes are all readable by anyone who can read the files. Use full-disk encryption if the data needs protecting.

## What is stored

| Location | Contents |
|---|---|
| `~/.datamancer`, or `DATAMANCER_DATA_DIR` | Desktop app and `automate`: the metadata database `datamancer.db` (with `-wal` and `-shm` files), data snapshots in `datasets/`, temporary files in `tmp/`, a lock file |
| `~/.datamancer-cli`, or `--data-dir` | The same, for `datamancer-backend run` |
| `~/Datamancer`, `DATAMANCER_PROJECTS_DIR`, or folders you chose | Project folders: recipes (`workflows/`) and your data files (`datasets/`) |
| Paths you chose | Exports, reports, lineage files, backups, SQLite export targets, automation inbox and output folders |
| The webview's profile folder | Interface preferences and the web engine's caches |
| Standard error, kept wherever your terminal, scheduler or service manager puts it | Logs: paths, workflow and file names, and error messages, which **can contain cell values**. Datamancer writes no log file of its own |

The database holds data values as well as settings, for example the sample and most frequent values shown in
profiles. Treat it as being as sensitive as the data you imported.

Run reports (`--report`) contain cell values. Error messages can quote cell values too, so they can appear in logs,
in the stored run history, in run reports and in lineage files. Check any of these before sharing them. Deleting something in the app does not securely
erase it, from the database or from disk.

## File permissions (Linux, macOS)

- `datamancer.db` and its `-wal` and `-shm` files are readable and writable by their owner only (`0600`). Group and
  other access is removed from an existing database the next time it is opened, if you own the file.
- A data directory that Datamancer creates is owner-only (`0700`). An existing directory keeps its permissions.
- Project folders, exports and reports are not restricted in this way; check your umask and the folders you choose.

Windows permissions have not been examined.

## Removing your data

Uninstalling the app does not by itself remove your data. To remove it:

1. Quit the app, and stop any `automate` process and scheduled `run` jobs (see
   [stopping](guides/headless.md#logs-stopping-and-the-lock-file)).
2. Look through your project folders and note where you saved exports, reports, lineage files, backups and
   automation output. Backups contain your data.
3. Delete `~/.datamancer`, `~/.datamancer-cli`, and any directory you used with `DATAMANCER_DATA_DIR` or
   `--data-dir`. Datamancer does not record the custom ones for you.
4. Delete the files and folders from step 2 that you no longer want, including `~/Datamancer`. Project folders may
   hold your own files or a git repository, so check before deleting.
5. Delete the webview profile folder. On Linux it is `~/.local/share/app.datamancer.workbench`. The macOS and
   Windows locations have not been verified; look for folders named `app.datamancer.workbench`.
6. If a run was interrupted, check the system temporary directory for folders and files whose names start with
   `datamancer-`.

7. An export, report or backup that was interrupted (the process was killed or crashed, or the machine lost power)
   can leave a hidden file or folder containing data next to the destination you chose: `.datamancer-export-*`,
   `.datamancer-report-*` or the folder `.datamancer-backup-*`, which holds a copy of the database. Show hidden files
   in each place you saved to, including automation output folders, and delete them.

Ordinary deletion is not secure erasure.
