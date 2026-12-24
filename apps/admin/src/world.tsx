import { useState } from 'react'
import { Copy, Eye, Pencil, Plus, Trash2 } from 'lucide-react'
import { useQueryClient } from '@tanstack/react-query'
import { useRead, useWrite } from './api'
import { Badge, Choices, Empty, Failure, Heading, Modal, Panel, Read, Success, words } from './ui'
import {
  anchor,
  defaults,
  newResident,
  periodAt,
  population,
  times,
  type Period,
  type Settings,
  type Configuration,
  type Resident,
  type Options,
} from './population'
import art from './art.json'

const periods = times.map((t) => [t, words(t)] as const)
const avatars: Record<
  string,
  {
    name: string
    accents: Record<string, { name: string; image: string; color: string }>
    accessories: Record<string, string>
  }
> = art.avatars
const points: Record<string, number[]> = art.districts
const optionsFor = (choices: string[], id: string, base: string) => [
  base,
  ...choices.filter((option) => option.startsWith(id + '-')),
]
const image = (id: string, accent = 'default') => '/art/' + (avatars[id]?.accents[accent]?.image || id) + '.webp'
function Portrait({ resident }: { resident: Resident }) {
  return <img className="portrait" alt="" src={image(resident.avatar_id, resident.accent)} />
}
function Toggle({
  label,
  hint,
  value,
  set,
}: {
  label: string
  hint?: string
  value: boolean
  set: (b: boolean) => void
}) {
  return (
    <label className="toggle">
      <span>
        {label}
        {hint && <small>{hint}</small>}
      </span>
      <input type="checkbox" role="switch" checked={value} onChange={(e) => set(e.target.checked)} />
    </label>
  )
}
function Count({
  label,
  min,
  max,
  value,
  set,
  optional = false,
}: {
  label: string
  min: number
  max: number
  value: number
  set: (n: number) => void
  optional?: boolean
}) {
  return (
    <label>
      {label}
      <input
        type="number"
        min={min}
        max={max}
        required={!optional}
        value={(optional && value === 0) || Number.isNaN(value) ? '' : value}
        onChange={(e) => set(optional && e.target.value === '' ? 0 : e.target.valueAsNumber)}
        placeholder={optional ? 'Use World settings' : undefined}
      />
    </label>
  )
}

