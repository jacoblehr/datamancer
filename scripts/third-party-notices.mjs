// Generates THIRD-PARTY-NOTICES.md: the components that ship in a release,
// with their licences, and each distinct licence text once (copyright lines are
// part of the text, so identical text means identical notice).
//
// Shipped means: Go modules linked into the backend, npm packages in the UI's
// production closure, and Rust crates reachable through normal (not build or
// dev) dependencies of the desktop shell, on every platform. The Go standard
// library and the code inside the prebuilt DuckDB library are added by hand
// (third-party/duckdb/manifest.json) and checked against the archives.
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

// The Go standard library and runtime are linked into the backend too. The
// version comes from go.mod so the output does not depend on the local install.
add('Go', 'Go standard library and runtime', /^go (\S+)$/m.exec(readFileSync(join(root, 'go.mod'), 'utf8'))[1], 'BSD-3-Clause', run('go', ['env', 'GOROOT']).trim())

// C/C++: go-duckdb links a prebuilt static DuckDB library. Its module carries
// only DuckDB's own licence, so the rest is listed in a manifest, and every
// entry with a marker is checked against the archive of each release platform.
const manifest = JSON.parse(readFileSync(join(root, 'third-party/duckdb/manifest.json'), 'utf8'))
const duckdbModule = goModules.get('github.com/marcboeker/go-duckdb')
const fail = (message) => {
  console.error(`DuckDB notices: ${message}. Review third-party/duckdb/ against the linked DuckDB source.`)
  process.exit(1)
}
if (duckdbModule.version !== manifest.goDuckdb) fail(`go-duckdb is ${duckdbModule.version}, the manifest covers ${manifest.goDuckdb}`)
for (const platform of manifest.releasePlatforms) {
  const archive = readFileSync(join(duckdbModule.dir, 'deps', platform, 'libduckdb.a'), 'latin1')
  for (const c of manifest.components) {
    if (c.marker === null) continue
    const expected = !c.platforms || c.platforms.includes(platform)
    if (new RegExp(c.marker).test(archive) !== expected) fail(`${c.name} is ${expected ? 'missing from' : 'unexpectedly in'} the ${platform} archive`)
  }
  for (const [name, marker] of Object.entries(manifest.absent)) {
    if (new RegExp(marker).test(archive)) fail(`${name} is in the ${platform} archive but has no notice`)
  }
}
const readText = (path) => readFileSync(path, 'utf8').trim()
components.push({ ecosystem: 'C/C++', name: 'DuckDB', version: manifest.duckdb, spdx: 'MIT', texts: [readText(join(duckdbModule.dir, 'deps', 'LICENSE.txt'))] })
for (const c of manifest.components) {
  components.push({
    ecosystem: 'C/C++',
    name: `${c.name}${c.platforms ? ` (${c.platforms.join(', ')} only)` : ''}`,
    version: `in DuckDB ${manifest.duckdb}`,
    spdx: c.license,
    texts: c.texts.map((name) => readText(join(root, 'third-party/duckdb', `${name}.txt`))),
  })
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
  components.at(-1).fromRegistry = pkg.source.startsWith('registry+https://github.com/rust-lang/crates.io-index')
}

// MPL-2.0 only crates: recipients must be told where the source is and get the
// licence, including for a crate that ships no licence file.
const mpl = components.filter((c) => c.spdx === 'MPL-2.0')
const mplText = mpl.flatMap((c) => c.texts).find((t) => t.startsWith('Mozilla Public License'))
if (mpl.length && !mplText) throw new Error('No MPL-2.0 licence text found')
for (const c of mpl) {
  if (c.ecosystem !== 'Rust' || !c.fromRegistry) throw new Error(`${c.name} is MPL-2.0 and not an unmodified crates.io crate; state where its source is`)
  if (c.texts.length === 0) c.texts.push(mplText)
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

Datamancer itself is licensed under Apache-2.0 (see [LICENSE](LICENSE)). It includes the components below, each under its own licence. This list has limits, set out in [docs/LICENSING.md](docs/LICENSING.md#what-the-notices-do-not-cover). This file is generated by \`scripts/third-party-notices.mjs\`; do not edit it by hand.

## Components

| Ecosystem | Component | Version | Licence |
|---|---|---|---|
${components.map((c) => `| ${c.ecosystem} | ${c.name} | ${c.version} | ${c.spdx.replace(/\|/g, '/')} |`).join('\n')}
`
if (missing.length) {
  md += `\n## Components without a licence file in their package\n\nThe licence below is the one declared in the package metadata; the upstream project holds the full text.\n\n${missing.map((c) => `- ${c.ecosystem}: ${c.name} ${c.version} (${c.spdx})`).join('\n')}\n`
}
if (mpl.length) {
  md += `\n## Mozilla Public License 2.0 components\n\nThese are compiled into the desktop app without modification and are available only under MPL-2.0, whose text is below. Their source code, which you may use, change and share under MPL-2.0, can be downloaded free of charge from the addresses below. Datamancer's own licence does not limit those rights.\n\n${mpl.map((c) => `- ${c.name} ${c.version}: https://crates.io/api/v1/crates/${c.name}/${c.version}/download`).join('\n')}\n`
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
