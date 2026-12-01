// Sends every case in this folder's YAML files to a running server and checks its response.
//
//   FUSION_STACK_CONFORMANCE_URL=http://localhost:8000 npm test -w spec
//
// Without the variable the suite is skipped, so `npm test` passes without a server.
//
// A case's response matches when:
// - `status` equals the response status;
// - each listed header equals the expected string, matches it when it is written as /regex/, or is
//   missing when the expected value is $absent;
// - `json` is a subset of the body: objects may have more keys, arrays must have the same length,
//   strings written as /regex/ match the value (numbers are matched as strings), and $absent
//   requires the key to be missing.
// - an expected `{ $each: X }` matches a list whose every item matches X, and `$length` alongside
//   it requires that many items; `{ $first: [X, Y] }` matches a list whose first items match X and Y.
// Every error in an `errors` body must also repeat the X-Request-Id header in meta.request_id,
// except in an idempotent replay, which repeats the first response's body as it was.
//
// A step may leave out `status` when an earlier run may have changed it, such as a rate limit.
// A case may have `steps` instead of one request, for behaviour that needs state, such as replays.
// Each step's `capture` names values from its response for later steps to use as {{name}} in
// their path, headers and JSON: `header:ETag` for a header, `json:links.next` for a body value.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'

interface Step {
  request: { method: string; path: string; headers?: Record<string, string>; json?: unknown }
  response: { status?: number; headers?: Record<string, string>; json?: unknown }
  capture?: Record<string, string>
}

interface Case extends Partial<Step> {
  name: string
  steps?: Step[]
}

const ABSENT = '$absent'
const baseUrl = process.env.FUSION_STACK_CONFORMANCE_URL?.replace(/\/$/, '')
const folder = dirname(fileURLToPath(import.meta.url))
const files = readdirSync(folder).filter((file) => file.endsWith('.yaml')).sort()

function asRegex(expected: string): RegExp | null {
  return expected.length > 1 && expected.startsWith('/') && expected.endsWith('/') ? new RegExp(expected.slice(1, -1)) : null
}

/** The paths where `actual` does not match `expected`, with the reason for each. */
export function mismatches(expected: unknown, actual: unknown, path = '$'): string[] {
  if (typeof expected === 'string') {
    const regex = asRegex(expected)
    if (regex !== null) {
      return (typeof actual === 'string' || typeof actual === 'number') && regex.test(String(actual)) ? [] : [`${path}: ${JSON.stringify(actual)} does not match ${expected}`]
    }
  }
  if (expected !== null && typeof expected === 'object' && '$each' in expected) {
    if (!Array.isArray(actual)) return [`${path}: expected a list, got ${JSON.stringify(actual)}`]
    const { $each, $length } = expected as { $each: unknown; $length?: number }
    const length = $length === undefined || actual.length === $length ? [] : [`${path}: expected ${$length} items, got ${actual.length}`]
    return [...length, ...actual.flatMap((item, index) => mismatches($each, item, `${path}[${index}]`))]
  }
  if (expected !== null && typeof expected === 'object' && '$first' in expected) {
    if (!Array.isArray(actual)) return [`${path}: expected a list, got ${JSON.stringify(actual)}`]
    const { $first } = expected as { $first: unknown[] }
    if (actual.length < $first.length) return [`${path}: expected at least ${$first.length} items, got ${actual.length}`]
    return $first.flatMap((item, index) => mismatches(item, actual[index], `${path}[${index}]`))
  }
  if (Array.isArray(expected)) {
    if (!Array.isArray(actual)) return [`${path}: expected a list, got ${JSON.stringify(actual)}`]
    if (actual.length !== expected.length) return [`${path}: expected ${expected.length} items, got ${actual.length}`]
    return expected.flatMap((item, index) => mismatches(item, actual[index], `${path}[${index}]`))
  }
  if (expected !== null && typeof expected === 'object') {
    if (actual === null || typeof actual !== 'object' || Array.isArray(actual)) return [`${path}: expected an object, got ${JSON.stringify(actual)}`]
    const record = actual as Record<string, unknown>
    return Object.entries(expected).flatMap(([key, value]) => {
      if (value === ABSENT) return key in record ? [`${path}.${key}: expected no such key, got ${JSON.stringify(record[key])}`] : []
      if (!(key in record)) return [`${path}.${key}: missing`]
      return mismatches(value, record[key], `${path}.${key}`)
    })
  }
  return Object.is(expected, actual) ? [] : [`${path}: expected ${JSON.stringify(expected)}, got ${JSON.stringify(actual)}`]
}

