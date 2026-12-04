export function withoutFragment(url: string): string {
  return url.split('#', 1)[0] ?? url
}

// maxLength of url and form.action in backend/openapi.json. The backend refuses a longer one, and the event is lost.
export const MAX_URL_LENGTH = 2048

const UUID = '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'
const ID_LIKE = [/^[0-9]+$/, /^[0-9a-f]{8,}$/i, new RegExp(`^(?:urn:uuid:)?${UUID}$`, 'i'), new RegExp(`^\\{${UUID}\\}$`, 'i')]
const TOKEN_LIKE = /^[A-Za-z0-9_-]{16,}$/

// The same rule as isIDLike in backend/internal/events/url.go. packages/api/url-cases.json holds the cases that
// both must pass.
function isIdLike(segment: string): boolean {
  let text = segment
  try {
    text = decodeURIComponent(segment)
  } catch {
    // Not valid percent-encoding: check the segment as it is.
  }
  return ID_LIKE.some((pattern) => pattern.test(text)) || (TOKEN_LIKE.test(text) && /[A-Za-z]/.test(text) && /[0-9]/.test(text))
}

/**
 * The address that leaves the page: origin and path, with `:id` for each id-like segment. The query string and the
 * fragment can hold secrets, and so can an id in the path. An address over MAX_URL_LENGTH is cut. Returns null for a URL that is not http or https: the
 * backend takes no other (BACKEND.md, Event rules).
 */
export function redactUrl(url: string): string | null {
  const parsed = URL.parse(url)
  if (parsed === null || (parsed.protocol !== 'http:' && parsed.protocol !== 'https:')) return null
  const path = parsed.pathname.split('/').map((segment) => (isIdLike(segment) ? ':id' : segment))
  // A cut can split a percent escape, and the backend refuses a URL that ends in half of one.
  return (parsed.origin + path.join('/')).slice(0, MAX_URL_LENGTH).replace(/%[0-9A-Fa-f]?$/, '')
}
