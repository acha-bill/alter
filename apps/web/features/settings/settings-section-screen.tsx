'use client'

import { notFound } from 'next/navigation'
import type { ComponentType } from 'react'
import { ErrorState, Loading, Skeleton } from '@/components'
import { useMe, type Me } from '@/lib/me'
import { Area } from './area'
import { Blocked } from './blocked'
import { Data } from './data'
import { DeleteAccount } from './delete-account'
import { Devices } from './devices'
import { Discoverability } from './discoverability'
import { NotificationSettings } from './notification-settings'
import { Profile } from './profile'
import { Social } from './social'
import { Sharing } from './sharing'
import { type Section, SettingsLayout } from './sections'

const pages: Record<Section, { title: string; intro?: string; Body: ComponentType<{ me: Me; googleOnly: boolean }> }> = {
  profile: { title: 'Name and photo', Body: Profile },
  area: { title: 'My location', Body: Area },
  sharing: { title: 'What I share', Body: Sharing },
  social: { title: 'Social behaviour', Body: Social },
  discoverability: { title: 'Being found', Body: Discoverability },
  notifications: { title: 'Notifications', intro: 'Changes are saved as you make them.', Body: NotificationSettings },
  blocked: { title: 'Blocked people', Body: Blocked },
  data: { title: 'Download my data', Body: Data },
  devices: { title: 'Sign-in and devices', Body: Devices },
  delete: { title: 'Delete my account', Body: DeleteAccount },
}

export function SettingsSectionScreen({ section, googleOnly }: { section: string; googleOnly: boolean }) {
  const me = useMe()
  if (!Object.hasOwn(pages, section)) notFound()
  const { title, intro, Body } = pages[section as Section]
  return (
    <SettingsLayout current={section as Section} title={title} intro={intro}>
      {me.data ? <Body me={me.data} googleOnly={googleOnly} /> : me.isError ? <ErrorState error={me.error} onRetry={() => void me.refetch()} /> : <Loading className="space-y-4"><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading>}
    </SettingsLayout>
  )
}
