// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { buildManifest } from './manifest.ts'

describe('buildManifest', () => {
  it('builds a manifest with no host permission and no env value', () => {
    // 📦 Given a version
    const version = '0.1.0'

    // ⚡ When the manifest is built
    const manifest = buildManifest({ version })

    // ✅ Then it holds the two scripts, the popup and nothing that reaches a backend
    expect(manifest).toStrictEqual({
      manifest_version: 3,
      name: 'nosey',
      version: '0.1.0',
      action: { default_popup: 'popup.html' },
      background: { service_worker: 'background.js' },
      content_scripts: [{ matches: ['<all_urls>'], js: ['content.js'], all_frames: false }],
    })
  })
})
