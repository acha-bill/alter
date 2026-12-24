import type { Metadata } from 'next'
import { SettingsSectionScreen } from '@/features/settings/settings-section-screen'

export const metadata: Metadata = { title: 'Settings' }

export default async function Page({ params }: PageProps<'/settings/[section]'>) {
  return <SettingsSectionScreen section={(await params).section} googleOnly={process.env.GOOGLE_ONLY === 'true'} />
}
