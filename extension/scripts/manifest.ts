export type Manifest = {
  readonly manifest_version: 3
  readonly name: 'nosey'
  readonly version: string
  readonly background: { readonly service_worker: 'background.js' }
  readonly content_scripts: readonly [
    { readonly matches: readonly ['<all_urls>']; readonly js: readonly ['content.js']; readonly all_frames: false },
  ]
  readonly host_permissions: readonly [string]
  readonly env: readonly [{ readonly key: 'backendUrl'; readonly value: string; readonly description: string }]
}

const localHosts = new Set(['localhost', '127.0.0.1', '[::1]'])

/**
 * Reduces BACKEND_PUBLIC_URL to its origin. A path, query, fragment or credentials would make
 * the env value and the host permission disagree, so they are refused.
 */
export function backendOrigin(backendPublicUrl: string): string {
  const url = new URL(backendPublicUrl)
  const local = url.protocol === 'http:' && localHosts.has(url.hostname)
  if (url.protocol !== 'https:' && !local) throw new Error('BACKEND_PUBLIC_URL must use https (http only for localhost)')
  if (url.username !== '' || url.password !== '') throw new Error('BACKEND_PUBLIC_URL must not hold credentials')
  if (url.pathname !== '/' || url.search !== '' || url.hash !== '') {
    throw new Error('BACKEND_PUBLIC_URL must be an origin without path, query or fragment')
  }
  return url.origin
}

// Shape from architecture/EXTENSION.md (Configuration). One value sets both env and host_permissions.
export function buildManifest(options: { backendPublicUrl: string; version: string }): Manifest {
  const origin = backendOrigin(options.backendPublicUrl)
  return {
    manifest_version: 3,
    name: 'nosey',
    version: options.version,
    background: { service_worker: 'background.js' },
    content_scripts: [{ matches: ['<all_urls>'], js: ['content.js'], all_frames: false }],
    // A match pattern needs a path.
    host_permissions: [`${origin}/*`],
    env: [{ key: 'backendUrl', value: origin, description: 'nosey backend base URL' }],
  }
}
