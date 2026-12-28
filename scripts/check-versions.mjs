// Fails when the version-bearing files disagree. The list mirrors
// docs/RELEASE-CHECKS.md ("Preparing a release"); lockfiles are checked too,
// because npm and Cargo record the workspace's own version in them.
import { readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const SEMVER = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/

/** Reads the version recorded by each file. Throws if a file has no version where one is required. */
export function readVersions(root) {
  const read = (rel) => readFileSync(join(root, rel), 'utf8')
  const json = (rel) => JSON.parse(read(rel))
  const found = []

  found.push({ file: 'src/ui/package.json', version: json('src/ui/package.json').version })

  const lock = json('package-lock.json')
  found.push({ file: 'package-lock.json (packages["src/ui"])', version: lock.packages?.['src/ui']?.version })

  const cargoToml = read('src-tauri/Cargo.toml')
  const packageSection = /^\[package\]\s*$([\s\S]*?)(?=^\[|(?![\s\S]))/m.exec(cargoToml)?.[1] ?? ''
  found.push({ file: 'src-tauri/Cargo.toml', version: /^version\s*=\s*"([^"]*)"/m.exec(packageSection)?.[1] })

  const cargoLock = read('Cargo.lock')
  const entry = /^\[\[package\]\]\nname = "datamancer"\nversion = "([^"]*)"/m.exec(cargoLock)
  found.push({ file: 'Cargo.lock', version: entry?.[1] })

  found.push({ file: 'src-tauri/tauri.conf.json', version: json('src-tauri/tauri.conf.json').version })

  return found
}

/** Returns a list of human-readable problems; an empty list means the files agree. */
export function checkVersions(root) {
  const found = readVersions(root)
  const problems = []
  for (const { file, version } of found) {
    if (typeof version !== 'string' || !SEMVER.test(version)) {
      problems.push(`${file}: missing or invalid version ${JSON.stringify(version)}`)
    }
  }
  // Only compare once every file has a usable version; otherwise the
  // "missing" messages above already explain the failure.
  if (problems.length === 0) {
    const distinct = new Set(found.map((f) => f.version))
    if (distinct.size > 1) {
      problems.push(
        'Version files disagree:\n' + found.map((f) => `  ${f.file}: ${f.version}`).join('\n'),
      )
    }
  }
  return problems
}

const isMain = process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)
if (isMain) {
  const root = fileURLToPath(new URL('../', import.meta.url))
  const problems = checkVersions(root)
  if (problems.length > 0) {
    console.error(problems.join('\n'))
    process.exit(1)
  }
  const [{ version }] = readVersions(root)
  console.log(`All version files agree on ${version}.`)
}
