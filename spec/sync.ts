// Copies spec/error-codes.json into each package that ships it, generates the TypeScript union
// of the codes, and copies the PHP package's Scalar theme into the Rust crate. Packages are split to their own repos, so each keeps its own copy.
//
//   npm run spec:sync          write the copies
//   npm run spec:sync:check    fail when a copy is out of date (CI runs this)
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const check = process.argv.includes('--check')
const source = readFileSync(join(root, 'spec/error-codes.json'), 'utf8')
const { codes } = JSON.parse(source) as { codes: { code: string; status: number; title: string }[] }

const union = [
  '// Generated from spec/error-codes.json by `npm run spec:sync`. Do not edit.',
  '',
  "/** The error codes Fusion Stack itself sends. An API can add its own, so `ApiError.code` stays a string. */",
  'export type FusionStackErrorCode =',
  ...codes.map(({ code }, index) => `  | '${code}'${index === codes.length - 1 ? ';' : ''}`),
  '',
].join('\n')

const targets: [string, string][] = [
  ['packages/laravel/resources/error-codes.json', source],
  ['packages/laravel-rust/resources/error-codes.json', source],
  ['packages/sdk-ts/src/error-codes.ts', union],
  // The API reference's Scalar theme, shared by both backends.
  ['packages/laravel-rust/resources/docs/scalar.css', readFileSync(join(root, 'packages/laravel/resources/docs/scalar.css'), 'utf8')],
]

let stale = 0
for (const [path, contents] of targets) {
  let current: string | null = null
  try {
    current = readFileSync(join(root, path), 'utf8')
  } catch {
    // Missing counts as out of date.
  }
  if (current === contents) continue
  if (check) {
    console.error(`${path} is out of date. Run npm run spec:sync.`)
    stale++
  } else {
    writeFileSync(join(root, path), contents)
    console.log(`Wrote ${path}`)
  }
}
process.exit(stale === 0 ? 0 : 1)
