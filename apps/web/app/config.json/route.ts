import { publicConfig } from '@/lib/config'

export const dynamic = 'force-dynamic'

export function GET() {
  return Response.json(publicConfig(process.env), { headers: { 'cache-control': 'no-store' } })
}
