'use client'

import { useState } from 'react'
import { Button } from '@/components'
import { useSession } from '@/lib/auth/session'

/** The member guard notices the ended session and shows the sign-in page. */
export function SignOutButton() {
  const { signOut } = useSession()
  const [busy, setBusy] = useState(false)
  return (
    <Button
      variant="secondary"
      busy={busy}
      busyLabel="Signing out"
      next="Signs you out on this device only. Your agent keeps working."
      onClick={() => {
        setBusy(true)
        void signOut().finally(() => setBusy(false))
      }}
    >
      Sign out
    </Button>
  )
}
