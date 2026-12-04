import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { basename, join } from 'node:path'
import { build } from 'esbuild'
import { strToU8, zipSync } from 'fflate'
import { buildManifest } from './manifest.ts'

const root = join(import.meta.dirname, '..')
const outDir = join(root, 'build')
const zipPath = join(root, 'nosey-extension.zip')
// Upload limit from the Webfuse extension guide.
const MAX_FILE_BYTES = 10 * 1024 * 1024

const backendPublicUrl = process.env['BACKEND_PUBLIC_URL']
if (backendPublicUrl === undefined || backendPublicUrl === '') {
  throw new Error('BACKEND_PUBLIC_URL is not set (environment or extension/.env)')
}
const { version } = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as { version: string }
const manifest = buildManifest({ backendPublicUrl, version })

const { outputFiles } = await build({
  entryPoints: { content: join(root, 'src/content.ts'), background: join(root, 'src/background.ts') },
  outdir: outDir,
  write: false,
  bundle: true,
  format: 'iife',
  platform: 'browser',
  target: 'es2022',
  legalComments: 'none',
  minify: true,
  logLevel: 'warning',
})

const files: Record<string, Uint8Array> = {
  'manifest.json': strToU8(`${JSON.stringify(manifest, null, 2)}\n`),
  ...Object.fromEntries(outputFiles.map((output) => [basename(output.path), output.contents])),
}

rmSync(outDir, { recursive: true, force: true })
mkdirSync(outDir)
for (const [name, bytes] of Object.entries(files)) {
  if (bytes.length >= MAX_FILE_BYTES) throw new Error(`${name} is 10 MB or larger`)
  writeFileSync(join(outDir, name), bytes)
  console.log(`${name.padEnd(16)}${String(bytes.length).padStart(8)} bytes`)
}
writeFileSync(zipPath, zipSync(files, { level: 9 }))
console.log(`wrote ${zipPath}`)
