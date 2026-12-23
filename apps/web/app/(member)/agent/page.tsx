import type { Metadata } from 'next'
import { AgentScreen } from '@/features/agent/agent-screen'

export const metadata: Metadata = { title: 'Agent' }

export default function Page() {
  return <AgentScreen />
}
