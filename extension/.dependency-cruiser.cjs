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
      comment: 'Only the browser loads content.ts and background.ts.',
      severity: 'error',
      from: {},
      to: { path: '^src/(content|background)\\.ts$' },
    },
    {
      name: 'update-is-pure',
      comment: 'update.ts imports no browser wrapper, network client, timers or Vue.',
      severity: 'error',
      from: { path: '(^|/)update\\.ts$' },
      to: {
        path: ['^src/shared/browser/', '^src/shared/timers/', '^src/features/[^/]+/client\\.ts$', '(^|/)node_modules/(vue|@vue)/'],
      },
    },
    {
      name: 'update-no-core-modules',
      severity: 'error',
      from: { path: '(^|/)update\\.ts$' },
      to: { dependencyTypes: ['core'] },
    },
    {
      name: 'testing-only-from-tests',
      comment: 'src/testing holds test helpers. Production code does not ship them.',
      severity: 'error',
      from: { pathNot: '\\.test\\.ts$|^src/testing/' },
      to: { path: '^src/testing/' },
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
