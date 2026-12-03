import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import type { z } from 'zod'
import { eventsPageSchema, facetsSchema, sessionSchema, sessionsPageSchema } from './schemas'

// architecture/ARCHITECTURE.md, Wire contract: the same valid, invalid and round-trip checks as the Go side.
const fixtures = join(import.meta.dirname, '../../../../packages/contract/fixtures')

const schemas: Record<string, z.ZodType> = {
  'dashboard.sessions_page': sessionsPageSchema,
  'dashboard.events_page': eventsPageSchema,
  'dashboard.facets': facetsSchema,
  'dashboard.sse_session': sessionSchema,
}

function load(folder: 'valid' | 'invalid') {
  return readdirSync(join(fixtures, folder))
    .filter((name) => name.startsWith('dashboard.'))
    .map((name) => ({
      name,
      variant: name.split('.').slice(0, 2).join('.'),
      json: JSON.parse(readFileSync(join(fixtures, folder, name), 'utf8')) as unknown,
    }))
}

const valid = load('valid')
const invalid = load('invalid')

describe('dashboard wire contract', () => {
  it('has a schema for every dashboard variant in the fixtures', () => {
    // 📦 Given the variants named by the fixture files
    const variants = new Set([...valid, ...invalid].map((f) => f.variant))

    // ⚡ When they are matched against the schemas
    const missing = [...variants].filter((variant) => !(variant in schemas))

    // ✅ Then none is missing
    expect(missing).toEqual([])
    expect(valid.length).toBeGreaterThan(0)
  })

  it.each(valid)('accepts and round-trips $name', ({ variant, json }) => {
    // 📦 Given the schema of the variant
    const schema = schemas[variant]

    // ⚡ When the fixture is parsed and serialized again
    const parsed = schema?.safeParse(json)
    const again = parsed?.success ? (JSON.parse(JSON.stringify(parsed.data)) as unknown) : undefined

    // ✅ Then it parses and comes back unchanged
    expect(parsed?.success).toBe(true)
    expect(again).toEqual(json)
  })

  it.each(invalid)('rejects $name', ({ variant, json }) => {
    // 📦 Given the schema of the variant
    const schema = schemas[variant]

    // ⚡ When the fixture is parsed
    const parsed = schema?.safeParse(json)

    // ✅ Then it fails
    expect(schema).toBeDefined()
    expect(parsed?.success).toBe(false)
  })
})
