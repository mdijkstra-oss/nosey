// The import rules of the web app. This file is their only source (AGENTS.md).
/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
  forbidden: [
    {
      name: 'feature-to-other-feature',
      comment: 'A feature does not import another feature. The page (src/app) wires them.',
      severity: 'error',
      from: { path: '^src/features/([^/]+)/' },
      to: { path: '^src/features/([^/]+)/', pathNot: '^src/features/$1/' },
    },
    {
      name: 'feature-to-app',
      comment: 'A feature does not import the composition root.',
      severity: 'error',
      from: { path: '^src/features/' },
      to: { path: '^src/app/' },
    },
    {
      name: 'shared-to-feature-or-app',
      comment: 'shared/ imports no feature and not the composition root.',
      severity: 'error',
      from: { path: '^src/shared/' },
      to: { path: '^src/(features|app)/' },
    },
    {
      name: 'update-is-pure',
      comment: 'update.ts reaches no Vue, no composable, no network or stream client and no store, also not through another module.',
      severity: 'error',
      from: { path: '(^|/)update\\.ts$' },
      to: {
        reachable: true,
        path: ['^vue$', 'node_modules/(vue|@vue|@vueuse)/', '^ky$', 'node_modules/ky/', '(^|/)use[A-Z][^/]*\\.ts$', '^src/shared/api/(client|stream)\\.ts$', '^src/shared/elm/store\\.ts$', '\\.vue$'],
      },
    },
    {
      name: 'testing-only-in-tests',
      comment: 'src/testing holds test builders. Only *.test.ts files import it, and those are excluded from this scan.',
      severity: 'error',
      from: { pathNot: '^src/testing/' },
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
    exclude: { path: '\\.test\\.ts$' },
    tsPreCompilationDeps: true,
    tsConfig: { fileName: 'tsconfig.app.json' },
    enhancedResolveOptions: { exportsFields: ['exports'], conditionNames: ['import', 'require', 'node', 'default', 'types'], extensions: ['.ts', '.js', '.vue', '.json'] },
  },
}
