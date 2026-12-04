export function withoutFragment(url: string): string {
  return url.split('#', 1)[0] ?? url
}

/** The backend takes http and https URLs only (BACKEND.md, Ingest body). */
export function isHttpUrl(url: string): boolean {
  const protocol = URL.parse(url)?.protocol
  return protocol === 'http:' || protocol === 'https:'
}
