#!/usr/bin/env bash
# Install Datamancer.app from a candidate .dmg and check that it starts, without
# using real user data. Run on a disposable machine: it writes to /Applications.
set -euo pipefail

dmg=$1
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
installed=/Applications/Datamancer.app
[[ ! -e $installed ]] || { echo "$installed already exists; use a clean machine." >&2; exit 1; }

work=$(mktemp -d)
app=''
mounted=''
cleanup() {
  if [[ -n $app ]]; then
    kill "$app" 2>/dev/null || true
    wait "$app" 2>/dev/null || true
  fi
  if [[ -n $mounted ]]; then hdiutil detach "$work/mount" >/dev/null || true; fi
  rm -rf -- "$installed"
}
trap cleanup EXIT

mkdir "$work/mount"
hdiutil attach -readonly -nobrowse -mountpoint "$work/mount" "$dmg" >/dev/null
mounted=yes
ditto "$work/mount/Datamancer.app" "$installed"
python3 "$repo/scripts/check_macos_bundle.py" "$installed"
cmp "$repo/LICENSE" "$installed/Contents/Resources/licenses/LICENSE"
cmp "$repo/THIRD-PARTY-NOTICES.md" "$installed/Contents/Resources/licenses/THIRD-PARTY-NOTICES.md"
bin_dir="$installed/Contents/MacOS"
executable=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$installed/Contents/Info.plist")

"$bin_dir/datamancer-backend" run \
  --data-dir "$work/cli" \
  --recipe "$repo/examples/monthly-customers.recipe.yaml" \
  --input "$repo/examples/monthly-customers-next.csv" \
  --out "$work/clean.csv"
test "$(wc -l < "$work/clean.csv")" -gt 1

# Lists the windows on screen by owner process, which needs no privacy permission.
cat > "$work/window.swift" <<'SWIFT'
import CoreGraphics
import Foundation

let pid = Int(CommandLine.arguments[1])!
let windows = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
let visible = windows.contains { ($0[kCGWindowOwnerPID as String] as? Int) == pid && ($0[kCGWindowLayer as String] as? Int) == 0 }
exit(visible ? 0 : 1)
SWIFT
swiftc -o "$work/window" "$work/window.swift"

DATAMANCER_DATA_DIR="$work/app" "$bin_dir/$executable" >"$work/app.log" 2>&1 &
app=$!
for ((attempt = 0; attempt < 120; attempt++)); do
  kill -0 "$app" 2>/dev/null || break
  if [[ -s $work/app/datamancer.db ]] && pgrep -P "$app" -f datamancer-backend >/dev/null && "$work/window" "$app"; then
    echo 'Datamancer opened a visible window and initialized the installed sidecar.'
    exit 0
  fi
  sleep 0.5
done
echo 'Installed application did not reach startup readiness.' >&2
tail -30 "$work/app.log" >&2
exit 1
