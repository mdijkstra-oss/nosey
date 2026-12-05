/** Import rules for the extension. This file is the only place they are written (AGENTS.md). */
module.exports = {
  forbidden: [
    {
      name: 'no-cross-feature',
      comment: 'A feature does not import another feature. Shared code goes in src/shared.',
      severity: 'error',
      from: { path: '^src/features/([^/]+)/' },
      to: { path: '^src/features/([^/]+)/', pathNot: '^src/features/$1/' },
    },
    {
      name: 'shared-imports-no-feature',
      severity: 'error',
      from: { path: '^src/shared/' },
      to: { path: '^src/features/' },
    },
    {
      name: 'no-composition-root-import',
      comment: 'Only the browser loads content.ts, background.ts and popup.ts.',
      severity: 'error',
      from: {},
      to: { path: '^src/(content|background|popup)\\.ts$' },
    },
    {
      name: 'no-circular',
      severity: 'error',
      from: {},
      to: { circular: true },
    },
    {
      name: 'not-to-unresolvable',
      severity: 'error',
      from: {},
      to: { couldNotResolve: true },
    },
  ],
  options: {
    doNotFollow: { path: 'node_modules' },
    tsConfig: { fileName: 'tsconfig.json' },
    tsPreCompilationDeps: true,
    enhancedResolveOptions: { extensions: ['.ts', '.js'] },
  },
}
