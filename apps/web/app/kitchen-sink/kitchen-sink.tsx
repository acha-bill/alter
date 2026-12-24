'use client'

import { useState, type ReactNode } from 'react'
import {
  Avatar, Banner, Brand, Button, ButtonLink, ChoiceGroup, ConfirmAction, CountBadge, DateField, Dialog, EmptyState, ErrorState, Icon, IconButton, Loading,
  Segmented, Sheet, Skeleton, SpeechBubble, Tabs, TestMemberBadge, TextArea, TextField, useToast, type IconName,
} from '@/components'
import { ApiError } from '@/lib/api/errors'

const icons: IconName[] = ['world', 'agent', 'discoveries', 'chats', 'intentions', 'bell', 'settings', 'back', 'forward', 'close', 'check', 'plus', 'mail', 'eye', 'eyeOff', 'alert', 'info', 'offline', 'lock', 'more']

function Block({ title, children }: { title: string; children: ReactNode }) {
  return <section className="border-t-2 border-ink/10 py-9"><h2 className="display mb-5 text-[1.625rem]">{title}</h2>{children}</section>
}

export function KitchenSink() {
  const toast = useToast()
  const [open, setOpen] = useState<'sheet' | 'dialog' | null>(null)
  const [text, setText] = useState('I like quiet cafés and long walks.')
  const [date, setDate] = useState<string | null>(null)
  const [one, setOne] = useState<string | null>('small')
  const [many, setMany] = useState<string[]>(['walks'])
  const [look, setLook] = useState<string | null>('moss')
  const [mode, setMode] = useState('balanced')
  const [tab, setTab] = useState('new')
  return (
    <main className="mx-auto max-w-3xl px-5 py-8 sm:px-8">
      <Brand />
      <h1 className="display mt-5 mb-9 text-[3rem]">Kitchen sink</h1>
      <Block title="Buttons">
        <div className="flex flex-wrap items-start gap-4">
          <Button size="lg" next="Sam’s agent gets your question today.">Ask for an introduction</Button>
          <Button>Primary</Button>
          <Button variant="secondary" icon="plus">Secondary</Button>
          <Button variant="quiet">Quiet</Button>
          <Button variant="danger">Delete</Button>
          <Button busy busyLabel="Saving">Save</Button>
          <Button disabled>Disabled</Button>
          <ButtonLink href="/kitchen-sink" variant="secondary">Link</ButtonLink>
          <IconButton icon="bell" label="Notifications" badge={<CountBadge count={3} label="unread" className="absolute -top-1 -right-1" />} />
        </div>
      </Block>
      <Block title="Icons">
        <ul className="flex flex-wrap gap-5">{icons.map((name) => <li key={name} className="grid w-20 justify-items-center gap-1 text-[0.8125rem]"><Icon name={name} size={32} />{name}</li>)}</ul>
      </Block>
      <Block title="Choices">
        <div className="space-y-8">
          <ChoiceGroup legend="What size of group suits you?" hint="Choose one. You can change it later." value={one} onChange={setOne} options={[
            { value: 'one', label: 'One other person', description: 'Room for a real conversation.' },
            { value: 'small', label: 'A small group', description: 'Three to six people.' },
            { value: 'large', label: 'The more the merrier', disabled: true },
          ]} />
          <ChoiceGroup multiple max={3} layout="wrap" legend="What do you enjoy?" value={many} onChange={setMany} options={['walks', 'music', 'books', 'cooking', 'films'].map((value) => ({ value, label: value[0]!.toUpperCase() + value.slice(1) }))} />
          <ChoiceGroup layout="tiles" legend="Who feels right?" value={look} onChange={setLook} options={['moss', 'reed', 'quill'].map((value) => ({ value, label: value[0]!.toUpperCase() + value.slice(1), media: <Avatar avatar={value} size={110} /> }))} />
          <Segmented label="How far it goes" value={mode} onChange={setMode} options={[{ value: 'selective', label: 'Selective' }, { value: 'balanced', label: 'Balanced' }, { value: 'exploratory', label: 'Exploratory' }]} />
          <Tabs label="Discoveries" value={tab} onChange={setTab} tabs={[{ value: 'new', label: 'New', count: 2, panel: 'New ones' }, { value: 'saved', label: 'Saved', panel: 'Saved ones' }]} />
        </div>
      </Block>
      <Block title="Fields">
        <div className="space-y-6">
          <TextField label="First name" hint="The people you meet will see this." />
          <TextField label="Email" defaultValue="sam@" error="That address is not complete. It should look like name@example.com." />
          <TextField label="Password" type="password" defaultValue="correct horse" />
          <TextArea label="About you" optional maxLength={60} value={text} onChange={(event) => setText(event.target.value)} />
          <DateField label="Date of birth" hint="Say Hi For Me is for adults. Nobody else sees this." birthday value={date} onChange={setDate} />
          <p>Value: {date ?? 'none'}</p>
        </div>
      </Block>
      <Block title="Dialogs and toasts">
        <div className="flex flex-wrap gap-3">
          <Button onClick={() => setOpen('sheet')}>Open sheet</Button>
          <Button variant="secondary" onClick={() => setOpen('dialog')}>Open dialog</Button>
          <Button variant="secondary" onClick={() => toast({ message: 'Saved for later.', action: { label: 'Undo', onClick: () => toast({ message: 'Put back.' }) } })}>Show toast</Button>
          <ConfirmAction
            trigger={(show) => <Button variant="danger" onClick={show}>Delete account</Button>}
            title="Delete your account?"
            consequence="Your agent stops at once. Your chats, memories and searches are erased. This cannot be undone."
            confirmLabel="Delete my account"
            cancelLabel="Keep my account"
            typeToConfirm="DELETE"
            danger
            onConfirm={() => new Promise((_, reject) => setTimeout(() => reject(new ApiError(503, 'unavailable', 'That did not work. Nothing was deleted. Please try again.')), 600))}
          />
        </div>
        <Sheet open={open === 'sheet'} onClose={() => setOpen(null)} title="The Library" footer={<Button block onClick={() => setOpen(null)}>Close and stay here</Button>}>
          <p>People come here to learn something, or to teach it.</p>
          <TextField className="mt-4" label="What would you like to learn?" />
        </Sheet>
        <Dialog open={open === 'dialog'} onClose={() => setOpen(null)} title="A short question"><p>Centred on every screen.</p></Dialog>
      </Block>
      <Block title="Messages">
        <div className="space-y-3">
          <Banner title="Your agent is home">Send it out again whenever you like.</Banner>
          <Banner tone="success">You are signed out on this device.</Banner>
          <Banner tone="warning">You have used 3 of 3 finds this month.</Banner>
          <Banner tone="problem" action={<Button variant="secondary">Try again</Button>}>We could not save that.</Banner>
          <p>Sam <TestMemberBadge /></p>
        </div>
      </Block>
      <Block title="Agent">
        <div className="flex flex-wrap items-end gap-5">
          <Avatar size={170} />
          <SpeechBubble speaker="Moss" className="mb-10 max-w-64">I met someone who also gets up early to walk.</SpeechBubble>
          <Avatar crop="portrait" size={72} />
          <Avatar avatar="missing" size={110} alt="Fallback figure" />
        </div>
      </Block>
      <Block title="States">
        <EmptyState title="No chats yet" action={<Button variant="secondary">See who it found</Button>}>A chat opens when you and someone else both say yes.</EmptyState>
        <ErrorState error={new ApiError(0, 'offline', 'We could not reach Say Hi For Me. Check your connection and try again.')} onRetry={() => undefined} />
        <Loading label="Loading chats" className="space-y-3"><Skeleton className="h-16" /><Skeleton className="h-16 w-3/4" /></Loading>
      </Block>
    </main>
  )
}
