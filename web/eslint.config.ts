import js from '@eslint/js'
import nosey from '@nosey/eslint-rules'
import { defineConfig } from 'eslint/config'
import vue from 'eslint-plugin-vue'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default defineConfig(
  { ignores: ['dist/'] },
  js.configs.recommended,
  tseslint.configs.strictTypeChecked,
  vue.configs['flat/recommended'],
  {
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
        extraFileExtensions: ['.vue'],
        parser: tseslint.parser,
      },
    },
    rules: {
      '@typescript-eslint/restrict-template-expressions': ['error', { allowNumber: true }],
    },
  },
  {
    files: ['**/*.vue'],
    rules: {
      'vue/max-attributes-per-line': 'off',
      'vue/singleline-html-element-content-newline': 'off',
      'vue/html-self-closing': ['error', { html: { void: 'always', normal: 'always', component: 'always' } }],
    },
  },
  {
    // Wire contract (AGENTS.md): paths and bodies come from @nosey/api, so only src/shared/api talks to the backend.
    files: ['src/**/*.ts', 'src/**/*.vue'],
    ignores: ['src/shared/api/**', 'src/testing/**', '**/*.test.ts'],
    rules: {
      'no-restricted-globals': [
        'error',
        ...['fetch', 'XMLHttpRequest', 'EventSource', 'WebSocket'].map((name) => ({ name, message: 'Call the backend through src/shared/api.' })),
      ],
      'no-restricted-imports': [
        'error',
        { paths: ['ky', 'openapi-fetch'].map((name) => ({ name, message: 'Call the backend through src/shared/api.' })) },
      ],
    },
  },
  {
    // update.ts stays pure (architecture/WEB.md, Slice state): time and I/O come in as messages.
    files: ['src/**/update.ts'],
    rules: {
      'no-restricted-globals': [
        'error',
        ...['fetch', 'EventSource', 'XMLHttpRequest', 'WebSocket', 'setTimeout', 'setInterval', 'clearTimeout', 'clearInterval',
          'requestAnimationFrame', 'cancelAnimationFrame', 'performance', 'window', 'document', 'history', 'location',
          'localStorage', 'sessionStorage'].map((name) => ({ name, message: 'update.ts is pure: run side effects in the slice composable.' })),
      ],
      'no-restricted-properties': ['error', { object: 'Date', property: 'now', message: 'Pass the time in the message.' }],
    },
  },
  {
    files: ['**/*.cjs'],
    extends: [tseslint.configs.disableTypeChecked],
    languageOptions: { globals: globals.node, sourceType: 'commonjs' },
  },
  {
    files: ['**/*.test.ts'],
    plugins: { '@nosey': nosey },
    rules: { '@nosey/given-when-then': 'error' },
  },
)
