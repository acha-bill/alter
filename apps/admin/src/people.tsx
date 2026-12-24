import { useState } from 'react'
import { ArrowRight, Check, ChevronRight, Search, ShieldPlus } from 'lucide-react'
import { useRead, type Session, type HistoryItem, type Member, type Report, type Page } from './api'
import {
  Badge,
  Choices,
  Data,
  Empty,
  Heading,
  Modal,
  Pagination,
  Panel,
  Read,
  timestamp,
  useActions,
  words,
} from './ui'

function History({ items }: { items?: HistoryItem[] }) {
  return (
    <section>
      <h3>History</h3>
      {!items?.length ? (
        <p>No actions recorded.</p>
      ) : (
        <ol className="history">
          {items.map((item, i) => (
            <li key={i}>
              <b>{words(item.action)}</b> <small>{timestamp(item.created_at)}</small>
              {item.note && <p>{item.note}</p>}
            </li>
          ))}
        </ol>
      )}
    </section>
  )
}
function Identity({ name, email }: { name: string; email: string }) {
  return (
    <div className="identity">
      <b>{name || 'Unnamed member'}</b>
      <small>{email}</small>
    </div>
  )
}
function SearchForm({
  apply,
  placeholder = 'Name, email, agent or ID',
}: {
  apply: (q: string) => void
  placeholder?: string
}) {
  const [query, type] = useState('')
  return (
    <form
      className="search"
      role="search"
      onSubmit={(e) => {
        e.preventDefault()
        apply(query.trim())
      }}
    >
      <input
        type="search"
        value={query}
        onChange={(e) => {
          type(e.target.value)
          if (!e.target.value) apply('')
        }}
        placeholder={placeholder}
        aria-label="Find member"
        maxLength={200}
      />
      <button type="submit">
        <Search />
        Search
      </button>
    </form>
  )
}
export function Members() {
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('all')
  const [plan, setPlan] = useState('all')
  const [offset, go] = useState(0)
  const [chosen, choose] = useState<string>()
  const members = useRead<Page<Member>>(
    '/members?' + new URLSearchParams({ q: search, status, plan, offset: String(offset) }),
  )
  return (
    <>
      <Heading title="Members" sub="Find an account, check status or review access." />
      <Panel>
        <div className="filters">
          <SearchForm
            apply={(q) => {
              setSearch(q)
              go(0)
            }}
          />
          <Choices
            label="Account status"
            value={status}
            choose={(val) => {
              setStatus(val)
              go(0)
            }}
            options={[
              ['all', 'Any status'],
              ['active', 'Active'],
              ['suspended', 'Suspended'],
            ]}
          />
          <Choices
            label="Plan"
            value={plan}
            choose={(val) => {
              setPlan(val)
              go(0)
            }}
            options={[
              ['all', 'Any plan'],
              ['free', 'Free'],
              ['premium', 'Premium'],
            ]}
          />
        </div>
        <Read query={members}>
          {(page) => (
            <>
              <div className="list-head member-grid">
                <span>Member · {page.total}</span>
                <span>Plan</span>
                <span>Status</span>
                <span>Last seen</span>
                <span />
              </div>
              {!page.items?.length && <Empty>No matching members.</Empty>}
              {page.items?.map((member) => (
                <button
                  type="button"
                  className="row-button member-grid"
                  key={member.id}
                  onClick={() => choose(member.id)}
                >
                  <Identity name={member.name} email={member.email} />
                  <span>{words(member.plan)}</span>
                  <Badge kind={member.status === 'active' ? 'good' : 'bad'}>{words(member.status)}</Badge>
                  <small>{timestamp(member.last_seen_at)}</small>
                  <ChevronRight className="chevron" />
                </button>
              ))}
              <Pagination {...page} go={go} />
            </>
          )}
        </Read>
      </Panel>
      {chosen && <MemberView id={chosen} close={() => choose(undefined)} />}
    </>
  )
}
function MemberView({ id, close }: { id: string; close: () => void }) {
  const member = useRead<Member>('/members/' + id)
  const { ask, feedback } = useActions()
  return (
    <Modal title="Member details" close={close} wide>
      {feedback}
      <Read query={member}>
        {(m) => {
          const action = (key: string, title: string, description: string, harmful = false) => (
            <button
              type="button"
              className={harmful ? 'warning' : ''}
              onClick={() =>
                ask({
                  title,
                  description: (
                    <>
                      <strong>{m.email}</strong>
                      <p>{description}</p>
                    </>
                  ),
                  path: '/members/' + id + '/actions',
                  body: { action: key },
                  harmful,
                  ...(key === 'delete' ? { confirm: m.email, done: 'Account deletion requested.' } : {}),
                })
              }
            >
              {title}
            </button>
          )
          return (
            <div className="stack">
              <div className="split">
                <Identity name={m.name} email={m.email} />
                <Badge kind={m.status === 'active' ? 'good' : 'bad'}>{words(m.status)}</Badge>
              </div>
              <Data
                rows={[
                  ['Member ID', m.id],
                  ['Role', words(m.role)],
                  ['Email', m.verified ? 'Verified' : 'Unverified'],
                  ['Signed up', timestamp(m.created_at)],
                  ['Last seen', timestamp(m.last_seen_at)],
                  ['Setup', m.onboarded ? 'Complete' : 'In progress'],
                  ['Plan', m.complimentary ? 'Complimentary Premium' : words(m.plan)],
                  ['Agent', m.agent_name ? m.agent_name + (m.agent_paused ? ' · Paused' : ' · Active') : 'None'],
                  ['Active intents', m.active_intents],
                  ['Introductions', m.introductions],
                  ['Connections', m.connections],
                ]}
              />
              {m.role === 'admin' ? (
                <p>
                  Manage administrative access in <a href="#/admins">Administrators</a>.
                </p>
              ) : (
                <section>
                  <h3>Account controls</h3>
                  <div className="actions">
                    {m.status === 'suspended'
                      ? action('restore', 'Restore account', 'Allow this member to use the app again.')
                      : action(
                          'suspend',
                          'Suspend account',
                          'Stop this member from using the app until reinstated.',
                          true,
                        )}
                    {m.agent_name &&
                      (m.agent_paused
                        ? action('resume', 'Resume agent', 'Allow this agent to search again.')
                        : action('pause', 'Pause agent', 'Stop this agent from exploring until resumed.'))}
                    {m.role === 'moderator'
                      ? action(
                          'revoke_moderator',
                          'Remove moderator',
                          'Remove access to the moderation queue.',
                          true,
                        )
                      : action(
                          'grant_moderator',
                          'Make moderator',
                          'Allow this member to review reports and take moderation actions.',
                        )}
                    {!m.paid &&
                      (m.complimentary
                        ? action(
                            'revoke_premium',
                            'Remove Premium',
                            'Remove complimentary access. Free limits apply.',
                            true,
                          )
                        : action(
                            'grant_premium',
                            'Grant Premium',
                            'Give this member complimentary Premium access without charging them.',
                          ))}
                    {!m.paid &&
                      action(
                        'delete',
                        'Delete account',
                        'This starts permanent account deletion. It cannot be undone.',
                        true,
                      )}
                  </div>
                  {m.paid && <small>Plan changes and deletion are unavailable for a paid subscription.</small>}
                </section>
              )}
              <History items={m.history} />
            </div>
          )
        }}
      </Read>
    </Modal>
  )
}
export function Reports() {
  const [state, setState] = useState('open')
  const [offset, go] = useState(0)
  const [id, choose] = useState<string>()
  const { ask, feedback } = useActions()
  const list = useRead<Page<Report>>('/reports?state=' + state + '&offset=' + offset)
  return (
    <>
      <Heading title="Moderation" sub="Review submitted reports and record each decision." />
      {feedback}
      <Panel>
        <Choices
          label="Report state"
          value={state}
          choose={(v) => {
            setState(v)
            go(0)
          }}
          options={[
            ['open', 'Open'],
            ['reviewing', 'Reviewing'],
            ['actioned', 'Actioned'],
            ['dismissed', 'Dismissed'],
            ['all', 'All'],
          ]}
        />
        <Read query={list}>
          {(page) => {
            const selected = page.items?.find((item) => item.id === id)
            const act = (key: string, title: string, description: string, harmful = false) => (
              <button
                type="button"
                className={harmful ? 'warning' : ''}
                onClick={() =>
                  ask({
                    title,
                    path: '/reports/' + id + '/actions',
                    body: { action: key },
                    reason: 'note',
                    harmful,
                    description: (
                      <>
                        <b>{selected?.subject_name || 'Reported subject'}</b>
                        <p>{description}</p>
                      </>
                    ),
                    done: 'Decision recorded.',
                  })
                }
              >
                {title}
              </button>
            )
            return (
              <>
                {!page.items?.length && <Empty>No reports in this view.</Empty>}
                {page.items?.map((r) => (
                  <button type="button" className="row-button simple-row" key={r.id} onClick={() => choose(r.id)}>
                    <div>
                      <b>{words(r.reason)}</b>
                      <small>
                        {words(r.subject_kind)} · {r.subject_name || 'Name unavailable'} ·{' '}
                        {timestamp(r.created_at)}
                      </small>
                    </div>
                    <Badge kind={r.state === 'open' ? 'wait' : 'neutral'}>{words(r.state)}</Badge>
                    <ChevronRight />
                  </button>
                ))}
                <Pagination {...page} go={go} />
                {selected && (
                  <Modal title="Report details" close={() => choose(undefined)}>
                    <div className="stack">
                      <Data
                        rows={[
                          ['Report', selected.id],
                          ['Reported', timestamp(selected.created_at)],
                          ['Subject', selected.subject_name || words(selected.subject_kind)],
                          ['Reason', words(selected.reason)],
                          ['Status', words(selected.state)],
                        ]}
                      />
                      <section>
                        <h3>Submitted details</h3>
                        <p className="wrap">{selected.details || 'No additional details.'}</p>
                      </section>
                      <div className="actions">
                        {selected.state === 'open' &&
                          act('review', 'Start review', 'Move this report into review.')}
                        {['open', 'reviewing'].includes(selected.state) && (
                          <>
                            {act('dismiss', 'Dismiss report', 'Close the report without taking action.')}
                            {selected.subject_id && !selected.subject_suspended && (
                              <>
                                {act(
                                  'warn',
                                  'Warn member',
                                  'Send a standard conduct warning and close the report. Your note stays private.',
                                )}
                                {act(
                                  'suspend',
                                  'Suspend member',
                                  'Restrict this member’s account and resolve the report.',
                                  true,
                                )}
                              </>
                            )}
                          </>
                        )}
                        {selected.subject_id &&
                          selected.subject_suspended &&
                          selected.state !== 'dismissed' &&
                          act('reinstate', 'Reinstate member', 'Restore access to this account.')}
                      </div>
                      <History items={selected.history} />
                    </div>
                  </Modal>
                )}
              </>
            )
          }}
        </Read>
      </Panel>
    </>
  )
}
type Admin = { id: string; name: string; email: string; granted_at: string }
function FindAdmin({
  close,
  select,
  admins,
}: {
  close: () => void
  select: (m: Member) => void
  admins: Admin[]
}) {
  const [q, setQ] = useState('')
  const [offset, go] = useState(0)
  return (
    <Modal title="Add administrator" close={close}>
      <div className="stack">
        <p>Find an existing member. They must also be allowed through Cloudflare Access.</p>
        <SearchForm
          apply={(v) => {
            setQ(v)
            go(0)
          }}
        />
        {q && <Candidates q={q} offset={offset} go={go} admins={admins} select={select} />}
      </div>
    </Modal>
  )
}
function Candidates({
  q,
  offset,
  go,
  admins,
  select,
}: {
  q: string
  offset: number
  go: (n: number) => void
  admins: Admin[]
  select: (m: Member) => void
}) {
  const members = useRead<Page<Member>>('/members?status=active&q=' + encodeURIComponent(q) + '&offset=' + offset)
  return (
    <Read query={members}>
      {(page) => (
        <div>
          {!page.items?.length && <Empty>No matching active members.</Empty>}
          {page.items?.map((m) => (
            <button
              key={m.id}
              className="row-button simple-row"
              type="button"
              disabled={!m.verified || admins.some((a) => a.id === m.id)}
              onClick={() => select(m)}
            >
              <Identity name={m.name} email={m.email} />
              {!m.verified ? 'Unverified' : admins.some((a) => a.id === m.id) ? <Check /> : <ArrowRight />}
            </button>
          ))}
          <Pagination {...page} go={go} />
        </div>
      )}
    </Read>
  )
}
export function Admins({ me }: { me: Session }) {
  const { ask, feedback } = useActions()
  const [finding, find] = useState(false)
  const list = useRead<{ items: Admin[] }>('/admins')
  return (
    <>
      <Heading title="Administrators" sub="Full access to this console. Cloudflare Access is required separately.">
        <button type="button" className="primary" disabled={!list.data} onClick={() => find(true)}>
          <ShieldPlus />
          Add administrator
        </button>
      </Heading>
      {feedback}
      <Panel title="Access list">
        <Read query={list}>
          {({ items }) => (
            <>
              {items.map((admin) => (
                <div className="simple-row" key={admin.id}>
                  <Identity name={admin.name} email={admin.email} />
                  <small>Added {timestamp(admin.granted_at)}</small>
                  {me.id === admin.id ? (
                    <Badge kind="good">You</Badge>
                  ) : (
                    <button
                      type="button"
                      className="warning"
                      disabled={items.length === 1}
                      onClick={() =>
                        ask({
                          title: 'Remove administrator',
                          description:
                            'Remove admin access for ' + admin.email + '. Their member account will stay active.',
                          path: '/admins/' + admin.id,
                          method: 'DELETE',
                          harmful: true,
                        })
                      }
                    >
                      Remove access
                    </button>
                  )}
                </div>
              ))}
              {finding && (
                <FindAdmin
                  admins={items}
                  close={() => find(false)}
                  select={(m) => {
                    find(false)
                    ask({
                      title: 'Grant admin access',
                      description:
                        'Grant full administrative access to ' +
                        m.email +
                        '? This person can manage members, reports and administrators.',
                      path: '/admins',
                      body: { profile_id: m.id },
                    })
                  }}
                />
              )}
            </>
          )}
        </Read>
      </Panel>
    </>
  )
}
type Entry = { id: string; actor: string; action: string; target: string; details: unknown; created_at: string }
function auditRows(details: unknown): [string, string][] {
  if (!details || typeof details !== 'object') return []
  const {before, after, ...other} = details as Record<string, unknown>
  function display(value: unknown): string {
    if (typeof value === 'boolean') return value ? 'Yes' : 'No'
    if (Array.isArray(value)) return value.map(display).join(', ')
    if (value && typeof value === 'object')
      return Object.entries(value).map(([k,v]) => words(k) + ' ' + display(v)).join(' · ')
    return value == null || value === '' ? '—' : String(value)
  }
  const previous = (before ?? {}) as Record<string, unknown>
  const current = (after ?? {}) as Record<string, unknown>
  const rows: [string,string][] = Object.entries(other).map(([k,v]) => [words(k),display(v)])
  for (const k of new Set([...Object.keys(previous), ...Object.keys(current)])) {
    const from = display(previous[k])
    const to = display(current[k])
    if (before && after && k !== 'name' && from === to) continue
    rows.push([words(k), before && after && from !== to ? from + ' → ' + to : after ? to : from])
  }
  return rows
}

export function Audit() {
  const [page, setPage] = useState(1)
  const entries = useRead<{ items: Entry[]; page: number; total: number }>('/audit?page=' + page)
  return (
    <>
      <Heading title="Audit log" sub="Administrative changes, newest first." />
      <Panel>
        <Read query={entries}>
          {(data) => (
            <>
              {!data.items?.length && <Empty>No administrative actions yet.</Empty>}
              {data.items?.map((item) => (
                <details className="audit" key={item.id}>
                  <summary>
                    <div>
                      <b>{words(item.action)}</b>
                      <small>
                        {item.actor} · {timestamp(item.created_at)}
                      </small>
                    </div>
                    <ChevronRight />
                  </summary>
                  <Data
                    rows={[
                      ...auditRows(item.details),
                      ['Target', item.target || '—'],
                      ['Entry', item.id],
                    ]}
                  />
                </details>
              ))}
              <Pagination total={data.total} offset={(page - 1) * 30} limit={30} go={(v) => setPage(v / 30 + 1)} />
            </>
          )}
        </Read>
      </Panel>
    </>
  )
}
