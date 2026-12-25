'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'next/navigation'
import { Suspense, useRef, useState } from 'react'
import { Button, ButtonLink, cx, EmptyState, ErrorState, Loading, Tabs, useToast } from '@/components'
import { useMemories } from '@/features/memories/data'
import { InterestsPanel } from '@/features/memories/interests-panel'
import { MemorySheet } from '@/features/memories/memory-sheet'
import { activityTitle, isOut } from '@/features/world/copy'
import { useWorldState } from '@/features/world/use-world'
import { RequestsPanel, useRequests } from '@/features/memories/requests-panel'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { useRealtimeEvent } from '@/lib/realtime/provider'
import { useTypingFrame } from '@/lib/use-typing-frame'
import { useArrivalContext } from './arrival-context'
import { ConversationPanel } from './conversation'
import { useAgent, useCatalog, type Agent } from './data'
import { useDraft } from './draft'
import { HomeStage } from './home-stage'
import { LookTab, type Edit } from './look-tab'
import { useMoment } from './puppet'
import { useConversation } from './use-conversation'

const tabs = ['talk', 'interests', 'requests', 'look'] as const
type TabId = (typeof tabs)[number]
const isTab = (value: string | null): value is TabId => tabs.includes(value as TabId)

const waiting = <Loading label="Opening your agent’s home" className="grid flex-1 place-content-center py-24" />

export function AgentScreen() {
  const agent = useAgent()
  if (agent.data) return <Suspense fallback={waiting}><Home key={agent.data.id} agent={agent.data} /></Suspense>
  if (agent.isError) return <div className="grid flex-1 place-content-center px-5"><h1 className="sr-only">Your agent</h1><ErrorState error={agent.error} onRetry={() => void agent.refetch()} /></div>
  if (agent.data === null) {
    return (
      <div className="grid flex-1 place-content-center px-5">
        <h1 className="sr-only">Your agent</h1>
        <EmptyState title="You have no agent yet" action={<ButtonLink href="/onboarding">Set up your agent</ButtonLink>}>Choose its personality, look and name first.</EmptyState>
      </div>
    )
  }
  return waiting
}

function Home({ agent }: { agent: Agent }) {
  const params = useSearchParams()
  const client = useQueryClient()
  const wanted = params.get('tab')
  const tab: TabId = wanted === 'memories' ? 'interests' : isTab(wanted) ? wanted : 'talk'
  const open = (next: TabId) => window.history.pushState(null, '', next === 'talk' ? '/agent' : `/agent?tab=${next}`)
  const [detail, setDetail] = useState<string>()
  const opened = detail ?? params.get('memory')
  const closeDetail = () => {
    setDetail(undefined)
    if (params.has('memory')) window.history.replaceState(null, '', '/agent?tab=interests')
  }
  const talk = useConversation(agent.id)
  const { context, about } = useArrivalContext(params, agent.name, talk.text, talk.setText)
  const addInterest = () => {
    if (!talk.text.trim() && !talk.outgoing) talk.setText('I enjoy ')
    open('talk')
    requestAnimationFrame(() => document.getElementById('to-agent')?.focus())
  }
  const requests = useRequests()
  const [edit, setEdit] = useDraft<Edit>(`${agent.id}.look`)
  // Another device, or the agent itself when asked in chat, may have changed these.
  useRealtimeEvent('me.updated', () => {
    void client.invalidateQueries({ queryKey: keys.agent, exact: true })
    void client.invalidateQueries({ queryKey: keys.memories })
  })
  const pending = requests.data?.items.filter(({ state }) => state === 'pending').length ?? 0
  const frame = useRef<HTMLDivElement>(null)
  const typing = useTypingFrame(frame, tab === 'talk')

  return (
    <div
      ref={frame}
      data-typing={typing || undefined}
      className={cx(
        'group/home flex min-w-0 flex-1 flex-col lg:grid lg:grid-cols-[minmax(21rem,5fr)_7fr]',
        tab === 'talk' && 'max-lg:h-[calc(100dvh-var(--shell-top)-var(--shell-bottom))] max-lg:flex-none',
        // While someone types on a phone, the conversation has all the room there is.
        typing ? 'fixed inset-x-0 z-40 bg-cream [container-type:size]' : tab === 'talk' && 'max-lg:min-h-fit',
      )}
    >
      <Room agent={agent} preview={tab === 'look' ? edit : null} speaking={talk.fresh} small={tab === 'talk'} pinned={tab === 'look'} />
      <Tabs
        label={`${agent.name}’s home`}
        value={tab}
        onChange={(next) => open(next)}
        className={cx(
          'flex min-h-0 min-w-0 flex-1 flex-col lg:h-dvh [&>[role=tablist]]:mx-5 [&>[role=tablist]]:shrink-0 [&>[role=tablist]]:gap-x-4 max-[23rem]:[&>[role=tablist]]:gap-x-3 max-[23rem]:[&>[role=tablist]]:text-[0.9375rem] sm:[&>[role=tablist]]:mx-8 sm:[&>[role=tablist]]:gap-x-7 lg:[&>[role=tablist]]:pt-6',
          '[&>[role=tabpanel]]:min-h-0 [&>[role=tabpanel]]:flex-1',
          tab === 'talk' ? '[&>[role=tabpanel]]:flex [&>[role=tabpanel]]:flex-col [&>[role=tabpanel]]:p-0' : 'lg:[&>[role=tabpanel]]:overflow-y-auto',
        )}
        tabs={[
          { value: 'talk', label: 'Talk', panel: <ConversationPanel agent={agent} talk={talk} asked={pending} context={context} about={about} onContextDone={() => params.size && window.history.replaceState(null, '', '/agent')} onMemory={setDetail} /> },
          { value: 'interests', label: 'Interests', panel: <InterestsPanel agentName={agent.name} onEdit={setDetail} onAdd={addInterest} /> },
          { value: 'requests', label: 'Requests', count: pending, panel: <RequestsPanel agent={agent} /> },
          { value: 'look', label: 'Look', panel: <LookTab agent={agent} edit={edit} onEdit={setEdit} /> },
        ]}
      />
      {opened && <EditDetail key={opened} id={opened} agentName={agent.name} onClose={closeDetail} />}
    </div>
  )
}

