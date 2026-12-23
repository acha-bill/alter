import type { Metadata } from 'next'
import { ConversationScreen } from '@/features/chats/conversation-screen'

export const metadata: Metadata = { title: 'Conversation' }

export default async function Page({ params }: PageProps<'/chats/[id]'>) {
  return <ConversationScreen id={(await params).id} />
}
