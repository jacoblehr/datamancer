Licence texts for the prebuilt DuckDB v1.1.3 library that `go-duckdb` v1.8.5 links statically. The wrapper's `deps/LICENSE.txt` has the older 2018–2023 copyright range; `duckdb-MIT.txt` is the [MIT text from the linked DuckDB tag](https://github.com/duckdb/duckdb/blob/v1.1.3/LICENSE) (`19864453f7d0`, copyright 2018–2024).

The bundled components' notices come from the same tag or, when that tree carries only a link or a copyright line, from the upstream it names. In particular, the concurrentqueue licence excludes `lightweightsemaphore.h`, so `lightweightsemaphore-Zlib.txt` carries the [separate Zlib notice](https://github.com/duckdb/duckdb/blob/v1.1.3/third_party/concurrentqueue/lightweightsemaphore.h#L39-L60) for the semaphore used by DuckDB's task scheduler.

`manifest.json` drives `scripts/third-party-notices.mjs`, which checks entries with symbol markers against the archives. Review the manifest and texts together when `go-duckdb` changes; the script fails until the manifest matches the linked version.

DuckDB does not carry the following Apache `NOTICE` files. These copies supply the upstream attribution for the vendored code:

| File | Upstream source |
| --- | --- |
| `adbc-NOTICE.txt` | [Apache Arrow ADBC 0.7.0](https://github.com/apache/arrow-adbc/blob/apache-arrow-adbc-0.7.0/NOTICE.txt), the version DuckDB [imported](https://github.com/duckdb/duckdb/commit/2710e619e27a7321bf7ef8fe1a5394b49ff37242) |
| `nanoarrow-NOTICE.txt` | [Apache Arrow nanoarrow 0.1.0](https://github.com/apache/arrow-nanoarrow/blob/apache-arrow-nanoarrow-0.1.0/NOTICE.txt), byte-identical in 0.2.0; DuckDB's copy has no version marker |
| `parquet-NOTICE.txt` | [Apache Parquet Format 2.7.0](https://github.com/apache/parquet-format/blob/apache-parquet-format-2.7.0/NOTICE), byte-identical in 2.6.0 and 2.8.0; DuckDB's generated files have no Parquet release marker |
| `thrift-NOTICE.txt` | [Apache Thrift 0.11.0](https://github.com/apache/thrift/blob/0.11.0/NOTICE), the version identified by DuckDB's generated Parquet bindings |

`apache-2.0.txt` is the [Apache licence text](https://www.apache.org/licenses/LICENSE-2.0.txt) referred to by the vendored nanoarrow and ADBC source headers. The open decisions about two CC BY-SA snippets are recorded in [the DuckDB snippet notes](../../docs/LICENSING.md#distribution-hold-duckdb-snippets).
