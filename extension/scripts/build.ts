import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { parseEnv } from 'node:util'
import { build } from 'esbuild'
import { zipSync } from 'fflate'
import { buildManifest } from './manifest.ts'

const root = join(import.meta.dirname, '..')
const outDir = join(root, 'build')
const zipPath = join(root, 'nosey-extension.zip')
// Upload limit from the Webfuse extension guide.
const MAX_FILE_BYTES = 10 * 1024 * 1024

// extension/.env also holds the Space key. Only BACKEND_PUBLIC_URL is read from it.
function backendPublicUrl(): string {
  const fromEnv = process.env['BACKEND_PUBLIC_URL']
  if (fromEnv !== undefined && fromEnv !== '') return fromEnv
  const envFile = join(root, '.env')
  const fromFile = existsSync(envFile) ? parseEnv(readFileSync(envFile, 'utf8'))['BACKEND_PUBLIC_URL'] : undefined
  if (fromFile === undefined || fromFile === '') throw new Error('BACKEND_PUBLIC_URL is not set (environment or extension/.env)')
  return fromFile
}

function packageVersion(): string {
  const pkg = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8')) as { version?: unknown }
  if (typeof pkg.version !== 'string') throw new Error('package.json has no version')
  return pkg.version
}

function zipBuild(): void {
  const files: Record<string, Uint8Array> = {}
  for (const name of readdirSync(outDir).sort()) {
    if (name.startsWith('.')) continue
    const path = join(outDir, name)
    if (!statSync(path).isFile()) throw new Error(`unexpected entry in build/: ${name}`)
    const bytes = readFileSync(path)
    if (bytes.length >= MAX_FILE_BYTES) throw new Error(`${name} is 10 MB or larger`)
    files[name] = bytes
  }
  writeFileSync(zipPath, zipSync(files, { level: 9 }))
}

async function main(): Promise<void> {
  const manifest = buildManifest({ backendPublicUrl: backendPublicUrl(), version: packageVersion() })
  rmSync(outDir, { recursive: true, force: true })
  mkdirSync(outDir)
  await build({
    entryPoints: { content: join(root, 'src/content.ts'), background: join(root, 'src/background.ts') },
    outdir: outDir,
    bundle: true,
    format: 'iife',
    splitting: false,
    platform: 'browser',
    target: 'es2022',
    legalComments: 'none',
    minify: true,
    logLevel: 'warning',
  })
  writeFileSync(join(outDir, 'manifest.json'), `${JSON.stringify(manifest, null, 2)}\n`)
  zipBuild()
  console.log(JSON.stringify(manifest, null, 2))
  console.log(`wrote ${zipPath}`)
}

await main()
