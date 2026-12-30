// Generates THIRD-PARTY-NOTICES.md: every component that ships in a release,
// with its licence, and each distinct licence text once (copyright lines are
// part of the text, so identical text means identical notice).
//
// Shipped means: Go modules linked into the backend, npm packages in the UI's
// production closure, and Rust crates reachable through normal (not build or
// dev) dependencies of the desktop shell, on every platform.
//
// Usage: node scripts/third-party-notices.mjs [--check]
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../', import.meta.url))
const out = join(root, 'THIRD-PARTY-NOTICES.md')
const run = (cmd, args, opts = {}) => execFileSync(cmd, args, { cwd: root, encoding: 'utf8', maxBuffer: 1 << 28, ...opts })

const LICENSE_FILE = /^(licen[sc]e|copying|notice|unlicense)(\.|-|$)/i

function licenseFiles(dir) {
  if (!dir || !existsSync(dir)) return []
  return readdirSync(dir, { withFileTypes: true })
    .filter((e) => e.isFile() && LICENSE_FILE.test(e.name) && !/\.(go|rs|js|ts|json|toml)$/.test(e.name))
    .map((e) => join(dir, e.name))
    .sort()
}

const components = []
const add = (ecosystem, name, version, spdx, dir) => {
  const files = licenseFiles(dir)
  components.push({ ecosystem, name, version, spdx: spdx || 'unspecified', texts: files.map((f) => readFileSync(f, 'utf8').trim()) })
}

// Go: modules of the packages linked into the backend binary.
const goModules = new Map()
// Some modules link on one platform only, so list each release target. CGO is on
// because DuckDB needs it; listing does not need a cross compiler.
for (const goos of ['linux', 'darwin', 'windows']) {
  const env = { ...process.env, GOOS: goos, CGO_ENABLED: '1' }
  for (const line of run('go', ['list', '-deps', '-f', '{{with .Module}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}', './src/backend'], { env }).split('\n')) {
    const [path, version, dir] = line.split('\t')
    if (path && version && path !== 'datamancer') goModules.set(path, { version, dir })
  }
}
const spdxOfText = (text) => {
  if (/Mozilla Public License/i.test(text)) return 'MPL-2.0'
  if (/Apache License/i.test(text)) return 'Apache-2.0'
  if (/Redistribution and use in source and binary forms/i.test(text)) return /Neither the name/i.test(text) ? 'BSD-3-Clause' : 'BSD-2-Clause'
  if (/Permission is hereby granted/i.test(text)) return 'MIT'
  if (/ISC License|Permission to use, copy, modify/i.test(text)) return 'ISC'
  return null
}
for (const [path, { version, dir }] of [...goModules].sort()) {
  const texts = licenseFiles(dir).map((f) => readFileSync(f, 'utf8'))
  add('Go', path, version, texts.map(spdxOfText).find(Boolean), dir)
}

// npm: production closure of the UI workspace.
const npmDirs = new Set(run('npm', ['ls', '--omit=dev', '--all', '--parseable', '--workspace=src/ui']).split('\n').filter(Boolean))
for (const dir of [...npmDirs].sort()) {
  const manifest = join(dir, 'package.json')
  if (!existsSync(manifest)) continue
  const pkg = JSON.parse(readFileSync(manifest, 'utf8'))
  if (pkg.name === 'datamancer' || pkg.name === '@datamancer/ui') continue
  add('npm', pkg.name, pkg.version, typeof pkg.license === 'string' ? pkg.license : JSON.stringify(pkg.license ?? pkg.licenses), dir)
}

// Rust: normal dependencies of the desktop shell, on all targets.
const meta = JSON.parse(run('cargo', ['metadata', '--format-version', '1', '--manifest-path', 'src-tauri/Cargo.toml']))
const byId = new Map(meta.packages.map((p) => [p.id, p]))
const nodes = new Map(meta.resolve.nodes.map((n) => [n.id, n]))
const seen = new Set()
const visit = (id) => {
  if (seen.has(id)) return
  seen.add(id)
  for (const dep of nodes.get(id)?.deps ?? []) {
    if (dep.dep_kinds.some((k) => k.kind === null)) visit(dep.pkg)
  }
}
visit(meta.resolve.root ?? meta.workspace_members[0])
for (const id of seen) {
  const pkg = byId.get(id)
  if (pkg.name === 'datamancer' || pkg.source === null) continue
  add('Rust', pkg.name, pkg.version, pkg.license, join(pkg.manifest_path, '..'))
}

// Render: component list, then each distinct text once.
components.sort((a, b) => a.ecosystem.localeCompare(b.ecosystem) || a.name.localeCompare(b.name) || a.version.localeCompare(b.version))
const texts = new Map()
const missing = []
for (const c of components) {
  if (c.texts.length === 0) missing.push(c)
  for (const t of c.texts) {
    const key = createHash('sha256').update(t.replace(/\s+/g, ' ')).digest('hex')
    if (!texts.has(key)) texts.set(key, { text: t, users: [] })
    texts.get(key).users.push(`${c.name} ${c.version}`)
  }
}
let md = `# Third-party notices

Datamancer itself is licensed under Apache-2.0 (see [LICENSE](LICENSE)). It includes the components below, each under its own licence. The source of each component under MPL-2.0 is available, at the version listed, from the registry it comes from (crates.io for Rust). This file is generated by \`scripts/third-party-notices.mjs\`; do not edit it by hand.

## Components

| Ecosystem | Component | Version | Licence |
|---|---|---|---|
${components.map((c) => `| ${c.ecosystem} | ${c.name} | ${c.version} | ${c.spdx.replace(/\|/g, '/')} |`).join('\n')}
`
if (missing.length) {
  md += `\n## Components without a licence file in their package\n\nThe licence below is the one declared in the package metadata; the upstream project holds the full text.\n\n${missing.map((c) => `- ${c.ecosystem}: ${c.name} ${c.version} (${c.spdx})`).join('\n')}\n`
}
md += '\n## Licence texts\n'
let n = 0
for (const { text, users } of [...texts.values()].sort((a, b) => b.users.length - a.users.length)) {
  n++
  md += `\n### Text ${n}\n\nUsed by: ${[...new Set(users)].join(', ')}\n\n\`\`\`text\n${text}\n\`\`\`\n`
}
if (process.argv.includes('--check')) {
  const current = existsSync(out) ? readFileSync(out, 'utf8') : ''
  if (current !== md) {
    console.error('THIRD-PARTY-NOTICES.md is out of date; run: node scripts/third-party-notices.mjs')
    process.exit(1)
  }
  console.log('THIRD-PARTY-NOTICES.md is up to date')
} else {
  writeFileSync(out, md)
  console.log(`Wrote ${out}: ${components.length} components, ${texts.size} distinct licence texts, ${missing.length} without a licence file`)
}
