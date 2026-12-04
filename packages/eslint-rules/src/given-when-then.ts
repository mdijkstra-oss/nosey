import type { Rule, SourceCode } from 'eslint'
import type * as ESTree from 'estree'

type Section = 'given' | 'when' | 'then'

interface Marker {
  readonly section: Section
  readonly description: string
  readonly comment: ESTree.Comment
}

type TestFunction = ESTree.ArrowFunctionExpression | ESTree.FunctionExpression

const TEST_CALLEES = new Set(['it', 'test'])
const SECTIONS: readonly Section[] = ['given', 'when', 'then']
const MARKER = /^\s*(?:(📦)\s*Given|(⚡)\uFE0F?\s*When|(✅)\s*Then)(?![\p{L}\p{N}_])(.*)$/u

const LABEL: Record<Section, string> = { given: '📦 Given', when: '⚡ When', then: '✅ Then' }

function rootName(node: ESTree.Node): string | null {
  let current: ESTree.Node = node
  for (;;) {
    if (current.type === 'Identifier') return current.name
    if (current.type === 'MemberExpression') current = current.object
    else if (current.type === 'CallExpression') current = current.callee
    else if (current.type === 'ChainExpression') current = current.expression
    else return null
  }
}

function testCallback(call: ESTree.CallExpression): TestFunction | null {
  const name = rootName(call.callee)
  if (name === null || !TEST_CALLEES.has(name)) return null
  for (const arg of call.arguments) {
    if (arg.type === 'ArrowFunctionExpression' || arg.type === 'FunctionExpression') return arg
  }
  return null
}

function parseMarker(comment: ESTree.Comment): Marker | null {
  const match = MARKER.exec(comment.value)
  if (match === null) return null
  const section: Section = match[1] !== undefined ? 'given' : match[2] !== undefined ? 'when' : 'then'
  return { section, description: (match[4] ?? '').trim(), comment }
}

function range(node: ESTree.Node | ESTree.Comment): [number, number] {
  if (node.range === undefined) throw new Error('given-when-then needs node ranges')
  return node.range
}

function within(inner: ESTree.Node | ESTree.Comment, outer: ESTree.Node): boolean {
  const [innerStart, innerEnd] = range(inner)
  const [outerStart, outerEnd] = range(outer)
  return innerStart >= outerStart && innerEnd <= outerEnd
}

// assert(…) narrows a type, so it may also guard setup under Given and When.
const ASSERTIONS = new Set(['expect', 'assert'])

function isAssertion(statement: ESTree.Statement): boolean {
  if (statement.type !== 'ExpressionStatement') return false
  const expression = statement.expression.type === 'AwaitExpression' ? statement.expression.argument : statement.expression
  if (expression.type !== 'CallExpression') return false
  const name = rootName(expression.callee)
  return name !== null && ASSERTIONS.has(name)
}

function topLevelMarkers(body: ESTree.BlockStatement, sourceCode: SourceCode): Marker[] {
  return sourceCode
    .getCommentsInside(body)
    .filter((comment) => !body.body.some((statement) => within(comment, statement)))
    .map(parseMarker)
    .filter((marker): marker is Marker => marker !== null)
}

const rule: Rule.RuleModule = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Require 📦 Given, ⚡ When and ✅ Then sections in every it/test callback, with a statement under When and under Then, expect(…) only under Then and only expect(…) or assert(…) after it',
    },
    schema: [],
    messages: {
      notBlock: 'A test callback needs a block body with 📦 Given, ⚡ When and ✅ Then markers.',
      missingMarker: 'Missing the "{{label}}" marker comment.',
      duplicateMarker: 'The "{{label}}" marker appears more than once.',
      outOfOrder: 'The markers must appear in the order 📦 Given, ⚡ When, ✅ Then.',
      missingDescription: 'The "{{label}}" marker needs a description on the same line.',
      codeBeforeGiven: 'No code may come before the 📦 Given marker.',
      emptySection: 'The "{{label}}" section needs at least one statement.',
      assertionOutsideThen: 'expect(...) belongs under ✅ Then only, not under "{{label}}".',
      notAssertion: 'Only expect(...) and assert(...) statements may follow ✅ Then.',
    },
  },
  create(context) {
    const sourceCode = context.sourceCode
    const tests: TestFunction[] = []
    const expectCalls: ESTree.CallExpression[] = []

    function check(fn: TestFunction): void {
      if (fn.body.type !== 'BlockStatement') {
        context.report({ node: fn, messageId: 'notBlock' })
        return
      }
      const statements = fn.body.body
      const markers = topLevelMarkers(fn.body, sourceCode)
      const reportAt = (marker: Marker, messageId: string, data: Record<string, string>): void => {
        const loc = marker.comment.loc
        context.report(loc ? { loc, messageId, data } : { node: fn, messageId, data })
      }

      for (const marker of markers) {
        if (marker.description === '') {
          reportAt(marker, 'missingDescription', { label: LABEL[marker.section] })
        }
      }

      const single = new Map<Section, Marker>()
      for (const section of SECTIONS) {
        const [first, ...rest] = markers.filter((marker) => marker.section === section)
        const label = LABEL[section]
        if (first === undefined) context.report({ node: fn, messageId: 'missingMarker', data: { label } })
        else single.set(section, first)
        for (const duplicate of rest) {
          reportAt(duplicate, 'duplicateMarker', { label })
        }
      }
      const given = single.get('given')
      const when = single.get('when')
      const then = single.get('then')
      if (given === undefined || when === undefined || then === undefined || single.size !== markers.length) return

      const [givenAt, whenAt, thenAt] = [given, when, then].map((marker) => range(marker.comment)[0]) as [number, number, number]
      if (!(givenAt < whenAt && whenAt < thenAt)) {
        context.report({ node: fn, messageId: 'outOfOrder' })
        return
      }

      const sectionOf = (statement: ESTree.Statement): Section | null => {
        const at = range(statement)[0]
        if (at < givenAt) return null
        if (at < whenAt) return 'given'
        if (at < thenAt) return 'when'
        return 'then'
      }

      const bySection: Record<Section, ESTree.Statement[]> = { given: [], when: [], then: [] }
      for (const statement of statements) {
        const section = sectionOf(statement)
        if (section === null) context.report({ node: statement, messageId: 'codeBeforeGiven' })
        else bySection[section].push(statement)
      }

      // Given can be empty: in a table test the input comes from the row.
      for (const marker of [when, then]) {
        if (bySection[marker.section].length === 0) {
          reportAt(marker, 'emptySection', { label: LABEL[marker.section] })
        }
      }

      for (const call of expectCalls) {
        const statement = statements.find((s) => within(call, s))
        const section = statement === undefined ? null : sectionOf(statement)
        if (section === 'given' || section === 'when') {
          context.report({ node: call, messageId: 'assertionOutsideThen', data: { label: LABEL[section] } })
        }
      }

      for (const statement of bySection.then) {
        if (!isAssertion(statement)) context.report({ node: statement, messageId: 'notAssertion' })
      }
    }

    return {
      CallExpression(node) {
        const fn = testCallback(node)
        if (fn !== null) tests.push(fn)
        const callee = node.callee
        const isExpect =
          (callee.type === 'Identifier' && callee.name === 'expect') ||
          (callee.type === 'MemberExpression' && callee.object.type === 'Identifier' && callee.object.name === 'expect')
        if (isExpect) expectCalls.push(node)
      },
      'Program:exit'() {
        for (const fn of tests) check(fn)
      },
    }
  },
}

export default rule
