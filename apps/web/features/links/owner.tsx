import { Avatar, cx, TestMemberBadge } from '@/components'
import type { LinkPage } from './api'

/** Whose goal this is about, in the words they approved. */
export function OwnerGoal({ page, className }: { page: LinkPage; className?: string }) {
  const { agent, first_name, state, text } = page
  return (
    <div className={cx('flex items-center gap-3 rounded-lg bg-moss-50 px-4 py-3 leading-snug ring-1 ring-ink/10', className)}>
      <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={48} />
      <p className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        {state === 'open' ? <><strong>{first_name}</strong> is looking for {text}.</> : <><strong>{first_name}</strong> has paused this goal for now. Your agent waits until it’s back.</>}
        {page.test_member && <TestMemberBadge className="ml-2" />}
      </p>
    </div>
  )
}
