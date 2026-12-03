import type { ESLint } from 'eslint'
import givenWhenThen from './given-when-then.ts'

const plugin: ESLint.Plugin = {
  meta: { name: '@nosey/eslint-rules' },
  rules: { 'given-when-then': givenWhenThen },
}

export default plugin
