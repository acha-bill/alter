import { publicConfig } from '@/lib/config'

export const dynamic = 'force-dynamic'

export function GET() {
  const headers = { 'cache-control': 'no-store' }
  try {
    return Response.json(publicConfig(process.env), { headers })
  } catch {
    return Response.json({ error: 'Sign-in is not configured.' }, { status: 503, headers })
  }
}