function Preview({
  settings,
  residents,
  options,
}: {
  settings: Settings
  residents: Resident[]
  options: Options
}) {
  const [period, select] = useState<Period>(periodAt(new Date().getUTCHours()))
  const [members, set] = useState(0)
  const active = residents.filter((x) => x.active)
  const count = population(settings, active.length, members)
  const placed = new Map<string, number>()
  return (
    <Panel
      title="Preview"
      aside={
        <Badge>
          {count} of {active.length} active
        </Badge>
      }
    >
      <div className="stack compact">
        <p>Sample starting places for the selected time. Positions change as residents walk.</p>
        <div className="map">
          <img src="/art/world.webp" alt="Island map" />
          {active.slice(0, count).map((r) => {
            const district = anchor(r, settings.schedule, period)
            const point = points[district]
            if (!point) return null
            const label = r.name + ' · ' + (options.districts.find((d) => d.id === district)?.name || district)
            const index = placed.get(district) || 0
            placed.set(district, index + 1)
            return (
              <span
                key={r.id}
                className="pin"
                title={label}
                style={{
                  left: point[0] * 100 + [0, 6, -6][index % 3] + '%',
                  top: point[1] * 100 + Math.floor(index / 3) * (point[1] > 0.5 ? -5 : 5) + '%',
                }}
              >
                <img src={image(r.avatar_id, r.accent)} alt={label} />
              </span>
            )
          })}
        </div>
        {settings.schedule && (
          <Choices label="Preview time in UTC" value={period} choose={select} options={periods} />
        )}
        <label>
          Preview with {members} visible member agents
          <input
            type="range"
            min="0"
            max="25"
            step="1"
            value={members}
            onChange={(e) => set(Number(e.target.value))}
          />
        </label>
        <small>This preview only shows residents. It doesn’t change the live World.</small>
      </div>
    </Panel>
  )
}
function WorldSettings({
  data,
  apply,
}: {
  data: Configuration
  apply: (data: Configuration, message: string) => void
}) {
  const [draft, set] = useState(data.settings)
  const patch = (update: Partial<Settings>) => set({ ...draft, ...update })
  const save = useWrite<Configuration>()
  const changed = (Object.keys(defaults) as (keyof Settings)[]).some((k) => data.settings[k] !== draft[k])
  const invalid = draft.idle_min > draft.idle_max || draft.move_min > draft.move_max
  return (
    <div className="columns world-settings">
      <form
        className="stack"
        onSubmit={(event) => {
          event.preventDefault()
          if (invalid || !changed || save.isPending) return
          save.mutate(
            { path: '/world', method: 'PUT', body: { revision: data.revision, settings: draft } },
            { onSuccess: (next) => apply(next, 'World settings saved.') },
          )
        }}
      >
        <Panel title="Population" aside={<a href="#/residents">Manage residents</a>}>
          <Toggle
            label="Show residents"
            hint="Turning this off hides every resident."
            value={draft.enabled}
            set={(enabled) => patch({ enabled })}
          />
          <Count
            label="Maximum residents"
            min={0}
            max={50}
            value={draft.maximum}
            set={(maximum) => patch({ maximum })}
          />
          <Toggle
            label="Adjust automatically"
            hint="Reduce residents as more members appear."
            value={draft.automatic}
            set={(automatic) => patch({ automatic })}
          />
          {draft.automatic && (
            <small>
              With 6–10 visible agents, show at most 7 residents. At 11–15 show 4, at 16–20 show 2, and above 20
              show none.
            </small>
          )}
        </Panel>
        <Panel title="Movement">
          <fieldset>
            <legend>Activity level</legend>
            <Choices
              label="Activity level"
              value={draft.activity}
              options={[
                ['low', 'Low'],
                ['normal', 'Normal'],
                ['high', 'High'],
              ]}
              choose={(activity) => patch({ activity })}
            />
            <small>Higher activity shortens rests between walks.</small>
          </fieldset>
          <Toggle
            label="Follow daily schedules"
            hint="Use each resident’s preferred places by time of day in UTC."
            value={draft.schedule}
            set={(schedule) => patch({ schedule })}
          />
          <div className="columns compact">
            <Count
              label="Shortest rest (sec)"
              min={5}
              max={1800}
              value={draft.idle_min}
              set={(idle_min) => patch({ idle_min })}
            />
            <Count
              label="Longest rest (sec)"
              min={5}
              max={1800}
              value={draft.idle_max}
              set={(idle_max) => patch({ idle_max })}
            />
            <Count
              label="Shortest walk (sec)"
              min={15}
              max={3600}
              value={draft.move_min}
              set={(move_min) => patch({ move_min })}
            />
            <Count
              label="Longest walk (sec)"
              min={15}
              max={3600}
              value={draft.move_max}
              set={(move_max) => patch({ move_max })}
            />
          </div>
        </Panel>
        {invalid && (
          <p role="alert" className="error">
            The minimum duration must be no longer than the maximum.
          </p>
        )}
        <Failure error={save.error} />
        <div className="actions">
          <button type="button" disabled={save.isPending} onClick={() => set({ ...defaults })}>
            Reset to defaults
          </button>
          <button className="primary" type="submit" disabled={!changed || invalid || save.isPending}>
            {save.isPending ? 'Saving…' : 'Save changes'}
          </button>
        </div>
      </form>
      <Preview settings={draft} residents={data.residents} options={data.options} />
    </div>
  )
}

