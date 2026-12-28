import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { writeVersionSyso } from './windows-version-resource.mjs'

// Build from source before starting/bundling Tauri. Do not accidentally run a
// checked-in sidecar from an earlier revision. Native host builds only: DuckDB
// uses CGO, so cross-compilation needs a separate toolchain/release setup.
const root = fileURLToPath(new URL('../', import.meta.url))
const rustInfo = execFileSync('rustc', ['-vV'], { encoding: 'utf8' })
const target = /^host: (\S+)$/m.exec(rustInfo)?.[1]
if (!target) throw new Error('Could not determine the Rust host target')

const goArch = { x86_64: 'amd64', aarch64: 'arm64', i686: '386', armv7: 'arm' }[target.split('-')[0]]
const goOS = ['windows', 'darwin', 'linux'].find((os) => target.includes(os)) ?? null
if (!goArch || !goOS) throw new Error(`Unsupported native sidecar target: ${target}`)

// An optional output directory lets build verification avoid replacing local
// binaries. Normal npm/Makefile commands always use Tauri's binaries directory.
const dir = process.argv[2] ? resolve(process.argv[2]) : join(root, 'src-tauri', 'binaries')
mkdirSync(dir, { recursive: true })
const binary = join(dir, `datamancer-backend-${target}${goOS === 'windows' ? '.exe' : ''}`)
console.log(`Building Go sidecar: ${binary}`)
const { version } = JSON.parse(readFileSync(join(root, 'src-tauri', 'tauri.conf.json'), 'utf8'))
const removeSyso = goOS === 'windows' ? writeVersionSyso(root, goArch) : null
try {
  execFileSync('go', ['build', '-ldflags', `-X main.version=${version}`, '-o', binary, './src/backend'], {
    cwd: root,
    env: { ...process.env, GOOS: goOS, GOARCH: goArch },
    stdio: 'inherit',
  })
} finally {
  removeSyso?.()
}

// The linker ignores -X for a symbol that does not exist, so ask the binary.
const reported = execFileSync(binary, ['--version'], { encoding: 'utf8' }).trim()
if (reported !== `datamancer-backend ${version}`) {
  throw new Error(`Sidecar reports "${reported}", expected version ${version} from tauri.conf.json`)
}
