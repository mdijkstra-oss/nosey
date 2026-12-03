// @vitest-environment node
import { readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import { keyEventSchema } from './ingest.ts'

const fixtures = fileURLToPath(new URL('../../../../packages/contract/fixtures/', import.meta.url))

function ingestFixtures(folder: 'valid' | 'invalid'): [string, unknown][] {
  const dir = fixtures + folder
  return readdirSync(dir)
    .filter((name) => name.startsWith('ingest.'))
    .map((name) => [name, JSON.parse(readFileSync(`${dir}/${name}`, 'utf8')) as unknown])
}

describe('ingest contract', () => {
  it('finds ingest fixtures in both folders', () => {
    // 📦 Given the shared fixture folders
    const folders = ['valid', 'invalid'] as const

    // ⚡ When the ingest fixtures are listed
    const counts = folders.map((folder) => ingestFixtures(folder).length)

    // ✅ Then each folder has at least one
    expect(counts.every((count) => count > 0)).toBe(true)
  })

  it.each(ingestFixtures('valid'))('accepts and round-trips %s', (_name, fixture) => {
    // 📦 Given a valid ingest fixture
    const input = fixture

    // ⚡ When it is parsed and serialized again
    const parsed = keyEventSchema.safeParse(input)
    const roundTrip: unknown = parsed.success ? JSON.parse(JSON.stringify(parsed.data)) : undefined

    // ✅ Then it parses and the output equals the fixture
    expect(parsed.success).toBe(true)
    expect(roundTrip).toStrictEqual(input)
  })

  it.each(ingestFixtures('invalid'))('rejects %s', (_name, fixture) => {
    // 📦 Given an invalid ingest fixture
    const input = fixture

    // ⚡ When it is parsed
    const parsed = keyEventSchema.safeParse(input)

    // ✅ Then parsing fails
    expect(parsed.success).toBe(false)
  })
})
