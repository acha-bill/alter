'use client'

import { useId, useState, type ComponentProps, type ReactNode } from 'react'
import { cx } from './cx'
import { parseDate, splitDate, type DateParts } from './date'
import { Icon } from './icons'

type FieldProps = {
  label: ReactNode
  /** Why we ask, or what a good answer looks like. */
  hint?: ReactNode
  error?: ReactNode
  optional?: boolean
}

const box =
  'w-full min-w-0 rounded-md bg-white px-4 text-ink shadow-[inset_0_2px_4px_#22301b14] ring-1 ring-ink/45 transition-shadow placeholder:text-bark/80 focus:ring-2 focus:ring-sea-700 focus:outline-none aria-invalid:ring-2 aria-invalid:ring-clay-600'

function Label({ htmlFor, label, optional }: { htmlFor?: string; label: ReactNode; optional?: boolean }) {
  const content = (
    <>
      {label}
      {optional && <span className="font-normal text-bark"> (optional)</span>}
    </>
  )
  return htmlFor ? <label htmlFor={htmlFor} className="mb-1.5 block font-bold">{content}</label> : <legend className="mb-1.5 block font-bold">{content}</legend>
}

function Hint({ id, children }: { id: string; children: ReactNode }) {
  return children ? <p id={id} className="mb-2 text-[0.9375rem] leading-snug text-bark">{children}</p> : null
}

export function FieldError({ id, children }: { id?: string; children: ReactNode }) {
  return children ? (
    <p id={id} className="mt-2 flex animate-rise gap-1.5 text-[0.9375rem] leading-snug font-bold text-clay-600">
      <Icon name="alert" size={18} className="mt-px shrink-0" />
      <span>{children}</span>
    </p>
  ) : null
}

function describedBy(id: string, hint: ReactNode, error: ReactNode) {
  return [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ') || undefined
}

export function TextField({ label, hint, error, optional, className, id: given, type = 'text', ...rest }: FieldProps & ComponentProps<'input'>) {
  const auto = useId()
  const id = given ?? auto
  const [shown, setShown] = useState(false)
  const secret = type === 'password'
  return (
    <div className={className}>
      <Label htmlFor={id} label={label} optional={optional} />
      <Hint id={`${id}-hint`}>{hint}</Hint>
      <div className="relative">
        <input
          id={id}
          type={secret && shown ? 'text' : type}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy(id, hint, error)}
          required={!optional}
          className={cx(box, 'h-14', secret && 'pr-24')}
          {...rest}
        />
        {secret && (
          <button
            type="button"
            aria-pressed={shown}
            aria-label="Show password"
            onClick={() => setShown(!shown)}
            className="absolute inset-y-1.5 right-1.5 flex items-center gap-1.5 rounded-sm px-3 text-[0.9375rem] font-bold text-moss-700 hover:bg-moss-50"
          >
            <Icon name={shown ? 'eyeOff' : 'eye'} size={20} />
            {shown ? 'Hide' : 'Show'}
          </button>
        )}
      </div>
      <FieldError id={`${id}-error`}>{error}</FieldError>
    </div>
  )
}

/** Shows how much room is left once a limit is close. */
export function TextArea({ label, hint, error, optional, className, id: given, maxLength, value, rows = 4, ...rest }: FieldProps & Omit<ComponentProps<'textarea'>, 'value'> & { value: string }) {
  const auto = useId()
  const id = given ?? auto
  const left = maxLength ? maxLength - value.length : undefined
  return (
    <div className={className}>
      <Label htmlFor={id} label={label} optional={optional} />
      <Hint id={`${id}-hint`}>{hint}</Hint>
      <textarea
        id={id}
        rows={rows}
        value={value}
        maxLength={maxLength}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(id, hint, error)}
        required={!optional}
        className={cx(box, 'block resize-y py-3.5 leading-normal')}
        {...rest}
      />
      {left !== undefined && left <= Math.max(20, maxLength! * 0.15) && (
        <p role="status" className="mt-1.5 text-right text-[0.9375rem] text-bark">{left} characters left</p>
      )}
      <FieldError id={`${id}-error`}>{error}</FieldError>
    </div>
  )
}

type DateFieldProps = FieldProps & {
  /** ISO date (yyyy-mm-dd), or null while the date is incomplete or impossible. */
  value: string | null
  onChange: (value: string | null) => void
  /** Turns on birthday autofill. */
  birthday?: boolean
  className?: string
}

/** Typed day, month and year. Faster than a calendar for a known date and works with any keyboard. */
export function DateField({ label, hint, error, optional, value, onChange, birthday, className }: DateFieldProps) {
  const id = useId()
  const [parts, setParts] = useState<DateParts>(() => splitDate(value))
  const [left, setLeft] = useState(false)
  const complete = Boolean(parts.day && parts.month && parts.year.length === 4)
  const problem = error ?? (left && complete && !parseDate(parts) ? 'That date does not exist. Check the day and month.' : undefined)

  const input = (part: keyof DateParts, name: string, length: number, example: string) => (
    <label className={part === 'year' ? 'w-28' : 'w-20'}>
      <span className="mb-1 block text-[0.9375rem] text-bark">{name}</span>
      <input
        value={parts[part]}
        inputMode="numeric"
        autoComplete={birthday ? `bday-${part}` : 'off'}
        maxLength={length}
        placeholder={example}
        aria-invalid={problem ? true : undefined}
        aria-required={!optional}
        className={cx(box, 'h-14 text-center text-[1.1875rem] tabular-nums')}
        onChange={(event) => {
          const next = { ...parts, [part]: event.target.value.replace(/\D/g, '') }
          setParts(next)
          onChange(parseDate(next))
        }}
      />
    </label>
  )

  return (
    <fieldset
      className={cx('min-w-0', className)}
      aria-describedby={describedBy(id, hint, problem)}
      onBlur={(event) => setLeft(!event.currentTarget.contains(event.relatedTarget))}
    >
      <Label label={label} optional={optional} />
      <Hint id={`${id}-hint`}>{hint}</Hint>
      <div className="flex gap-3">
        {input('day', 'Day', 2, '24')}
        {input('month', 'Month', 2, '06')}
        {input('year', 'Year', 4, '1991')}
      </div>
      <FieldError id={`${id}-error`}>{problem}</FieldError>
    </fieldset>
  )
}
