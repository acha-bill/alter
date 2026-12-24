import { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import {
  Activity,
  Bell,
  BookOpen,
  ChevronRight,
  Earth,
  Flag,
  LayoutDashboard,
  LogOut,
  Menu,
  PawPrint,
  RefreshCw,
  ShieldCheck,
  Users,
  X,
} from 'lucide-react'
import { login, logout, Problem, queryClient, useRead, type Session } from './api'
import { Failure } from './ui'
import { Dashboard, HealthPage, Notifications } from './overview'
import { Admins, Audit, Members, Reports } from './people'
import { World } from './world'
import './style.css'

const sections = [
  {
    label: 'Workspace',
    links: [
      ['overview', 'Overview', LayoutDashboard],
      ['members', 'Members', Users],
      ['moderation', 'Moderation', Flag],
      ['notifications', 'Notifications', Bell],
    ],
  },
  {
    label: 'Island',
    links: [
      ['world', 'World', Earth],
      ['residents', 'Residents', PawPrint],
    ],
  },
  {
    label: 'Management',
    links: [
      ['health', 'System health', Activity],
      ['admins', 'Administrators', ShieldCheck],
      ['audit', 'Audit log', BookOpen],
    ],
  },
] as const
const links = sections.flatMap((section) => [...section.links])

function Brand() {
  return (
    <div className="brand">
      <img width={36} height={36} src="/art/favicon.png" alt="" />
      <div>
        Say Hi For Me<span>Administration</span>
      </div>
    </div>
  )
}
function App() {
  const session = useRead<Session>('/session', 60_000)
  const [route, setRoute] = useState(location.hash)
  const [open, setOpen] = useState(false)
  const [expired, setExpired] = useState(false)
  const slug = route.split('/')[1] || 'overview'
  const current = links.find(([id]) => id === slug)
  useEffect(() => {
    const navigate = () => {
      setOpen(false)
      setRoute(location.hash)
      window.scrollTo(0, 0)
    }
    const escape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    const desktop = matchMedia('(min-width: 941px)')
    const resized = () => {
      if (desktop.matches) setOpen(false)
    }
    desktop.addEventListener('change', resized)
    window.addEventListener('hashchange', navigate)
    window.addEventListener('keydown', escape)
    return () => {
      desktop.removeEventListener('change', resized)
      window.removeEventListener('hashchange', navigate)
      window.removeEventListener('keydown', escape)
    }
  }, [])
  useEffect(() => {
    document.title = (current?.[1] || 'Page not found') + ' · Say Hi For Me Administration'
  }, [current])
  useEffect(() => {
    if (!session.data?.expires_at) return
    const timer = setTimeout(
      () => {
        queryClient.clear()
        setExpired(true)
      },
      Math.max(0, Date.parse(session.data.expires_at) - Date.now()),
    )
    return () => clearTimeout(timer)
  }, [session.data?.expires_at])
  useEffect(() => {
    const invalidate = (error: unknown) => {
      if (error instanceof Problem && error.status === 401) setExpired(true)
      if (
        error instanceof Problem &&
        error.status === 403 &&
        session.data &&
        !queryClient.isFetching({ queryKey: ['/session'] })
      )
        void queryClient.invalidateQueries({ queryKey: ['/session'] })
    }
    const q = queryClient.getQueryCache().subscribe((event) => {
      if (event.type === 'updated' && event.query.queryKey[0] !== '/session') invalidate(event.query.state.error)
    })
    const m = queryClient.getMutationCache().subscribe((event) => {
      if (event.type === 'updated') invalidate(event.mutation.state.error)
    })
    return () => {
      q()
      m()
    }
  }, [session.data])
  if (expired || !session.data || session.isError)
    return (
      <main className="gate">
        <section className="panel stack">
          <Brand />
          {expired ? (
            <>
              <h1>Sign in again</h1>
              <p>Your admin session has ended. Confirm your identity to continue.</p>
              <a className="button primary" href={login}>
                Sign in
              </a>
            </>
          ) : session.isError ? (
            <>
              <h1>Administrator access required</h1>
              <Failure error={session.error} retry={() => void session.refetch()} />
              <a href={logout}>Use another account</a>
            </>
          ) : (
            <p role="status">Checking administrator access…</p>
          )}
        </section>
      </main>
    )
  const me = session.data
  const pages = {
    overview: <Dashboard />,
    members: <Members />,
    moderation: <Reports />,
    notifications: <Notifications />,
    health: <HealthPage />,
    world: <World />,
    residents: <World residents />,
    admins: <Admins me={me} />,
    audit: <Audit />,
  }
  return (
    <div className="layout">
      <a
        className="skip"
        href="#main"
        onClick={(event) => {
          event.preventDefault()
          document.getElementById('main')?.focus()
        }}
      >
        Skip to content
      </a>
      <div className="mobile-bar" inert={open}>
        <Brand />
        <button
          type="button"
          className="icon"
          aria-label="Open navigation"
          aria-expanded={open}
          onClick={() => setOpen(true)}
        >
          <Menu />
        </button>
      </div>
      {open && (
        <button
          tabIndex={-1}
          type="button"
          className="overlay"
          aria-label="Close navigation"
          onClick={() => setOpen(false)}
        />
      )}
      <aside className={open ? 'sidebar open' : 'sidebar'}>
        <div className="sidebar-top">
          <Brand />
          <button className="icon plain mobile" aria-label="Close menu" onClick={() => setOpen(false)}>
            <X />
          </button>
        </div>
        <nav aria-label="Administration">
          {sections.map((section) => (
            <div key={section.label}>
              <h2>{section.label}</h2>
              {section.links.map(([id, label, Icon]) => (
                <a
                  onClick={() => setOpen(false)}
                  href={'#/' + id}
                  key={id}
                  aria-current={id === slug ? 'page' : undefined}
                >
                  <Icon />
                  {label}
                </a>
              ))}
            </div>
          ))}
        </nav>
        <div className="account">
          <div className="identity">
            <b>{me.name || 'Administrator'}</b>
            <small>{me.email}</small>
          </div>
          <a href={logout} aria-label="Sign out" title="Sign out">
            <LogOut />
          </a>
        </div>
      </aside>
      <main id="main" className="content" tabIndex={-1} inert={open}>
        <div className="topline">
          <span>Administration</span>
          <ChevronRight />
          <span>{current?.[1] || 'Missing page'}</span>
          <button type="button" className="plain" onClick={() => void queryClient.invalidateQueries()}>
            <RefreshCw />
            Refresh
          </button>
        </div>
        <div key={slug}>
          {current ? (
            pages[current[0]]
          ) : (
            <>
              <h1>Page not found</h1>
              <a href="#/overview">Go to overview</a>
            </>
          )}
        </div>
      </main>
    </div>
  )
}
createRoot(document.getElementById('root')!).render(
  <QueryClientProvider client={queryClient}>
    <App />
  </QueryClientProvider>,
)
