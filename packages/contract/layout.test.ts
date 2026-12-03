import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const root = join(import.meta.dirname, 'fixtures')
const validName = /^(ingest|dashboard)\.[a-z_]+\.json$/
const invalidName = /^(ingest|dashboard)\.[a-z_]+\.[a-z_]+\.json$/

describe('fixture layout', () => {
  it('names every valid fixture <boundary>.<variant>.json', () => {
    // 📦 Given the valid fixture folder
    const dir = join(root, 'valid')

    // ⚡ When the names are listed
    const names = readdirSync(dir)

    // ✅ Then each name matches the pattern
    expect(names.filter((n) => !validName.test(n))).toEqual([])
  })

  it('names every invalid fixture <boundary>.<variant>.<case>.json', () => {
    // 📦 Given the invalid fixture folder
    const dir = join(root, 'invalid')

    // ⚡ When the names are listed
    const names = readdirSync(dir)

    // ✅ Then each name matches the pattern
    expect(names.filter((n) => !invalidName.test(n))).toEqual([])
  })

  it('has at least one invalid fixture for every valid variant, and no orphan', () => {
    // 📦 Given the variants from both folders
    const valid = readdirSync(join(root, 'valid')).map((n) => n.replace(/\.json$/, ''))
    const invalid = readdirSync(join(root, 'invalid')).map((n) => n.split('.').slice(0, 2).join('.'))

    // ⚡ When the two sets are compared
    const missingInvalid = valid.filter((v) => !invalid.includes(v))
    const orphans = [...new Set(invalid)].filter((v) => !valid.includes(v))

    // ✅ Then every variant has both, and every invalid fixture belongs to a variant
    expect(missingInvalid).toEqual([])
    expect(orphans).toEqual([])
  })

  it('parses every fixture as JSON', () => {
    // 📦 Given every fixture path
    const paths = ['valid', 'invalid'].flatMap((d) => readdirSync(join(root, d)).map((n) => join(root, d, n)))

    // ⚡ When each file is parsed
    const failures = paths.filter((p) => {
      try { JSON.parse(readFileSync(p, 'utf8')); return false } catch { return true }
    })

    // ✅ Then none fails
    expect(failures).toEqual([])
  })
})
