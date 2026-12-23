import type { Metadata } from 'next'
import { EditIntentionScreen } from '@/features/intentions/edit-intention'

export const metadata: Metadata = { title: 'Change an intention' }

export default async function Page({ params }: PageProps<'/intentions/[id]/edit'>) {
  return <EditIntentionScreen id={(await params).id} />
}
