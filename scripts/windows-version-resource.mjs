// The Go sidecar's Windows version resource. Every signed binary must carry the
// same product name and version as the app, so both come from tauri.conf.json.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const rcString = (value) => `"${value.replaceAll('"', '""')}\\0"`

function versionResource({ productName, version }) {
  const numbers = /^(\d+)\.(\d+)\.(\d+)/.exec(version)
  if (!numbers) throw new Error(`Unsupported version: ${version}`)
  const quad = [...numbers.slice(1), '0'].join(',')
  const strings = {
    CompanyName: 'Jake Lehr',
    FileDescription: `${productName} backend`,
    FileVersion: version,
    InternalName: 'datamancer-backend',
    LegalCopyright: 'Copyright (c) 2026 Jake Lehr. AGPL-3.0-only.',
    OriginalFilename: 'datamancer-backend.exe',
    ProductName: productName,
    ProductVersion: version,
  }
  return `1 VERSIONINFO
FILEVERSION ${quad}
PRODUCTVERSION ${quad}
FILEOS 0x40004
FILETYPE 0x1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904B0"
    BEGIN
${Object.entries(strings).map(([key, value]) => `      VALUE "${key}", ${rcString(value)}`).join('\n')}
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x409, 1200
  END
END
`
}

/** Compiles the resource into a .syso that `go build` links; returns a remover. */
export function writeVersionSyso(root, goArch) {
  const config = JSON.parse(readFileSync(join(root, 'src-tauri', 'tauri.conf.json'), 'utf8'))
  const syso = join(root, 'src', 'backend', `version_windows_${goArch}.syso`)
  const work = mkdtempSync(join(tmpdir(), 'datamancer-rc-'))
  try {
    const rc = join(work, 'version.rc')
    writeFileSync(rc, versionResource(config))
    // windres ships with the MinGW toolchain that CGO already needs.
    execFileSync(process.env.WINDRES ?? 'windres', ['-O', 'coff', '-i', rc, '-o', syso], { stdio: 'inherit' })
  } finally {
    rmSync(work, { recursive: true, force: true })
  }
  return () => rmSync(syso, { force: true })
}
