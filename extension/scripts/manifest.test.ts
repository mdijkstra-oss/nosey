// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { buildManifest } from './manifest.ts'

describe('buildManifest', () => {
  it('uses one origin for the backendUrl env value and the host permission', () => {
    // 📦 Given the public backend URL, written with a trailing slash
    const backendPublicUrl = 'https://nosey-api.mdijkstra.dev/'

    // ⚡ When the manifest is built
    const manifest = buildManifest({ backendPublicUrl, version: '1.2.3' })

    // ✅ Then env and host_permissions share the origin
    expect(manifest.env).toEqual([
      { key: 'backendUrl', value: 'https://nosey-api.mdijkstra.dev', description: 'nosey backend base URL' },
    ])
    expect(manifest.host_permissions).toEqual(['https://nosey-api.mdijkstra.dev/*'])
    expect(new URL(manifest.host_permissions[0].replace('/*', '/')).origin).toBe(manifest.env[0].value)
  })

  it('builds the manifest from architecture/EXTENSION.md', () => {
    // 📦 Given a URL with a trailing slash
    const backendPublicUrl = 'https://nosey-api.mdijkstra.dev/'

    // ⚡ When the manifest is built
    const manifest = buildManifest({ backendPublicUrl, version: '0.1.0' })

    // ✅ Then it equals the documented JSON
    expect(manifest).toStrictEqual({
      manifest_version: 3,
      name: 'nosey',
      version: '0.1.0',
      background: { service_worker: 'background.js' },
      content_scripts: [{ matches: ['<all_urls>'], js: ['content.js'], all_frames: false }],
      host_permissions: ['https://nosey-api.mdijkstra.dev/*'],
      env: [{ key: 'backendUrl', value: 'https://nosey-api.mdijkstra.dev', description: 'nosey backend base URL' }],
    })
  })

  it.each([
    ['http://nosey-api.mdijkstra.dev'],
    ['https://nosey-api.mdijkstra.dev/api'],
    ['https://nosey-api.mdijkstra.dev/?x=1'],
    ['https://user:pw@nosey-api.mdijkstra.dev'],
    ['not a url'],
  ])('refuses %s', (backendPublicUrl) => {
    // 📦 Given a URL that is not a plain https origin
    const options = { backendPublicUrl, version: '0.1.0' }

    // ⚡ When the manifest is built
    const attempt = () => buildManifest(options)

    // ✅ Then the build fails
    expect(attempt).toThrow()
  })

  it('allows plain http for localhost', () => {
    // 📦 Given a local backend
    const backendPublicUrl = 'http://localhost:8080'

    // ⚡ When the manifest is built
    const manifest = buildManifest({ backendPublicUrl, version: '0.1.0' })

    // ✅ Then the local origin is used
    expect(manifest.host_permissions).toEqual(['http://localhost:8080/*'])
  })
})
