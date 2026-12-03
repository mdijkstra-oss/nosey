import js from '@eslint/js'
import { defineConfig } from 'eslint/config'
import tseslint from 'typescript-eslint'

// @nosey/eslint-rules is a workspace package. When it is not installed (for example in a checkout
// that has only this app), lint still runs without the given-when-then rule.
async function givenWhenThen() {
  try {
    const module = await import('@nosey/eslint-rules')
    const plugin = module.default ?? module
    if (plugin?.rules?.['given-when-then'] !== undefined) return plugin
  } catch {
    // Not installed.
  }
  console.warn('eslint: @nosey/eslint-rules not found, the given-when-then rule is off')
  return null
}

const gwt = await givenWhenThen()

export default defineConfig(
  { ignores: ['build/', 'node_modules/'] },
  js.configs.recommended,
  tseslint.configs.strictTypeChecked,
  tseslint.configs.stylisticTypeChecked,
  {
    languageOptions: { parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname } },
    rules: { '@typescript-eslint/consistent-type-definitions': ['error', 'type'] },
  },
  {
    files: ['**/*.js', '**/*.cjs'],
    extends: [tseslint.configs.disableTypeChecked],
  },
  {
    files: ['eslint.config.js'],
    languageOptions: { globals: { console: 'readonly' } },
  },
  {
    files: ['**/*.cjs'],
    languageOptions: { sourceType: 'commonjs', globals: { module: 'writable' } },
  },
  {
    // update.ts stays pure (architecture/ARCHITECTURE.md, Elm-style components): time and I/O come in as messages.
    files: ['src/**/update.ts'],
    rules: {
      'no-restricted-globals': [
        'error',
        ...['setTimeout', 'setInterval', 'clearTimeout', 'clearInterval', 'requestAnimationFrame', 'cancelAnimationFrame',
          'fetch', 'XMLHttpRequest', 'WebSocket', 'Date', 'performance', 'crypto', 'window', 'document', 'browser', 'chrome',
          'localStorage', 'sessionStorage'].map((name) => ({ name, message: 'update.ts is pure: run side effects in the caller.' })),
      ],
    },
  },
  gwt === null
    ? {}
    : {
        files: ['**/*.test.ts'],
        plugins: { '@nosey': gwt },
        rules: { '@nosey/given-when-then': 'error' },
      },
)