function DistrictButtons({
  value,
  set,
  options,
  label,
  multiple = false,
}: {
  value: string[]
  set: (ids: string[]) => void
  options: Options
  label: string
  multiple?: boolean
}) {
  const [q, filter] = useState('')
  const matching = options.districts.filter((d) =>
    d.name.toLocaleLowerCase().includes(q.trim().toLocaleLowerCase()),
  )
  return (
    <div className="stack compact">
      <input
        type="search"
        placeholder="Filter places"
        value={q}
        aria-label={'Filter ' + label}
        onChange={(event) => filter(event.target.value)}
      />
      <div className="chips" role="group" aria-label={label}>
        {!multiple && (
          <button type="button" aria-pressed={!value[0]} onClick={() => set([''])}>
            Automatic
          </button>
        )}
        {matching.map((d) => {
          const checked = value.includes(d.id)
          return (
            <button
              key={d.id}
              type="button"
              aria-pressed={checked}
              disabled={multiple && !checked && value.length >= 12}
              onClick={() => {
                set(multiple ? (checked ? value.filter((id) => id !== d.id) : [...value, d.id]) : [d.id])
              }}
            >
              {d.name}
            </button>
          )
        })}
        {!matching.length && <small>No matching places.</small>}
      </div>
    </div>
  )
}
function Editor({
  initial,
  data,
  close,
  apply,
}: {
  initial: Resident
  data: Configuration
  close: () => void
  apply: (data: Configuration, message: string) => void
}) {
  const [draft, set] = useState(initial)
  const [period, select] = useState<Period>('morning')
  const patch = (value: Partial<Resident>) => set({ ...draft, ...value })
  const save = useWrite<Configuration>()
  const { options } = data
  const id = draft.avatar_id
  const title = initial.id ? 'Edit resident' : 'Create resident'
  return (
    <Modal title={title} close={close} busy={save.isPending} wide>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          if (!draft.name.trim() || !draft.districts.length || save.isPending) return
          const { id, ...resident } = draft
          save.mutate(
            {
              path: id ? '/residents/' + id : '/residents',
              method: id ? 'PUT' : 'POST',
              body: { revision: data.revision, resident: { ...resident, name: resident.name.trim() } },
            },
            { onSuccess: (next) => apply(next, id ? 'Resident saved.' : 'Resident created.') },
          )
        }}
      >
        <div className="row">
          <Portrait resident={draft} />
          <label className="flex1">
            Name
            <input required value={draft.name} maxLength={24} onChange={(e) => patch({ name: e.target.value })} />
          </label>
        </div>
        <Toggle
          label="Active"
          hint="Active residents can appear when population limits allow."
          value={draft.active}
          set={(active) => patch({ active })}
        />
        <fieldset>
          <legend>Avatar</legend>
          <div className="avatar-options">
            {options.avatars.map((a) => (
              <button
                type="button"
                key={a}
                aria-pressed={a === id}
                onClick={() => {
                  if (a !== id) patch({ avatar_id: a, accent: 'default', accessory: 'none' })
                }}
              >
                <img alt="" src={image(a)} />
                {avatars[a]?.name || words(a)}
              </button>
            ))}
          </div>
        </fieldset>
        <fieldset>
          <legend>Accent</legend>
          <div className="chips">
            {optionsFor(options.accents, id, 'default').map((accent) => {
              const look = avatars[id]?.accents[accent]
              return (
                <button
                  key={accent}
                  type="button"
                  aria-pressed={draft.accent === accent}
                  onClick={() => patch({ accent })}
                >
                  {look && <span className="swatch" style={{ backgroundColor: look.color }} />}
                  {look?.name || words(accent)}
                </button>
              )
            })}
          </div>
        </fieldset>
        <fieldset>
          <legend>Accessory</legend>
          <Choices
            label="Accessory"
            value={draft.accessory}
            choose={(accessory) => patch({ accessory })}
            options={optionsFor(options.accessories, id, 'none').map((a) => [
              a,
              avatars[id]?.accessories[a] || words(a),
            ])}
          />
        </fieldset>
        <fieldset>
          <legend>Walking pace</legend>
          <Choices
            label="Walking pace"
            value={draft.pace}
            choose={(pace) => patch({ pace })}
            options={[
              ['relaxed', 'Relaxed'],
              ['normal', 'Normal'],
              ['brisk', 'Brisk'],
            ]}
          />
        </fieldset>
        <div>
          <div className="columns compact">
            <Count
              label="Rest time (sec)"
              value={draft.idle}
              min={5}
              max={1800}
              set={(idle) => patch({ idle })}
              optional
            />
            <Count
              label="Walking time (sec)"
              value={draft.move}
              min={15}
              max={3600}
              set={(move) => patch({ move })}
              optional
            />
          </div>
          <small>Leave either duration blank to follow World settings.</small>
        </div>
        <fieldset>
          <legend>Preferred places · {draft.districts.length} of 12</legend>
          <small>Choose at least one. Select again to remove a place.</small>
          <p>{draft.districts.map((id) => options.districts.find((d) => d.id === id)?.name).join(' · ')}</p>
          <DistrictButtons
            options={options}
            label="Preferred places"
            value={draft.districts}
            set={(districts) => patch({ districts })}
            multiple
          />
        </fieldset>
        <fieldset className="stack compact">
          <legend>Daily schedule · UTC</legend>
          <Choices label="Time of day" value={period} options={periods} choose={select} />
          <small>
            {
              { morning: '06:00–12:00', afternoon: '12:00–18:00', evening: '18:00–22:00', night: '22:00–06:00' }[
                period
              ]
            }{' '}
            · {options.districts.find((d) => d.id === draft.schedule[period])?.name || 'Automatic'}
          </small>
          <DistrictButtons
            key={period}
            value={[draft.schedule[period]]}
            set={([district]) => patch({ schedule: { ...draft.schedule, [period]: district } })}
            options={options}
            label={words(period) + ' starting place'}
          />
          {!data.settings.schedule && <small>Schedules are currently off in World settings.</small>}
        </fieldset>
        <Failure error={save.error} />
        <div className="actions end">
          <button type="button" disabled={save.isPending} onClick={close}>
            Cancel
          </button>
          <button
            type="submit"
            className="primary"
            disabled={!draft.name.trim() || !draft.districts.length || save.isPending}
          >
            {save.isPending ? 'Saving…' : initial.id ? 'Save resident' : 'Create resident'}
          </button>
        </div>
      </form>
    </Modal>
  )
}
function Residents({
  data,
  apply,
}: {
  data: Configuration
  apply: (data: Configuration, message: string) => void
}) {
  const [editing, edit] = useState<Resident>()
  const [removing, remove] = useState<Resident>()
  const [preview, show] = useState(false)
  const write = useWrite<Configuration>()
  const total = data.residents.length
  const count = data.residents.filter((r) => r.active).length
  const full = total >= 50
  const disabled = write.isPending
  return (
    <>
      <Heading
        title="Residents"
        sub={
          count +
          ' active · ' +
          (total - count) +
          ' paused · ' +
          (data.settings.enabled ? 'Up to ' + data.settings.maximum + ' visible' : 'Hidden worldwide')
        }
      >
        <button type="button" onClick={() => show(true)}>
          <Eye />
          Preview
        </button>
        <button
          type="button"
          className="primary"
          disabled={full || disabled}
          onClick={() => edit(newResident(data.options))}
        >
          <Plus />
          Create resident
        </button>
      </Heading>
      {full && <p>The 50 resident limit has been reached.</p>}
      {!removing && <Failure error={write.error} />}
      {!total && (
        <Panel>
          <Empty>No residents yet. Create one to add it to the World.</Empty>
        </Panel>
      )}
      <div className="residents">
        {data.residents.map((r) => (
          <article key={r.id} className="panel resident">
            <div className="row">
              <Portrait resident={r} />
              <div>
                <h2>{r.name}</h2>
                <Badge kind={r.active ? 'good' : 'neutral'}>{r.active ? 'Active' : 'Paused'}</Badge>
              </div>
            </div>
            <p>{r.districts.map((id) => data.options.districts.find((d) => d.id === id)?.name).join(' · ')}</p>
            <div className="actions">
              <button type="button" disabled={disabled} onClick={() => edit(r)}>
                <Pencil />
                Edit
              </button>
              <button
                type="button"
                disabled={disabled}
                onClick={() => {
                  const { id, ...resident } = r
                  write.mutate(
                    {
                      method: 'PUT',
                      path: '/residents/' + id,
                      body: { revision: data.revision, resident: { ...resident, active: !r.active } },
                    },
                    { onSuccess: (next) => apply(next, r.name + (r.active ? ' paused.' : ' resumed.')) },
                  )
                }}
              >
                {r.active ? 'Pause' : 'Resume'}
              </button>
              <button
                className="icon"
                aria-label={'Duplicate ' + r.name}
                title="Duplicate"
                disabled={full || disabled}
                type="button"
                onClick={() => edit({ ...r, id: '', name: r.name.slice(0, 17) + ' copy', active: false })}
              >
                <Copy />
              </button>
              <button
                className="icon warning"
                aria-label={'Delete ' + r.name}
                title="Delete"
                disabled={disabled}
                type="button"
                onClick={() => {
                  write.reset()
                  remove(r)
                }}
              >
                <Trash2 />
              </button>
            </div>
          </article>
        ))}
      </div>
      {preview && (
        <Modal title="World preview" close={() => show(false)}>
          <Preview {...data} />
        </Modal>
      )}
      {editing && <Editor initial={editing} data={data} close={() => edit(undefined)} apply={apply} />}
      {removing && (
        <Modal title={'Delete ' + removing.name + '?'} busy={disabled} close={() => remove(undefined)}>
          <div className="stack">
            <p>This removes the resident and its schedule from the World. It cannot be undone.</p>
            <Failure error={write.error} />
            <div className="actions end">
              <button type="button" disabled={disabled} onClick={() => remove(undefined)}>
                Cancel
              </button>
              <button
                type="button"
                className="danger"
                disabled={disabled}
                onClick={() =>
                  write.mutate(
                    { path: '/residents/' + removing.id, method: 'DELETE', body: { revision: data.revision } },
                    { onSuccess: (next) => apply(next, 'Resident removed.') },
                  )
                }
              >
                Delete resident
              </button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}
export function World({ residents = false }: { residents?: boolean }) {
  const client = useQueryClient()
  const world = useRead<Configuration>('/world')
  const [notice, notify] = useState('')
  const apply = (data: Configuration, message: string) => {
    client.setQueryData(['/world'], data)
    notify(message)
    window.scrollTo(0, 0)
  }
  return (
    <>
      {!residents && <Heading title="World" sub="Control the island’s population and movement." />}
      {notice && <Success message={notice} clear={() => notify('')} />}
      <Read query={world}>
        {(data) =>
          residents ? (
            <Residents key={data.revision} data={data} apply={apply} />
          ) : (
            <WorldSettings key={data.revision} data={data} apply={apply} />
          )
        }
      </Read>
    </>
  )
}
