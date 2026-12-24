type Options = {
  nonce: string
  /** The page was requested over HTTPS. */
  secure: boolean
  host: string
  /** Set only when Supabase Auth runs on another origin. */
  authUrl?: string
  /** Set only when uploads go straight to a bucket on another origin. */
  filesUrl?: string
  turnstile?: boolean
  development?: boolean
}

function origin(url?: string) {
  if (!url) return ''
  try {
    return new URL(url).origin
  } catch {
    return ''
  }
}

/**
 * Scripts run only with this request's nonce. PixiJS works without eval as long as the
 * World imports `pixi.js/unsafe-eval` first; it needs blob workers and blob or data images.
 */
export function contentSecurityPolicy({ nonce, secure, host, authUrl, filesUrl, turnstile, development }: Options) {
  const challenge = turnstile ? 'https://challenges.cloudflare.com' : ''
  const auth = origin(authUrl)
  const files = origin(filesUrl)
  // Older Safari versions do not treat 'self' as covering WebSockets.
  const socket = /^[a-z0-9.:[\]-]+$/i.test(host) ? `${secure ? 'wss' : 'ws'}://${host}` : ''
  const list = (...values: string[]) => [...new Set(values.filter(Boolean))].join(' ')
  return [
    "default-src 'self'",
    `script-src ${list("'self'", `'nonce-${nonce}'`, "'strict-dynamic'", challenge, development ? "'unsafe-eval'" : '')}`,
    `style-src ${development ? "'self' 'unsafe-inline'" : `'self' 'nonce-${nonce}'`}`,
    // Positions and progress are set with style attributes, which cannot load anything.
    "style-src-attr 'unsafe-inline'",
    `img-src ${list("'self'", 'data:', 'blob:', files)}`,
    "font-src 'self'",
    `connect-src ${list("'self'", 'data:', 'blob:', socket, auth, files, challenge)}`,
    "worker-src 'self' blob:",
    "manifest-src 'self'",
    "media-src 'self'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'self'",
    turnstile ? `frame-src ${challenge}` : "frame-src 'none'",
    "frame-ancestors 'none'",
    secure ? 'upgrade-insecure-requests' : '',
  ]
    .filter(Boolean)
    .join('; ')
}
