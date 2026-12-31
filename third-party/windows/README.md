# Windows static runtime notices

On Windows, go-duckdb's CGO flags link DuckDB, libstdc++ and the MinGW-w64 runtime statically into the Go sidecar. The manifest includes the notices for GCC's runtime (including libgcc and libstdc++), MinGW-w64's CRT and winpthreads. Tauri installs the generated file that contains these texts under `licenses/`.

The files are copied from `ucrt64/share/licenses/` in the [MSYS2 UCRT64 package archive](https://repo.msys2.org/mingw/ucrt64/): `gcc-libs` 15.2.0-14 for `COPYING3` and `COPYING.RUNTIME`, and `crt` and `winpthreads` 14.0.0.r861.g1ab7bf398-1 for their runtime notices. The desktop workflow compares the manifest's listed texts with the copies actually installed on the Windows builder, so a runner upgrade cannot change a listed notice silently. The CRT's `COPYING.MinGW-w64.txt` specifically says its separate runtime notice is the one meant for binaries built with MinGW-w64 (the sidecar does not enable MinGW profiling).

When the toolchain changes, review which libraries are linked and refresh the manifest and texts. The upstream sources are [GCC 15.2.0](https://gcc.gnu.org/pub/gcc/releases/gcc-15.2.0/) and [mingw-w64](https://github.com/mingw-w64/mingw-w64/tree/1ab7bf398); MSYS2 publishes its GCC and MinGW-w64 packaging and patches in [MINGW-packages](https://github.com/msys2/MINGW-packages).
