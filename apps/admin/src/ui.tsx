import { useEffect, useRef, useState, type ReactNode } from 'react'
import type { UseQueryResult } from '@tanstack/react-query'
import { AlertCircle, ArrowLeft, ArrowRight, Check, LoaderCircle, RefreshCw, X } from 'lucide-react'
import { login, Problem, useWrite } from './api'

export const words = (value: string) => value.replace(/[._-]+/g, ' ').replace(/^./, (c) => c.toUpperCase())
export const format = (n: number) => n.toLocaleString('en-US')
export function timestamp(raw?: string | null) {
  if (!raw || Number.isNaN(Date.parse(raw))) return '—'
  return new Intl.DateTimeFormat('en', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  }).format(new Date(raw))
}
export function Heading({ title, sub, children }: { title: string; sub?: ReactNode; children?: ReactNode }) {
  return (
    <header className="heading">
      <div>
        <h1>{title}</h1>
        {sub && <p>{sub}</p>}
      </div>
      {children && <div className="actions">{children}</div>}
    </header>
  )
}
export function Panel({
  title,
  aside,
  children,
  className = '',
}: {
  title?: string
  aside?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={'panel ' + className}>
      {(title || aside) && (
        <div className="panel-heading">
          <h2>{title}</h2>
          {aside}
        </div>
      )}
      {children}
    </section>
  )
}
export function Failure({ error, retry }: { error: unknown; retry?: () => void }) {
  if (!error) return null
  const expired = error instanceof Problem && [401, 428].includes(error.status)
  const message =
    error instanceof Problem
      ? error.message
      : 'We couldn’t reach the admin service. Check your connection and try again.'
  return (
    <div className="error" role="alert">
      <AlertCircle size={18} />
      <span>{message}</span>
      {expired ? (
        <a href={login}>Sign in again</a>
      ) : (
        retry && (
          <button className="plain" onClick={retry} type="button">
            <RefreshCw />
            Try again
          </button>
        )
      )}
    </div>
  )
}
export function Read<T>({
  query,
  children,
}: {
  query: UseQueryResult<T, Error>
  children: (data: T) => ReactNode
}) {
  if (query.isPending)
    return (
      <div role="status" className="empty">
        <LoaderCircle className="spin" />
        Loading…
      </div>
    )
  if (query.isError) return <Failure error={query.error} retry={() => void query.refetch()} />
  return <>{children(query.data)}</>
}
export function Empty({ children }: { children: ReactNode }) {
  return <p className="empty">{children}</p>
}
export function Badge({
  children,
  kind = 'neutral',
}: {
  children: ReactNode
  kind?: 'good' | 'bad' | 'neutral' | 'wait'
}) {
  return <span className={'badge ' + kind}>{children}</span>
}
export function Choices<T extends string | number>({
  label,
  value,
  options,
  choose,
}: {
  label: string
  value: T
  options: readonly (readonly [T, string])[]
  choose: (value: T) => void
}) {
  return (
    <div className="choices" role="group" aria-label={label}>
      {options.map(([v, name]) => (
        <button type="button" key={v} onClick={() => choose(v)} aria-pressed={value === v}>
          {name}
        </button>
      ))}
    </div>
  )
}
export function Range({ days, set }: { days: number; set: (v: number) => void }) {
  return (
    <Choices
      label="Reporting period"
      value={days}
      choose={set}
      options={[
        [1, '24 hours'],
        [7, '7 days'],
        [30, '30 days'],
        [90, '90 days'],
      ]}
    />
  )
}
export function Pagination({
  total,
  offset,
  limit,
  go,
}: {
  total: number
  offset: number
  limit: number
  go: (offset: number) => void
}) {
  if (!offset && total <= limit) return null
  return (
    <div className="pagination">
      <button disabled={!offset} onClick={() => go(Math.max(0, offset - limit))}>
        <ArrowLeft />
        Previous
      </button>
      <span>
        {Math.min(offset + 1, total)}–{Math.min(offset + limit, total)} of {format(total)}
      </span>
      <button disabled={offset + limit >= total} onClick={() => go(offset + limit)}>
        Next
        <ArrowRight />
      </button>
    </div>
  )
}
export function Modal({
  title,
  children,
  close,
  busy = false,
  wide = false,
}: {
  title: string
  children: ReactNode
  close: () => void
  busy?: boolean
  wide?: boolean
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    return () => dialog.close()
  }, [])
  return (
    <dialog
      className={wide ? 'wide' : ''}
      ref={ref}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <div className="modal-title">
        <h2>{title}</h2>
        <button className="plain icon" type="button" aria-label="Close" onClick={close} disabled={busy}>
          <X />
        </button>
      </div>
      <div className="modal-body">{children}</div>
    </dialog>
  )
}

