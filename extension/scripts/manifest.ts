export type Manifest = {
  readonly manifest_version: 3
  readonly name: 'nosey'
  readonly version: string
  readonly action: { readonly default_popup: 'popup.html' }
  readonly background: { readonly service_worker: 'background.js' }
  readonly content_scripts: readonly [
    { readonly matches: readonly ['<all_urls>']; readonly js: readonly ['content.js']; readonly all_frames: false },
  ]
}

// The extension calls no backend: events go through the Webfuse audit log (architecture/EXTENSION.md, Record).
// So it needs no host permission and no env value.
export function buildManifest(options: { version: string }): Manifest {
  return {
    manifest_version: 3,
    name: 'nosey',
    version: options.version,
    action: { default_popup: 'popup.html' },
    background: { service_worker: 'background.js' },
    content_scripts: [{ matches: ['<all_urls>'], js: ['content.js'], all_frames: false }],
  }
}
