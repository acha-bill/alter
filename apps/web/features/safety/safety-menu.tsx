'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Banner, Button, ChoiceGroup, IconButton, Sheet, TextArea } from '@/components'
import { Glyph } from '@/features/connections/glyph'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { reasons, type ReportReason } from './reasons'

/** What the member is looking at. The API works out who it is about. Groups also need `profile_id`. */
export type SafetySubject = Schemas['Subject']
export type SafetyStep = 'menu' | 'block' | 'report'

/** For `blockAlso` wherever two people share a group. */
export const GROUP_BLOCK = (name: string) =>
  `You two stop sharing groups. In a group you run, ${name} is removed. In any other group, you are the one who leaves, and you lose its chat.`

type Common = {
  subject: SafetySubject
  /** The other person's first name. */
  name: string
  /** Replaces the general sentence about shared groups when the consequence is known. */
  blockAlso?: ReactNode
  /** Runs once the member closes the confirmation. */
  onDone?: (what: 'blocked' | 'reported') => void
}

/**
 * Block and report for one person. The default control is a round "more" button.
 *
 *     <SafetyMenu subject={{ kind: 'discovery', id }} name={person.first_name} />
 *
 * Blocking can remove the row or page this sits in. Where that would happen, keep the
 * state in the parent and use `SafetySheet`, so that the confirmation stays on screen.
 */
export function SafetyMenu({ trigger, ...props }: Common & { trigger?: (open: (step?: SafetyStep) => void) => ReactNode }) {
  const [step, setStep] = useState<SafetyStep>()
  return (
    <>
      {trigger ? trigger((at = 'menu') => setStep(at)) : <IconButton icon="more" label={`Block or report ${props.name}`} onClick={() => setStep('menu')} />}
      <SafetySheet {...props} step={step} onClose={() => setStep(undefined)} />
    </>
  )
}

/** The sheet on its own. Open while `step` is set. */
export function SafetySheet({ step, ...props }: Common & { step: SafetyStep | undefined; onClose: () => void }) {
  // Remounts on every opening, so nothing typed for one person is left for the next.
  return step ? <OpenSheet key={props.subject.id + (props.subject.profile_id ?? '')} {...props} start={step} /> : null
}

type Step = SafetyStep | 'blocked' | 'reported'

