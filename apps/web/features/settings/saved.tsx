'use client'

import { Banner, Button, Icon } from '@/components'
import { errorMessage } from '@/lib/api/errors'

type Save = { isPending: boolean; isSuccess: boolean; isError: boolean; error: unknown }

/** Says whether the last change was kept. Every setting shows one, close to what was changed. */
export function Saved({ save, children = 'Saved.', onRetry }: { save: Save; children?: string; onRetry?: () => void }) {
  return (
    <>
      <p role="status" className="min-h-6 text-[0.9375rem] font-bold text-moss-700">
        {save.isPending ? 'Saving' : save.isSuccess && <span className="inline-flex animate-rise items-start gap-1.5"><Icon name="check" size={20} className="mt-0.5 shrink-0" />{children}</span>}
      </p>
      {save.isError && <Banner tone="problem" title="This was not saved" action={onRetry && <Button variant="secondary" onClick={onRetry}>Try again</Button>}>{errorMessage(save.error)}</Banner>}
    </>
  )
}
