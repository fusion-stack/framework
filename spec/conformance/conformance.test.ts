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
// Every error in an `errors` body must also repeat the X-Request-Id header in meta.request_id.
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { parse } from 'yaml'

interface Case {
  name: string
  request: { method: string; path: string; headers?: Record<string, string>; json?: unknown }
  response: { status: number; headers?: Record<string, string>; json?: unknown }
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

async function send(test: Case): Promise<string[]> {
  const { method, path, headers = {}, json } = test.request
  const response = await fetch(baseUrl + path, {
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

  const problems = response.status === test.response.status ? [] : [`status: expected ${test.response.status}, got ${response.status}`]
  problems.push(...headerMismatches(test.response.headers ?? {}, response.headers))
  if (test.response.json !== undefined) problems.push(...mismatches(test.response.json, body))

  const errors = (body as { errors?: unknown } | undefined)?.errors
  if (Array.isArray(errors)) {
    const id = response.headers.get('X-Request-Id')
    errors.forEach((error: { meta?: { request_id?: unknown } }, index) => {
      if (error?.meta?.request_id !== id) problems.push(`$.errors[${index}].meta.request_id: ${JSON.stringify(error?.meta?.request_id)} is not the X-Request-Id header ${JSON.stringify(id)}`)
    })
  }

  return problems.length === 0 ? [] : [...problems, `body: ${text.slice(0, 2000)}`]
}

for (const file of files) {
  const cases = parse(readFileSync(join(folder, file), 'utf8')) as Case[]

  describe.skipIf(baseUrl === undefined)(file, () => {
    for (const test of cases) {
      it(test.name, async () => {
        expect(await send(test)).toEqual([])
      })
    }
  })
}