function EditDetail({ id, agentName, onClose }: { id: string; agentName: string; onClose: () => void }) {
  const { data: me } = useMe()
  const details = useMemories()
  const item = details.data?.items.find((item) => item.id === id)
  return item ? <MemorySheet memory={item} agentName={agentName} you={me?.first_name ?? 'you'} onClose={onClose} /> : null
}

/** The agent at home, what it is doing now, and the one switch that stops everything. */
function Room({ agent, preview, speaking, small, pinned }: { agent: Agent; preview: Edit | null; speaking?: string; small: boolean; pinned: boolean }) {
  const { data: catalog } = useCatalog()
  const world = useWorldState()
  const client = useQueryClient()
  const toast = useToast()
  const [reply] = useState(speaking) // what had been said before this page opened
  const toggle = useMutation({
    mutationFn: () => call(agent.paused ? api.POST('/v1/agent/resume') : api.POST('/v1/agent/pause')),
    onSuccess: (next) => {
      client.setQueryData(keys.agent, next)
      for (const queryKey of [keys.world, keys.intentions]) void client.invalidateQueries({ queryKey })
      toast({ tone: 'done', message: next.paused ? `${next.name} is paused. Other members don’t see it on the map, and it looks for nobody until you resume it.` : `${next.name} is looking again.` })
    },
    onError: (error) => toast({ tone: 'problem', message: `${agent.name} was not ${agent.paused ? 'resumed' : 'paused'}. ${errorMessage(error)}` }),
  })
  const moment = useMoment(speaking ?? 'arrived', speaking && speaking !== reply ? 'talk' : 'greet', 2800, agent.paused ? 'rest' : 'idle')
  const look = preview ?? agent
  const away = !agent.paused && world.data && isOut(world.data)
  const doing = agent.paused ? 'Resting. It is not looking for anyone.'
    : world.data ? away ? world.data.activity.text : activityTitle(world.data)
      : world.isError ? 'We could not check what it is doing.' : 'Checking what it is doing'
  const { data: me } = useMe()
  return (
    <section
      aria-label={`${agent.name} at home`}
      className={cx(
        'relative shrink-0 overflow-hidden group-data-typing/home:hidden max-lg:mx-3 max-lg:mb-1 max-lg:rounded-lg lg:sticky lg:top-0 lg:h-dvh',
        small ? 'h-[clamp(11rem,25dvh,14rem)] max-lg:[@media(max-height:700px)]:h-37' : 'h-[clamp(11rem,28dvh,15rem)]',
        pinned && 'max-lg:sticky max-lg:top-2 max-lg:z-20 max-lg:shadow-lift',
      )}
    >
      <HomeStage aside="left" avatar={look.avatar_id} accent={look.accent} motion={preview ? 'idle' : moment} scale={0.74} alt={`${agent.name}: ${catalog?.avatars.find(({ id }) => id === look.avatar_id)?.description ?? 'your agent'}`}>
        <div className="relative flex flex-col items-start rounded-md bg-paper/95 shadow-lift max-lg:absolute max-lg:top-2.5 max-lg:right-2.5 max-lg:max-h-[calc(100%-1.25rem)] max-lg:w-[57%] max-lg:overflow-y-auto max-lg:p-3 lg:mx-auto lg:mb-8 lg:max-h-[55%] lg:w-[calc(100%-4rem)] lg:max-w-md lg:overflow-y-auto lg:rounded-lg lg:p-6">
          <h1 className="display max-w-full text-[1.375rem] break-words lg:text-[2.5rem]">{agent.name}</h1>
          <p role="status" className={cx(small && 'max-lg:[@media(max-height:700px)]:line-clamp-1', 'mt-1 shrink-0 text-[0.9375rem] leading-snug lg:mt-2 lg:text-[1.0625rem]')}>{doing}</p>
          <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 lg:mt-4">
            <Button variant={agent.paused ? 'primary' : 'quiet'} icon={agent.paused ? undefined : 'pause'} className={cx('max-w-full max-lg:text-[0.9375rem] max-[23rem]:text-[0.875rem]', !agent.paused && '-ml-3 gap-1.5! px-3! whitespace-nowrap text-bark [&_svg]:shrink-0')} busy={toggle.isPending} busyLabel={agent.paused ? 'Resuming' : 'Pausing'} onClick={() => toggle.mutate()}>{agent.paused ? 'Resume looking' : 'Pause all looking'}</Button>
            {away && <ButtonLink href="/world" variant="quiet" className="max-lg:hidden">See it in the World</ButtonLink>}
          </div>
          <p className="mt-3 text-[0.9375rem] leading-snug text-bark max-lg:hidden">
            {agent.paused ? 'Resuming continues every search that was running.' : 'Pausing stops all searching and contact with other agents at once. Your chats with people keep working.'}
            {me?.unread.approvals ? ` It needs ${me.unread.approvals === 1 ? 'an answer' : `${me.unread.approvals} answers`} from you under Requests.` : ''}
          </p>
        </div>
      </HomeStage>
    </section>
  )
}
