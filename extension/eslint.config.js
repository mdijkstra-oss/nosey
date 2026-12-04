import js from '@eslint/js'
import nosey from '@nosey/eslint-rules'
import { defineConfig } from 'eslint/config'
import tseslint from 'typescript-eslint'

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
  {
    files: ['**/*.test.ts'],
    plugins: { '@nosey': nosey },
    rules: { '@nosey/given-when-then': 'error' },
  },
)