function headerMismatches(expected: Record<string, string>, headers: Headers): string[] {
  return Object.entries(expected).flatMap(([name, value]) => {
    const actual = headers.get(name)
    if (value === ABSENT) return actual === null ? [] : [`header ${name}: expected none, got ${JSON.stringify(actual)}`]
    if (actual === null) return [`header ${name}: missing`]
    const regex = asRegex(value)
    const ok = regex === null ? actual === value : regex.test(actual)
    return ok ? [] : [`header ${name}: expected ${value}, got ${JSON.stringify(actual)}`]
  })
}

/** Replaces {{name}} with captured values, in strings anywhere inside `value`. */
function fill<T>(value: T, captured: Record<string, string>): T {
  if (typeof value === 'string') return value.replace(/\{\{(\w+)\}\}/g, (_, name: string) => captured[name] ?? `{{${name}}}`) as T
  if (Array.isArray(value)) return value.map((item) => fill(item, captured)) as T
  if (value !== null && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, fill(item, captured)])) as T
  return value
}

/** A captured value: `header:Name`, or `json:a.b.0.c` for a value in the body. */
function read(source: string, headers: Headers, body: unknown): string | undefined {
  const [kind, path] = [source.slice(0, source.indexOf(':')), source.slice(source.indexOf(':') + 1)]
  if (kind === 'header') return headers.get(path) ?? undefined
  const value = path.split('.').reduce<unknown>((value, key) => (value !== null && typeof value === 'object' ? (value as Record<string, unknown>)[key] : undefined), body)
  return value === undefined || value === null ? undefined : String(value)
}

async function send(step: Step, captured: Record<string, string>): Promise<string[]> {
  const { method, path, headers = {}, json } = fill(step.request, captured)
  // An absolute URL, such as a captured page link, is followed as it is.
  const url = /^https?:\/\//.test(path) ? path : baseUrl + path
  const response = await fetch(url, {
    method,
    redirect: 'manual',
    headers: { Accept: 'application/json', ...(json === undefined ? {} : { 'Content-Type': 'application/json' }), ...headers },
    body: json === undefined ? undefined : JSON.stringify(json),
  })
  const text = await response.text()
  let body: unknown
  try {
    body = text === '' ? undefined : JSON.parse(text)
  } catch {
    body = text
  }

  const expected = fill(step.response, captured)
  const problems = expected.status === undefined || response.status === expected.status ? [] : [`status: expected ${expected.status}, got ${response.status}`]
  problems.push(...headerMismatches(expected.headers ?? {}, response.headers))
  if (expected.json !== undefined) problems.push(...mismatches(expected.json, body))

  const errors = (body as { errors?: unknown } | undefined)?.errors
  if (Array.isArray(errors) && response.headers.get('Idempotent-Replayed') !== 'true') {
    const id = response.headers.get('X-Request-Id')
    errors.forEach((error: { meta?: { request_id?: unknown } }, index) => {
      if (error?.meta?.request_id !== id) problems.push(`$.errors[${index}].meta.request_id: ${JSON.stringify(error?.meta?.request_id)} is not the X-Request-Id header ${JSON.stringify(id)}`)
    })
  }

  for (const [name, source] of Object.entries(step.capture ?? {})) {
    const value = read(source, response.headers, body)
    if (value === undefined) problems.push(`capture ${name}: ${source} is missing`)
    else captured[name] = value
  }

  return problems.length === 0 ? [] : [...problems, `${method} ${path}`, `body: ${text.slice(0, 2000)}`]
}

async function run(test: Case): Promise<string[]> {
  const steps = test.steps ?? [{ request: test.request!, response: test.response! }]
  const captured: Record<string, string> = {}
  for (const [index, step] of steps.entries()) {
    const problems = await send(step, captured)
    if (problems.length > 0) return steps.length === 1 ? problems : [`step ${index + 1}:`, ...problems]
  }
  return []
}

for (const file of files) {
  const cases = parse(readFileSync(join(folder, file), 'utf8')) as Case[]

  describe.skipIf(baseUrl === undefined)(file, () => {
    for (const test of cases) {
      it(test.name, async () => {
        expect(await run(test)).toEqual([])
      })
    }
  })
}
