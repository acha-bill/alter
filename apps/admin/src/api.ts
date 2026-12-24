import { QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

export interface Session {
  id: string
  name: string
  email: string
  csrf: string
  expires_at: string
}
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: false, staleTime: 15_000, gcTime: 0, refetchOnWindowFocus: true },
    mutations: { retry: false, gcTime: 0 },
  },
})
export const logout = '/cdn-cgi/access/logout'
export const login = logout + '?returnTo=' + encodeURIComponent('https://admin.sayhiforme.com')

export class Problem extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}
export async function request<T>(
  path: string,
  options: { method?: string; body?: unknown; csrf?: string; signal?: AbortSignal } = {},
): Promise<T> {
  const { method = 'GET', body, signal, csrf } = options
  if (method !== 'GET' && !csrf) throw new Problem(401, 'Sign in again to continue.')
  const response = await fetch('/admin-api' + path, {
    method,
    signal,
    credentials: 'same-origin',
    cache: 'no-store',
    redirect: 'manual',
    headers: {
      Accept: 'application/json',
      ...(csrf ? { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf } : {}),
    },
    body: body == null ? undefined : JSON.stringify(body),
  })
  if (response.type === 'opaqueredirect' || response.status === 401)
    throw new Problem(401, 'Your session ended. Sign in again.')
  if (response.status === 428) throw new Problem(428, 'Confirm your identity before making this change.')
  if (response.status === 204) return undefined as T
  if (!response.headers.get('content-type')?.includes('application/json')) {
    if (response.ok || response.status === 403)
      throw new Problem(401, 'Check your administrator session and sign in again.')
    throw new Problem(response.status, 'The admin service is unavailable. Try again shortly.')
  }
  const result = await response.json()
  if (!response.ok) {
    const reason = typeof result.error === 'string' ? result.error : result.error?.message
    throw new Problem(response.status, reason || 'This request could not be completed.')
  }
  return result
}

export function useRead<T>(path: string, interval?: number) {
  return useQuery({
    queryKey: [path],
    queryFn: ({ signal }) => request<T>(path, { signal }),
    refetchInterval: interval || false,
    refetchOnWindowFocus: path !== '/world',
  })
}
export function useWrite<T = { ok: boolean }>() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (options: { path: string; method?: 'POST' | 'PUT' | 'DELETE'; body: unknown }) => {
      const auth = client.getQueryData<Session>(['/session'])
      return request<T>(options.path, { method: options.method || 'POST', body: options.body, csrf: auth?.csrf })
    },
    onSuccess: (_, action) => {
      if (action.path.endsWith('/preview')) return
      // World writes already return the new configuration, applied by the editor.
      void client.invalidateQueries({ predicate: (q) => !['/session', '/world'].includes(String(q.queryKey[0])) })
    },
  })
}

export type Page<T> = { items: T[]; limit: number; total: number; offset: number }
export type HistoryItem = { action: string; note: string; created_at: string }
export type Member = {
  id: string
  name: string
  email: string
  role: 'member' | 'moderator' | 'admin'
  status: 'active' | 'suspended'
  created_at: string
  last_seen_at: string | null
  verified: boolean
  onboarded: boolean
  agent_name: string | null
  agent_paused: boolean
  active_intents: number
  connections: number
  introductions: number
  plan: 'free' | 'premium'
  complimentary: boolean
  paid: boolean
  history?: HistoryItem[]
}
export type Report = {
  id: string
  subject_id: string | null
  subject_name: string | null
  subject_kind: string
  reason: string
  details: string
  state: string
  created_at: string
  subject_suspended: boolean
  history: HistoryItem[]
}
export type Job = { id: string; kind: string; attempts: number; failed_at: string | null; retryable: boolean }
export type Metrics = {
  registrations: number
  active_members: number
  onboarded: number
  discoveries: number
  introductions: number
  connections: number
  conversations: number
  meaningful: number
  ai_cost_usd: number
  emails_sent: number
  emails_failed: number
}
export type Overview = {
  days: number
  members: number
  active_intents: number
  open_reports: number
  failed_jobs: number
  current: Metrics
  previous: Metrics
}
export type Health = {
  database: boolean
  worker: boolean | null
  api: boolean | null
  version: string
  checked_at: string
  queued_jobs: number
  running_jobs: number
  failed_jobs: number
  jobs: Job[]
  last_activity_at: string | null
  checks: { name: string; status: 'healthy' | 'unknown' | 'degraded'; detail: string }[]
}
export type Delivery = {
  days: number
  notifications: number
  push_devices: number
  push_processed: number
  emails_sent: number
  emails_failed: number
  emails_queued: number
  emails_suppressed: number
  welcome_completed: number
  welcome_failed: number
  jobs: Job[]
  templates: { name: string; subject: string; html: string }[]
}
