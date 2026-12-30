Licence texts for the third-party code inside the prebuilt DuckDB v1.1.3 library that `go-duckdb` v1.8.5 links
statically. The module ships only DuckDB's own licence, so these are copied from the DuckDB v1.1.3 source tree (commit
`19864453f7d0`) and, where that tree carries only a link or a copyright line, from the upstream it names.
`manifest.json` drives `scripts/third-party-notices.mjs`, which checks each entry against the archives. Update both
when `go-duckdb` changes; the script fails until you do.
