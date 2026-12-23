import type { Metadata } from 'next'
import { ChatsScreen } from '@/features/chats/chats-screen'

export const metadata: Metadata = { title: 'Chats' }

export default function Page() {
  return <ChatsScreen />
}
