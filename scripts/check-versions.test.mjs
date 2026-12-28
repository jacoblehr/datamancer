import assert from 'node:assert/strict'
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'
import { checkVersions } from './check-versions.mjs'

const repo = fileURLToPath(new URL('../', import.meta.url))
const FILES = [
  'src/ui/package.json',
  'package-lock.json',
  'src-tauri/Cargo.toml',
  'Cargo.lock',
  'src-tauri/tauri.conf.json',
]

// Copies only the version-bearing files into a scratch root, so each test can
// edit one of them without touching the checkout.
function scratch(t) {
  const root = mkdtempSync(join(tmpdir(), 'check-versions-'))
  t.after(() => rmSync(root, { recursive: true, force: true }))
  for (const rel of FILES) {
    const dest = join(root, rel)
    mkdirSync(dirname(dest), { recursive: true })
    copyFileSync(join(repo, rel), dest)
  }
  return root
}

function edit(root, rel, replace) {
  const path = join(root, rel)
  const text = readFileSync(path, 'utf8')
  const next = replace(text)
  assert.notEqual(next, text, `fixture edit did not change ${rel}`)
  writeFileSync(path, next)
}

test('the repository version files agree', () => {
  assert.deepEqual(checkVersions(repo), [])
})

// A mismatch in any one of the five files must fail, and name that file.
const mismatches = {
  'src/ui/package.json': (t) => t.replace(/"version": "[^"]+"/, '"version": "9.9.9"'),
  'package-lock.json': (t) =>
    t.replace(/("src\/ui": \{\s*"name": "@datamancer\/ui",\s*"version": )"[^"]+"/, '$1"9.9.9"'),
  'src-tauri/Cargo.toml': (t) => t.replace(/^version = "[^"]+"/m, 'version = "9.9.9"'),
  'Cargo.lock': (t) => t.replace(/(name = "datamancer"\nversion = )"[^"]+"/, '$1"9.9.9"'),
  'src-tauri/tauri.conf.json': (t) => t.replace(/"version": "[^"]+"/, '"version": "9.9.9"'),
}

for (const [rel, replace] of Object.entries(mismatches)) {
  test(`fails when ${rel} disagrees`, (t) => {
    const root = scratch(t)
    edit(root, rel, replace)
    const problems = checkVersions(root)
    assert.equal(problems.length, 1, problems.join('\n'))
    assert.match(problems[0], /Version files disagree/)
    const line = problems[0].split('\n').find((l) => l.includes(rel))
    assert.ok(line, `no line names ${rel}:\n${problems[0]}`)
    assert.match(line, /: 9\.9\.9$/)
  })
}

test('fails when a version-bearing file has no version', (t) => {
  const root = scratch(t)
  edit(root, 'src-tauri/Cargo.toml', (text) => text.replace(/^version = "[^"]+"\n/m, ''))
  const problems = checkVersions(root)
  assert.equal(problems.length, 1)
  assert.match(problems[0], /src-tauri\/Cargo\.toml: missing or invalid version undefined/)
})

test('fails when the version is not semver', (t) => {
  const root = scratch(t)
  edit(root, 'src-tauri/tauri.conf.json', (text) => text.replace('"version": "0.1.1"', '"version": "v0.1.1"'))
  const problems = checkVersions(root)
  assert.equal(problems.length, 1)
  assert.match(problems[0], /invalid version "v0\.1\.1"/)
})
