'use client'

import { useId, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { cx } from './cx'
import { FieldError } from './fields'
import { Icon } from './icons'

export type Choice<V extends string> = {
  value: V
  label: ReactNode
  description?: ReactNode
  /** Avatar, icon or swatch shown before the label. */
  media?: ReactNode
  disabled?: boolean
}

type Common<V extends string> = {
  legend: ReactNode
  /** Keeps the question for screen readers when the page heading already asks it. */
  hideLegend?: boolean
  hint?: ReactNode
  error?: ReactNode
  options: readonly Choice<V>[]
  /** `stack` for sentences, `wrap` for short words, `tiles` for pictures. */
  layout?: 'stack' | 'wrap' | 'tiles'
  className?: string
}
type Single<V extends string> = { multiple?: false; value: V | null; onChange: (value: V) => void }
type Multiple<V extends string> = { multiple: true; value: readonly V[]; onChange: (value: V[]) => void; max?: number }

const layouts = {
  stack: 'grid gap-2.5',
  wrap: 'flex flex-wrap gap-2.5',
  tiles: 'grid grid-cols-[repeat(auto-fill,minmax(8.5rem,1fr))] gap-3',
}

/**
 * Every option stays visible: this is what Say Hi For Me uses instead of a dropdown. Real radio
 * buttons and checkboxes sit underneath, so arrow keys, Space and screen readers just work.
 */
export function ChoiceGroup<V extends string>(props: Common<V> & (Single<V> | Multiple<V>)) {
  const { legend, hideLegend, hint, error, options, layout = 'stack', className } = props
  const id = useId()
  const full = props.multiple && props.max !== undefined && props.value.length >= props.max

  function choose(value: V, checked: boolean) {
    if (!props.multiple) return props.onChange(value)
    props.onChange(checked ? [...props.value, value] : props.value.filter((item) => item !== value))
  }

  return (
    <fieldset className={cx('min-w-0', className)} aria-describedby={cx(hint && `${id}-hint`, error && `${id}-error`) || undefined}>
      <legend className={hideLegend ? 'sr-only' : 'mb-2 font-bold'}>{legend}</legend>
      {hint && <p id={`${id}-hint`} className="mb-3 text-[0.9375rem] leading-snug text-bark">{hint}</p>}
      <div className={layouts[layout]}>
        {options.map((option) => {
          const checked = props.multiple ? props.value.includes(option.value) : props.value === option.value
          const disabled = option.disabled || (full && !checked)
          return (
            <label
              key={option.value}
              data-choice=""
              className={cx(
                'group relative flex min-h-13 items-center gap-3 rounded-lg px-4.5 py-3 leading-snug shadow-clay ring-1 transition-[transform,background-color] duration-200 ease-settle active:scale-[0.985] has-focus-visible:outline-3 has-focus-visible:outline-offset-3 has-focus-visible:outline-sea-700',
                checked ? 'stitched bg-moss-700 text-paper ring-moss-800' : 'bg-paper ring-ink/12 hover:bg-white',
                disabled && 'cursor-not-allowed opacity-50',
                layout === 'tiles' && 'flex-col justify-end text-center',
              )}
            >
              <input
                type={props.multiple ? 'checkbox' : 'radio'}
                name={id}
                value={option.value}
                checked={checked}
                disabled={disabled}
                onChange={(event) => choose(option.value, event.target.checked)}
                className="absolute inset-0 size-full cursor-[inherit] appearance-none rounded-[inherit] outline-none"
              />
              {option.media}
              <span className={cx('min-w-0', layout === 'stack' && 'flex-1')}>
                <span className="block font-bold">{option.label}</span>
                {option.description && <span className={cx('mt-0.5 block text-[0.9375rem]', checked ? 'text-paper/85' : 'text-bark')}>{option.description}</span>}
              </span>
              {layout !== 'tiles' && (layout === 'stack' || checked) && (
                <Icon name="check" size={20} strokeWidth={2.6} className={cx('shrink-0', checked ? 'animate-pop' : 'opacity-0')} />
              )}
            </label>
          )
        })}
      </div>
      {props.multiple && props.max !== undefined && (
        <p role="status" className="mt-2.5 text-[0.9375rem] text-bark">
          {full ? `That is all ${props.max}. Tap one again to swap it.` : `Choose up to ${props.max}. ${props.value.length} chosen.`}
        </p>
      )}
      <FieldError id={`${id}-error`}>{error}</FieldError>
    </fieldset>
  )
}

/** Two to four short options that change something at once, such as a filter or a mode. */
export function Segmented<V extends string>({ label, options, value, onChange, className }: {
  label: string
  options: readonly { value: V; label: ReactNode }[]
  value: V
  onChange: (value: V) => void
  className?: string
}) {
  const id = useId()
  return (
    <fieldset className={cx('min-w-0', className)}>
      <legend className="sr-only">{label}</legend>
      <div className="flex gap-1 rounded-full bg-oat p-1 shadow-[inset_0_2px_4px_#22301b1f]">
        {options.map((option) => (
          <label
            key={option.value}
            data-choice=""
            className={cx(
              'relative flex min-h-11 flex-1 items-center justify-center rounded-full px-3 text-center leading-tight font-bold transition-colors has-focus-visible:outline-3 has-focus-visible:outline-offset-2 has-focus-visible:outline-sea-700 max-[359px]:flex-auto max-[359px]:px-1.5 max-[359px]:text-[0.9375rem] sm:px-5',
              option.value === value ? 'bg-paper text-ink shadow-clay' : 'text-bark hover:text-ink',
            )}
          >
            <input type="radio" name={id} checked={option.value === value} onChange={() => onChange(option.value)} className="absolute inset-0 size-full cursor-[inherit] appearance-none rounded-full outline-none" />
            {option.label}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

export type Tab<V extends string> = { value: V; label: ReactNode; count?: number; panel: ReactNode }

/** Sections of one page. Arrow keys move between tabs; only the open panel is mounted. */
export function Tabs<V extends string>({ label, tabs, value, onChange, className }: {
  label: string
  tabs: readonly Tab<V>[]
  value: V
  onChange: (value: V) => void
  className?: string
}) {
  const id = useId()
  const list = useRef<HTMLDivElement>(null)
  const index = Math.max(0, tabs.findIndex((tab) => tab.value === value))

  function onKeyDown(event: KeyboardEvent) {
    const last = tabs.length - 1
    const to = { ArrowRight: index === last ? 0 : index + 1, ArrowLeft: index === 0 ? last : index - 1, Home: 0, End: last }[event.key]
    const target = to === undefined ? undefined : tabs[to]
    if (to === undefined || !target) return
    event.preventDefault()
    onChange(target.value)
    list.current?.querySelectorAll<HTMLElement>('[role=tab]')[to]?.focus()
  }

  return (
    <div className={className}>
      <div ref={list} role="tablist" aria-label={label} onKeyDown={onKeyDown} className="flex flex-wrap gap-x-6 gap-y-1 border-b-2 border-ink/10">
        {tabs.map((tab, i) => (
          <button
            key={tab.value}
            type="button"
            role="tab"
            id={`${id}-tab-${tab.value}`}
            aria-selected={i === index}
            aria-controls={i === index ? `${id}-panel` : undefined}
            tabIndex={i === index ? 0 : -1}
            onClick={() => onChange(tab.value)}
            className={cx('-mb-0.5 flex min-h-12 items-center gap-2 rounded-t-sm border-b-3 px-0.5 font-bold transition-colors', i === index ? 'border-clay-500 text-ink' : 'border-transparent text-bark hover:text-ink')}
          >
            {tab.label}
            {Boolean(tab.count) && <span className="rounded-full bg-oat px-2 text-[0.875rem] leading-6 text-ink tabular-nums">{tab.count}</span>}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${id}-panel`} aria-labelledby={`${id}-tab-${tabs[index]?.value}`} tabIndex={0} className="pt-5">
        {tabs[index]?.panel}
      </div>
    </div>
  )
}