function OpenSheet({ subject, name, blockAlso, onDone, onClose, start }: Common & { start: SafetyStep; onClose: () => void }) {
  const client = useQueryClient()
  const [step, setStep] = useState<Step>(start)
  const [reason, setReason] = useState<ReportReason | null>(null)
  const [details, setDetails] = useState('')
  const [alsoBlock, setAlsoBlock] = useState<'yes' | 'no'>('yes')
  const [missing, setMissing] = useState<string>()

  const block = useMutation({
    mutationFn: () => call(api.POST('/v1/blocks', { body: subject })),
    onSuccess: () => setStep('blocked'),
  })
  const report = useMutation({
    mutationFn: (why: ReportReason) => call(api.POST('/v1/reports', { body: { subject, reason: why, details: details.trim(), also_block: alsoBlock === 'yes' } })),
    onSuccess: () => setStep('reported'),
  })
  const busy = block.isPending || report.isPending

  function close() {
    if (busy) return
    onClose()
    if (step !== 'blocked' && step !== 'reported') return
    // A block changes almost everything: chats, plans, groups, discoveries and notifications.
    void client.invalidateQueries()
    onDone?.(step)
  }

  function send() {
    if (!reason) return setMissing('Choose the closest reason, so the report reaches the right person.')
    if (reason === 'other' && !details.trim()) return setMissing('Say what happened, in a sentence or two.')
    setMissing(undefined)
    report.mutate(reason)
  }

  const titles: Record<Step, string> = {
    menu: `You and ${name}`, block: `Block ${name}?`, report: `Report ${name}`, blocked: `${name} is blocked`, reported: 'Your report is in',
  }
  const problem = step === 'block' ? block.error : step === 'report' ? report.error : null

  return (
    <Sheet
      open
      onClose={close}
      title={titles[step]}
      footer={
        step === 'block' ? (
          <div className="flex flex-col gap-3 sm:flex-row-reverse">
            <Button block variant="danger" busy={block.isPending} busyLabel="Blocking" onClick={() => block.mutate()}>Block {name}</Button>
            <Button block variant="secondary" disabled={busy} onClick={close}>Do not block</Button>
          </div>
        ) : step === 'report' ? (
          <Button block busy={report.isPending} busyLabel="Sending your report" next={alsoBlock === 'yes' ? `A moderator gets your report. ${name} is blocked at once.` : 'A moderator gets your report. You and they can still write to each other.'} onClick={send}>
            {alsoBlock === 'yes' ? 'Send report and block' : 'Send report'}
          </Button>
        ) : step === 'menu' ? undefined : <Button block onClick={close}>Done</Button>
      }
    >
      <div className="space-y-5">
        {step === 'menu' && (
          <>
            <Option glyph="block" title={`Block ${name}`} onClick={() => setStep('block')}>All contact stops, for you and for your agents. {name} is not told.</Option>
            <Option glyph="flag" title={`Report ${name}`} onClick={() => setStep('report')}>Tell a moderator that something was wrong. {name} is not told who reported them.</Option>
            <Danger />
          </>
        )}
        {step === 'block' && (
          <ul className="list-disc space-y-2 pl-5 marker:text-clay-400">
            <li>Your chat closes at once, and plans you have together are cancelled.</li>
            <li>Your agents never look at each other again, and neither of you is suggested to the other.</li>
            <li>{blockAlso ?? GROUP_BLOCK(name)}</li>
            <li>We do not tell {name} that you blocked them. They see what anyone sees when contact ends.</li>
            <li>You can unblock {name} in Settings, but the chat stays closed.</li>
          </ul>
        )}
        {step === 'report' && (
          <>
            <ChoiceGroup legend="What was wrong?" value={reason} onChange={setReason} options={reasons} error={!reason && missing} />
            <TextArea
              label="What happened?"
              optional={reason !== 'other'}
              hint="When and where it was, and the words they used if you remember them. We do not send your chat with the report, so anything a moderator should know has to be written here."
              maxLength={2000}
              value={details}
              onChange={(event) => setDetails(event.target.value)}
              error={reason === 'other' && missing}
            />
            <ChoiceGroup
              legend={`Block ${name} as well?`}
              value={alsoBlock}
              onChange={setAlsoBlock}
              options={[
                { value: 'yes', label: 'Yes, block them', description: 'Your chat closes now and all contact stops. They are not told.' },
                { value: 'no', label: 'No, only report', description: 'Nothing changes between you while we look at it.' },
              ]}
            />
            <Danger />
          </>
        )}
        {step === 'blocked' && (
          <>
            <p>You will not hear from {name}, and your agents will not meet. {name} has not been told.</p>
            <p className="text-bark">Changed your mind? Go to Settings, then Blocked people. Your old chat stays closed even if you unblock them.</p>
          </>
        )}
        {step === 'reported' && (
          <>
            <p>Thank you. This is what happens now:</p>
            <ol className="list-decimal space-y-2 pl-5 marker:font-bold marker:text-clay-600">
              <li>A moderator, who is a person and not an agent, reads what you wrote. They do not see your name.</li>
              <li>They can warn {name}, suspend the account, or close the report if they find no problem.</li>
              <li>We do not send you the outcome. {name} is never told who reported them.</li>
            </ol>
            {alsoBlock === 'yes' && <p>{name} is also blocked. You will not hear from them.</p>}
          </>
        )}
        {problem && <Banner tone="problem">{errorMessage(problem)}</Banner>}
      </div>
    </Sheet>
  )
}

function Option({ glyph, title, onClick, children }: { glyph: 'block' | 'flag'; title: string; onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className="flex w-full items-start gap-4 rounded-lg bg-paper p-4.5 text-left leading-snug shadow-clay ring-1 ring-ink/12 transition-transform duration-200 ease-settle hover:bg-white active:scale-[0.985]">
      <Glyph name={glyph} size={26} className="mt-0.5 text-clay-600" />
      <span><span className="block font-bold">{title}</span><span className="mt-0.5 block text-[0.9375rem] text-bark">{children}</span></span>
    </button>
  )
}

function Danger() {
  return <Banner tone="warning" title="In danger right now?">Call your local emergency number first. Reports are read by people, not watched around the clock.</Banner>
}
