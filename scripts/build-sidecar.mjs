import { execFileSync } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

// Build from source before starting/bundling Tauri. Do not accidentally run a
// checked-in sidecar from an earlier revision. Native host builds only: DuckDB
// uses CGO, so cross-compilation needs a separate toolchain/release setup.
const root = fileURLToPath(new URL('../', import.meta.url))
const rustInfo = execFileSync('rustc', ['-vV'], { encoding: 'utf8' })
const target = /^host: (\S+)$/m.exec(rustInfo)?.[1]
if (!target) throw new Error('Could not determine the Rust host target')

const goArch = { x86_64: 'amd64', aarch64: 'arm64', i686: '386', armv7: 'arm' }[target.split('-')[0]]
const goOS = target.includes('windows') ? 'windows'
  : target.includes('darwin') ? 'darwin'
  : target.includes('linux') ? 'linux' : null
if (!goArch || !goOS) throw new Error(`Unsupported native sidecar target: ${target}`)

// An optional output directory lets build verification avoid replacing local
// binaries. Normal npm/Makefile commands always use Tauri's binaries directory.
const dir = process.argv[2] ? resolve(process.argv[2]) : join(root, 'src-tauri', 'binaries')
mkdirSync(dir, { recursive: true })
const binary = join(dir, `datamancer-backend-${target}${goOS === 'windows' ? '.exe' : ''}`)
console.log(`Building Go sidecar: ${binary}`)
execFileSync('go', ['build', '-o', binary, './src/backend'], {
  cwd: root,
  env: { ...process.env, GOOS: goOS, GOARCH: goArch },
  stdio: 'inherit',
})
