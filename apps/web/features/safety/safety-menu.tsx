'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, Sheet, TextArea } from '@/components'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { reasons, type ReportReason } from './reasons'

export type SafetySubject = Schemas['Subject']

type Props = {
  subject: SafetySubject
  name: string
  onClose: () => void
}

/** Render only while open so each report starts with a fresh form. */
export function SafetySheet({ subject, name, onClose }: Props) {
  const [reason, setReason] = useState<ReportReason | null>(null)
  const [details, setDetails] = useState('')
  const [missing, setMissing] = useState<string>()
  const report = useMutation({
    mutationFn: (why: ReportReason) => call(api.POST('/v1/reports', { body: { subject, reason: why, details: details.trim() } })),
  })

  function send() {
    if (!reason) return setMissing('Choose the closest reason, so the report reaches the right person.')
    if (reason === 'other' && !details.trim()) return setMissing('Say what happened, in a sentence or two.')
    setMissing(undefined)
    report.mutate(reason)
  }

  return (
    <Sheet
      open
      onClose={() => { if (!report.isPending) onClose() }}
      title={report.isSuccess ? 'Your report is in' : `Report ${name}`}
      footer={report.isSuccess ? <Button block onClick={onClose}>Done</Button> : (
        <Button block busy={report.isPending} busyLabel="Sending your report" next="A moderator will review your report. Reporting doesn’t end contact." onClick={send}>
          Send report
        </Button>
      )}
    >
      {report.isSuccess ? (
        <div className="space-y-4">
          <p>A moderator will read what you wrote without seeing your name. {name} won’t be told who reported them.</p>
          <p>The moderator can warn {name}, suspend the account or close the report. We keep the outcome private.</p>
        </div>
      ) : (
        <div className="space-y-5">
          <ChoiceGroup legend="What was wrong?" value={reason} onChange={setReason} options={reasons} error={!reason && missing} />
          <TextArea
            label="What happened?"
            optional={reason !== 'other'}
            hint="Include when and where it happened. Your chat isn’t attached, so include any words you want the moderator to see."
            maxLength={2000}
            value={details}
            onChange={(event) => setDetails(event.target.value)}
            error={reason === 'other' && missing}
          />
          {report.error && <Banner tone="problem">{errorMessage(report.error)}</Banner>}
          <Banner tone="warning" title="In danger right now?">Call your local emergency number first. Moderators don’t monitor reports around the clock.</Banner>
        </div>
      )}
    </Sheet>
  )
}
