#!/usr/bin/env bash
# Smoke-test the binaries from an installed or extracted .deb without using real user data.
set -euo pipefail

bin_dir=$(realpath "${1:-/usr/bin}")
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
work=$(mktemp -d)
cleanup_work() {
  # The document portal may still be unmounting its FUSE directory after
  # D-Bus exits. Never descend into that mount; give it time to disappear.
  for ((attempt = 0; attempt < 20; attempt++)); do
    if rm -rf --one-file-system -- "$work" 2>/dev/null; then
      return 0
    fi
    sleep 0.25
  done
  rm -rf --one-file-system -- "$work"
}
trap cleanup_work EXIT

"$bin_dir/datamancer-backend" run \
  --data-dir "$work/cli" \
  --recipe "$repo/examples/monthly-customers.recipe.yaml" \
  --input "$repo/examples/monthly-customers-next.csv" \
  --out "$work/clean.csv"
test "$(wc -l < "$work/clean.csv")" -gt 1

# A visible window plus a created database checks that the packaged shell can
# resolve and start its sidecar and complete the startup handshake.
mkdir -m 700 "$work/runtime"
if ! timeout 45s env -u WAYLAND_DISPLAY GDK_BACKEND=x11 GTK_USE_PORTAL=0 GIO_USE_VFS=local \
  XDG_CURRENT_DESKTOP=XFCE XDG_RUNTIME_DIR="$work/runtime" XDG_CONFIG_HOME="$work/config" \
  XDG_CACHE_HOME="$work/cache" XDG_DATA_HOME="$work/data" LIBGL_ALWAYS_SOFTWARE=1 \
  dbus-run-session -- xvfb-run -a -s '-screen 0 1600x1000x24' bash -eu -c '
  export DATAMANCER_DATA_DIR="$2/app"
  "$1/datamancer" >"$2/app.log" 2>&1 &
  app=$!
  cleanup() {
    kill "$app" 2>/dev/null || true
    wait "$app" 2>/dev/null || true
  }
  trap cleanup EXIT
  for ((attempt = 0; attempt < 80; attempt++)); do
    kill -0 "$app" 2>/dev/null || exit 1
    if [ -s "$DATAMANCER_DATA_DIR/datamancer.db" ] &&
      xwininfo -name Datamancer 2>/dev/null | grep -q "Map State: IsViewable"; then
      echo "Datamancer opened a visible window and initialized the packaged sidecar."
      exit 0
    fi
    sleep 0.25
  done
  exit 1
' smoke "$bin_dir" "$work" 2>"$work/display.log"; then
  echo 'Packaged application did not reach startup readiness.' >&2
  tail -20 "$work/display.log" >&2
  if [ -f "$work/app.log" ]; then tail -30 "$work/app.log" >&2; fi
  exit 1
fi
