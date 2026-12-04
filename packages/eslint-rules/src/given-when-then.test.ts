import { RuleTester } from 'eslint'
import { describe, it } from 'vitest'
import rule from './given-when-then.ts'

RuleTester.describe = describe
RuleTester.it = it
RuleTester.itOnly = it.only

const tester = new RuleTester({ languageOptions: { ecmaVersion: 'latest', sourceType: 'module' } })

const ok = `
it('adds', () => {
  // 📦 Given two numbers
  const a = 1
  const b = 2

  // ⚡ When they are added
  const sum = a + b

  // ✅ Then the sum is three
  expect(sum).toBe(3)
})
`

tester.run('given-when-then', rule, {
  valid: [
    ok,
    ok.replace("it('adds'", "test('adds'"),
    `
it.each([1, 2])('handles %i', async (n) => {
  // 📦 Given a promise
  const p = Promise.reject(new Error(String(n)))

  // ⚡ When nothing else happens
  void 0

  // ✅ Then it rejects
  await expect(p).rejects.toThrow()
  expect.soft(n).toBeGreaterThan(0)
})`,
    `
it('allows nested comments and helpers', function () {
  // 📦 Given a helper
  const f = () => {
    // a nested comment is not a marker
    return 1
  }

  // ⚡️ When it runs
  const r = f()

  // ✅ Then it returns one
  expect(r).toBe(1)
})`,
    `
it('narrows with assert under Then', () => {
  // 📦 Given a value that may be missing
  const r = find()

  // ⚡ When nothing else happens
  void r

  // ✅ Then it is there and is one
  assert(r !== undefined)
  expect(r.value).toBe(1)
})`,
    `
it('guards setup with assert', () => {
  // 📦 Given a value that setup must find
  const r = find()
  assert(r !== undefined, 'setup')

  // ⚡ When it is read
  const v = r.value
  assert.ok(v)

  // ✅ Then it is one
  expect(v).toBe(1)
})`,
    `
it.each([1, 2])('doubles %i', (n) => {
  // 📦 Given a number from the table

  // ⚡ When it is doubled
  const r = n * 2

  // ✅ Then it is even
  expect(r % 2).toBe(0)
})`,
    "describe('group', () => { const x = 1 })",
    "it.todo('later')",
    "foo('not a test', () => { expect(1).toBe(1) })",
  ],
  invalid: [
    {
      code: "it('x', () => expect(1).toBe(1))",
      errors: [{ messageId: 'notBlock' }],
    },
    {
      code: `it('x', () => {
  // ⚡ When it runs
  const r = 1
  // ✅ Then it is one
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'missingMarker', data: { label: '📦 Given' } }],
    },
    {
      code: `it('x', () => {
  // 📦 Given a value
  const r = 1
  // ⚡ When nothing
  void r
  // ✅ Then it is one
  expect(r).toBe(1)
  // ✅ Then again
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'duplicateMarker', data: { label: '✅ Then' } }],
    },
    {
      code: `it('x', () => {
  // ⚡ When first
  const r = 1
  // 📦 Given second
  void r
  // ✅ Then it is one
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'outOfOrder' }],
    },
    {
      code: `it('x', () => {
  // 📦 Given
  const r = 1
  // ⚡ When it runs
  void r
  // ✅ Then it is one
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'missingDescription', data: { label: '📦 Given' } }],
    },
    {
      code: `it('x', () => {
  const early = 0
  // 📦 Given a value
  const r = early
  // ⚡ When it runs
  void r
  // ✅ Then it is zero
  expect(r).toBe(0)
})`,
      errors: [{ messageId: 'codeBeforeGiven' }],
    },
    {
      code: `it('x', () => {
  // 📦 Given a value
  const r = 1
  // ⚡ When nothing happens
  // ✅ Then it is one
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'emptySection', data: { label: '⚡ When' } }],
    },
    {
      code: `it('x', () => {
  // 📦 Given a value
  const r = 1
  // ⚡ When it runs
  void r
  // ✅ Then nothing is checked
})`,
      errors: [{ messageId: 'emptySection', data: { label: '✅ Then' } }],
    },
    {
      code: `it('x', () => {
  // 📦 Given a value
  const r = 1
  expect(r).toBe(1)
  // ⚡ When it runs
  const s = (() => { expect(r).toBe(1); return r })()
  // ✅ Then it is one
  expect(s).toBe(1)
})`,
      errors: [
        { messageId: 'assertionOutsideThen', data: { label: '📦 Given' } },
        { messageId: 'assertionOutsideThen', data: { label: '⚡ When' } },
      ],
    },
    {
      code: `it('x', () => {
  // 📦 Given a value
  const r = 1
  // ⚡ When it runs
  const s = r + 1
  // ✅ Then it is two
  const t = s
  expect(t).toBe(2)
})`,
      errors: [{ messageId: 'notAssertion' }],
    },
    {
      code: `test.skip('x', async () => {
  // Given no emoji
  const r = 1
  // ⚡ When it runs
  void r
  // ✅ Then it is one
  expect(r).toBe(1)
})`,
      errors: [{ messageId: 'missingMarker', data: { label: '📦 Given' } }],
    },
  ],
})
