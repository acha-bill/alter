import { NextResponse, type NextRequest } from 'next/server'
import { contentSecurityPolicy } from '@/lib/csp'

export function proxy(request: NextRequest) {
  const nonce = Buffer.from(crypto.randomUUID()).toString('base64')
  const secure = request.headers.get('x-forwarded-proto') === 'https'
  const policy = contentSecurityPolicy({
    nonce,
    secure,
    host: request.headers.get('x-forwarded-host') ?? request.headers.get('host') ?? '',
    authUrl: process.env.PUBLIC_AUTH_URL,
    turnstile: !!process.env.TURNSTILE_SITE_KEY && request.nextUrl.pathname === '/auth/confirm',
    filesUrl: process.env.PUBLIC_FILES_URL,
    development: process.env.NODE_ENV === 'development',
  })
  const headers = new Headers(request.headers)
  headers.set('x-nonce', nonce)
  headers.set('content-security-policy', policy)
  const response = NextResponse.next({ request: { headers } })
  response.headers.set('content-security-policy', policy)
  if (secure) response.headers.set('strict-transport-security', 'max-age=31536000; includeSubDomains')
  return response
}

export const config = {
  matcher: ['/((?!_next/static|_next/image|art/|healthz|manifest\\.webmanifest|config\\.json|sw\\.js|offline\\.html|favicon\\.ico).*)'],
}
