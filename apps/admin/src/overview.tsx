import { useState } from 'react'
import {
  ArrowRight,
  BellRing,
  ChevronRight,
  Flag,
  Mail,
  MessageSquareText,
  RotateCcw,
  Send,
  TriangleAlert,
} from 'lucide-react'
import { useRead, useWrite, type Delivery, type Health, type Job, type Overview } from './api'
import {
  Badge,
  Choices,
  Data,
  Empty,
  Failure,
  Heading,
  Modal,
  Panel,
  Range,
  Read,
  Stat,
  format,
  timestamp,
  useActions,
  words,
} from './ui'

function Delta({ current, previous }: { current: number; previous: number }) {
  const diff = current - previous
  return <>{diff === 0 ? 'No change' : (diff > 0 ? '+' : '−') + format(Math.abs(diff)) + ' vs previous period'}</>
}
export function Dashboard() {
  const [days, set] = useState(7)
  const stats = useRead<Overview>('/overview?days=' + days, 60_000)
  return (
    <>
      <Heading title="Overview" sub="Member activity and service performance.">
        <Range days={days} set={set} />
      </Heading>
      <Read query={stats}>
        {({ current: c, previous: p, ...data }) => {
          const rate = c.registrations ? Math.round((c.onboarded * 100) / c.registrations) + '%' : '—'
          return (
            <div className="stack">
              <section className="stats" aria-label="Highlights">
                <Stat
                  label="Total members"
                  value={data.members}
                  detail={format(data.active_intents) + ' active intents'}
                />
                <Stat
                  label="New members"
                  value={c.registrations}
                  detail={<Delta current={c.registrations} previous={p.registrations} />}
                />
                <Stat
                  label="Active members"
                  value={c.active_members}
                  detail={<Delta current={c.active_members} previous={p.active_members} />}
                />
                <Stat
                  label="Connections"
                  value={c.connections}
                  detail={<Delta current={c.connections} previous={p.connections} />}
                />
              </section>
              <div className="columns">
                <Panel
                  title="Member activity"
                  aside={
                    <a href="#/members">
                      Members
                      <ArrowRight />
                    </a>
                  }
                >
                  <Data
                    rows={[
                      ['Finished setup', c.onboarded + ' of ' + format(c.registrations) + ' new members'],
                      ['Setup completion', rate],
                      ['Discoveries', format(c.discoveries)],
                      ['Introduction requests', format(c.introductions)],
                      ['Conversations started', format(c.conversations)],
                      ['Meaningful connections', format(c.meaningful)],
                    ]}
                  />
                </Panel>
                <Panel title="Operations">
                  <a className="jump" href="#/moderation">
                    <Flag />
                    <span>Open reports</span>
                    <b>{format(data.open_reports)}</b>
                    <ChevronRight />
                  </a>
                  <a className="jump" href="#/health">
                    <TriangleAlert />
                    <span>Failed jobs</span>
                    <b>{format(data.failed_jobs)}</b>
                    <ChevronRight />
                  </a>
                  <a className="jump" href="#/notifications">
                    <Mail />
                    <span>Notification emails sent</span>
                    <b>{format(c.emails_sent)}</b>
                    <ChevronRight />
                  </a>
                  <a className="jump" href="#/notifications">
                    <BellRing />
                    <span>Failed emails</span>
                    <b>{format(c.emails_failed)}</b>
                    <ChevronRight />
                  </a>
                  <Data
                    rows={[
                      [
                        'AI cost · USD',
                        new Intl.NumberFormat('en-US', {
                          style: 'currency',
                          currency: 'USD',
                          maximumFractionDigits: 3,
                        }).format(c.ai_cost_usd),
                      ],
                    ]}
                  />
                </Panel>
              </div>
              <details className="definitions">
                <summary>How we count activity</summary>
                <p>
                  Active members used the app during this period. Conversations count new connections where both
                  people wrote. A connection becomes meaningful once each person sends three messages or both give
                  positive feedback on a shared activity.
                </p>
              </details>
              <small>
                Changes compare with the preceding {days === 1 ? '24 hours' : days + ' days'}. Member totals,
                active intents and open queues are current.
              </small>
            </div>
          )
        }}
      </Read>
    </>
  )
}
function Jobs({ jobs }: { jobs: Job[] }) {
  const { ask, feedback } = useActions()
  return (
    <Panel title="Failed jobs">
      {feedback}
      {!jobs?.length && <Empty>No failed jobs in this view.</Empty>}
      {jobs?.map((job) => (
        <div className="simple-row" key={job.id}>
          <div>
            <b>{words(job.kind)}</b>
            <small>
              Job {job.id} · {timestamp(job.failed_at)}
            </small>
          </div>
          <span>{job.attempts} attempts</span>
          {job.retryable ? (
            <button
              type="button"
              onClick={() =>
                ask({
                  title: 'Retry job',
                  description: 'Queue another attempt for ' + job.kind + ' (job ' + job.id + ').',
                  path: '/jobs/' + job.id + '/retry',
                  done: 'Job queued for another attempt.',
                })
              }
            >
              <RotateCcw />
              Retry
            </button>
          ) : (
            <Badge>Cannot retry</Badge>
          )}
        </div>
      ))}
    </Panel>
  )
}
function Availability({ up }: { up: boolean | null }) {
  return (
    <Badge kind={up === true ? 'good' : up === false ? 'bad' : 'neutral'}>
      {up === true ? 'Healthy' : up === false ? 'Unavailable' : 'Unknown'}
    </Badge>
  )
}
export function HealthPage() {
  const health = useRead<Health>('/health', 30_000)
  return (
    <>
      <Heading title="System health" sub="Checks refresh every 30 seconds while this page is open." />
      <Read query={health}>
        {(d) => (
          <div className="stack">
            <section className="stats three" aria-label="Jobs">
              <Stat label="Queued jobs" value={d.queued_jobs} />
              <Stat label="Running jobs" value={d.running_jobs} />
              <Stat label="Failed jobs" value={d.failed_jobs} />
            </section>
            <div className="columns">
              <Panel title="Services">
                <Data
                  rows={[
                    ['Database', <Availability up={d.database} />],
                    ['Worker', <Availability up={d.worker} />],
                    ['API', <Availability up={d.api} />],
                    ['Version', d.version || 'Unknown'],
                    ['Last activity', timestamp(d.last_activity_at)],
                    ['Checked', timestamp(d.checked_at)],
                  ]}
                />
              </Panel>
              <Panel title="Checks">
                {d.checks?.map((check) => (
                  <div className="simple-row" key={check.name}>
                    <div>
                      <b>{check.name}</b>
                      <small>{check.detail}</small>
                    </div>
                    <Badge
                      kind={check.status === 'healthy' ? 'good' : check.status === 'degraded' ? 'bad' : 'neutral'}
                    >
                      {words(check.status)}
                    </Badge>
                  </div>
                ))}
                {!d.checks?.length && <Empty>No additional checks reported.</Empty>}
              </Panel>
            </div>
            <Jobs jobs={d.jobs} />
          </div>
        )}
      </Read>
    </>
  )
}
export function Notifications() {
  const [days, setDays] = useState(7)
  const [editor, edit] = useState(false)
  const [preview, setPreview] = useState<Delivery['templates'][number]>()
  const { ask, feedback, setNotice } = useActions()
  const delivery = useRead<Delivery>('/notifications?days=' + days)
  return (
    <>
      <Heading title="Notifications" sub="Review delivery and manage announcements.">
        <Range days={days} set={setDays} />
      </Heading>
      {feedback}
      <Read query={delivery}>
        {(d) => (
          <div className="stack">
            <section className="stats" aria-label="Delivery totals">
              <Stat label="Inbox updates" value={d.notifications} />
              <Stat
                label="Device alerts processed"
                value={d.push_processed}
                detail={format(d.push_devices) + ' registered devices'}
              />
              <Stat label="Backup emails sent" value={d.emails_sent} />
              <Stat label="Failed emails" value={d.emails_failed} />
            </section>
            <div className="columns">
              <Panel title="Delivery details">
                <Data
                  rows={[
                    ['Queued emails', format(d.emails_queued)],
                    ['Suppressed emails', format(d.emails_suppressed)],
                    ['Welcome jobs completed', format(d.welcome_completed)],
                    ['Welcome jobs failed', format(d.welcome_failed)],
                  ]}
                />
                <small>
                  Processed alerts don’t guarantee delivery. Welcome jobs can finish without sending when email is
                  off. Backup totals exclude welcome and sign-in emails.
                </small>
              </Panel>
              <Panel title="Email previews">
                {d.templates?.map((template) => (
                  <button
                    type="button"
                    className="row-button simple-row"
                    key={template.name}
                    onClick={() => setPreview(template)}
                  >
                    <div>
                      <b>{words(template.name)}</b>
                      <small>{template.subject}</small>
                    </div>
                    <ChevronRight />
                  </button>
                ))}
                <div className="actions separated">
                  <button
                    type="button"
                    onClick={() =>
                      ask({
                        title: 'Send test notification',
                        description:
                          'Send one notification to your own inbox and follow your device and email preferences. No other member will receive it.',
                        path: '/notifications/test',
                        reason: false,
                        done: 'Test queued for your account.',
                      })
                    }
                  >
                    <BellRing />
                    Send test to me
                  </button>
                </div>
              </Panel>
            </div>
            <Panel>
              <div className="split">
                <div>
                  <h2>Announcements</h2>
                  <p>Write an update and check the audience before sending.</p>
                </div>
                <button type="button" className="primary" onClick={() => edit(true)}>
                  <MessageSquareText />
                  New announcement
                </button>
              </div>
            </Panel>
            <Jobs jobs={d.jobs} />
          </div>
        )}
      </Read>
      {preview && (
        <Modal wide title={preview.subject} close={() => setPreview(undefined)}>
          <iframe
            title="Email preview"
            sandbox=""
            referrerPolicy="no-referrer"
            srcDoc={
              '<meta http-equiv="Content-Security-Policy" content="default-src &apos;none&apos;; img-src data:; style-src &apos;unsafe-inline&apos;; base-uri &apos;none&apos;; form-action &apos;none&apos;">' +
              preview.html
            }
          />
        </Modal>
      )}
      {editor && (
        <Announcement
          close={() => edit(false)}
          done={() => {
            edit(false)
            setNotice('Announcement accepted for delivery.')
          }}
        />
      )}
    </>
  )
}
const audiences = [
  ['all', 'All members'],
  ['active', 'Active in 30 days'],
  ['premium', 'Premium'],
  ['free', 'Free'],
] as const
function Announcement({ close, done }: { close: () => void; done: () => void }) {
  const [audience, setAudience] = useState<string>('all')
  const [title, setTitle] = useState('')
  const [body, setBody] = useState('')
  const [confirm, type] = useState('')
  const preview = useWrite<{ count: number; token: string }>()
  const send = useWrite()
  const pending = preview.isPending || send.isPending
  const message = { title: title.trim(), body: body.trim(), audience }
  const ready = preview.data
  return (
    <Modal title={ready ? 'Review announcement' : 'New announcement'} close={close} busy={pending}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          if (pending) return
          if (!ready && message.title && message.body)
            preview.mutate({ path: '/notifications/preview', body: message })
          if (ready && ready.count && confirm === 'SEND')
            send.mutate(
              { path: '/notifications/announce', body: { ...message, token: ready.token, confirm } },
              { onSuccess: done },
            )
        }}
      >
        {ready ? (
          <>
            <div className="stack">
              <strong>
                {format(ready.count)} recipients · {audiences.find(([a]) => a === audience)?.[1]}
              </strong>
              <div className="sample">
                <h3>{message.title}</h3>
                <p className="wrap">{message.body}</p>
              </div>
              {ready.count > 0 ? (
                <label>
                  Type SEND to deliver this announcement
                  <input value={confirm} autoComplete="off" onChange={(e) => type(e.target.value)} />
                </label>
              ) : (
                <p>No eligible members in this audience. Edit your selection.</p>
              )}
            </div>
          </>
        ) : (
          <>
            <fieldset disabled={pending}>
              <legend>Audience</legend>
              <Choices label="Announcement audience" value={audience} options={audiences} choose={setAudience} />
            </fieldset>
            <p>
              Only verified, active accounts with setup complete and summaries on are included. Delivery follows
              each member’s notification settings.
            </p>
            <label>
              Title
              <input
                required
                disabled={pending}
                maxLength={120}
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
            </label>
            <label>
              Message
              <textarea
                required
                disabled={pending}
                rows={5}
                maxLength={500}
                value={body}
                onChange={(e) => setBody(e.target.value)}
              />
              <small>{body.length} of 500 characters</small>
            </label>
          </>
        )}
        <Failure error={send.error || preview.error} />
        <div className="actions end">
          <button
            type="button"
            disabled={pending}
            onClick={() => {
              if (ready) {
                preview.reset()
                send.reset()
                type('')
              } else close()
            }}
          >
            {ready ? 'Edit announcement' : 'Cancel'}
          </button>
          <button
            type="submit"
            className={ready ? 'danger' : 'primary'}
            disabled={
              pending ||
              (!ready && (!message.title || !message.body)) ||
              Boolean(ready && (!ready.count || confirm !== 'SEND'))
            }
          >
            {ready && <Send />}
            {pending ? 'Working…' : ready ? 'Send announcement' : 'Review audience'}
          </button>
        </div>
      </form>
    </Modal>
  )
}