export type Action = {
  title: string
  description: ReactNode
  path: string
  body?: Record<string, unknown>
  method?: 'DELETE' | 'PUT' | 'POST'
  harmful?: boolean
  confirm?: string
  reason?: 'note' | 'reason' | false
  done?: string
}

export function Confirm({
  action,
  close,
  done,
}: {
  action: Action
  close: () => void
  done: (status: string) => void
}) {
  const change = useWrite()
  const [reason, setReason] = useState('')
  const [confirm, setConfirm] = useState('')
  const field = action.reason === undefined ? 'reason' : action.reason
  const ready = (!field || reason.trim().length >= 5) && (!action.confirm || confirm === action.confirm)
  return (
    <Modal title={action.title} close={close} busy={change.isPending}>
      <form
        className="stack"
        onSubmit={(event) => {
          event.preventDefault()
          if (!ready || change.isPending) return
          change.mutate(
            {
              path: action.path,
              method: action.method,
              body: {
                ...action.body,
                ...(field ? { [field]: reason.trim() } : {}),
                ...(action.confirm ? { confirm } : {}),
              },
            },
            { onSuccess: () => done(action.done || 'Change saved.') },
          )
        }}
      >
        <div className="wrap">{action.description}</div>
        {field && (
          <label>
            {field === 'note' ? 'Review note' : 'Reason for this change'}
            <textarea
              value={reason}
              required
              minLength={5}
              maxLength={300}
              rows={3}
              onChange={(event) => setReason(event.target.value)}
            />
            <small>At least 5 characters. Leave out private messages and credentials.</small>
          </label>
        )}
        {action.confirm && (
          <label>
            Type {action.confirm} to confirm
            <input autoComplete="off" value={confirm} onChange={(event) => setConfirm(event.target.value)} />
          </label>
        )}
        <Failure error={change.error} />
        <div className="actions end">
          <button disabled={change.isPending} type="button" onClick={close}>
            Cancel
          </button>
          <button
            className={action.harmful ? 'danger' : 'primary'}
            type="submit"
            disabled={!ready || change.isPending}
          >
            {change.isPending ? 'Saving…' : action.title}
          </button>
        </div>
      </form>
    </Modal>
  )
}
export function useActions() {
  const [action, ask] = useState<Action | null>(null)
  const [notice, setNotice] = useState('')
  const feedback = (
    <>
      {notice && <Success key={notice} message={notice} clear={() => setNotice('')} />}
      {action && (
        <Confirm
          action={action}
          close={() => ask(null)}
          done={(message) => {
            ask(null)
            setNotice(message)
          }}
        />
      )}
    </>
  )
  return { ask, feedback, setNotice }
}
export function Success({ message, clear }: { message: string; clear: () => void }) {
  return (
    <div className="success" role="status">
      <Check size={18} />
      {message}
      <button type="button" className="icon plain" aria-label="Dismiss" onClick={clear}>
        <X />
      </button>
    </div>
  )
}
export function Stat({ label, value, detail }: { label: string; value: ReactNode; detail?: ReactNode }) {
  return (
    <div className="stat">
      <span>{label}</span>
      <strong>{typeof value === 'number' ? format(value) : value}</strong>
      {detail && <small>{detail}</small>}
    </div>
  )
}
export function Data({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className="data">
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
        </div>
      ))}
    </dl>
  )
}
