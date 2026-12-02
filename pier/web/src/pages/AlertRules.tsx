import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api } from '../lib/api'
import { useData } from '../lib/data'
import { Link } from '../lib/router'
import { useRole, viewerCant } from '../lib/role'
import { failed } from '../lib/actions'
import { confirm } from '../components/Dialog'
import { copy, toast } from '../components/Toast'
import { Menu, type MenuItem } from '../components/Menu'
import { Bell, Chat, ChevronLeft, Clock, Copy, Hook, Mail, Mark, Play, Plus, Rows, Warning } from '../components/Icons'
import { Paging, Problem, Skeleton, usePaged } from '../components/ui'
import { Builder, Lines, defaults, promql, unitOf, type Band, type Built, type Family } from './Metrics'
import { TelemetryOff } from './Traces'

// Alerts in Analytics: rules on a project's metrics and logs. Each is a
// query, a line its value mustn't cross for so long, and the channels its
// alert goes to. pierd checks every rule each minute (internal/rules) and
// sends one alert when a rule fires and one when it's back.

type State = '' | 'ok' | 'pending' | 'firing' | 'nodata' | 'error' | 'paused'
type Env = '' | 'production' | 'preview'
type Source = 'metrics' | 'logs'
type Op = 'over' | 'under'

export type Rule = {
  id: number
  name: string
  source: Source
  query: string
  built: Built | null
  what: string
  unit: string
  op: Op
  threshold: number
  for: number // seconds
  env: Env
  channels: string[]
  paused_at: number | null
  created_at: number
  created_by: string
  updated_at: number
  state: State
  since: number | null
  over_since: number | null
  value: number | null
  checked_at: number | null
  error: string
}
type Channel = { kind: 'email' | 'chat' | 'webhook'; name: string; set: boolean; note: string }
type Incident = { id: number; over_at: number; fired_at: number; ended_at: number | null; peak: number; sent_to: string[] }
type Message = { title: string; summary: string; facts: [string, string][]; at?: number; fixed?: boolean }
type Point = [number, number | null]
type Values = { points: Point[]; series: number; bands: { from: number; to: number; kind: 'pending' | 'firing'; open?: boolean }[]; from: number; to: number }
type Episode = { over_at: number; fired_at?: number; ended_at?: number; peak: number }
type Preview = { points: Point[]; series: number; episodes: Episode[]; from: number; to: number }

const HOURS3 = 3 * 3_600_000

// Where the page is: the list, a rule, or a rule's form. It's in the URL,
// so the browser's back button goes back through them.
type At = { page: 'list' } | { page: 'rule'; id: number } | { page: 'new'; start?: string } | { page: 'edit'; id: number }

function readAt(): At {
  const q = new URLSearchParams(location.search)
  const rule = q.get('rule')
  if (rule === 'new') return { page: 'new', start: q.get('start') ?? undefined }
  const id = Number(rule)
  if (id > 0) return q.get('edit') ? { page: 'edit', id } : { page: 'rule', id }
  return { page: 'list' }
}

function urlOf(at: At) {
  const u = new URL(location.href)
  for (const k of ['rule', 'edit', 'start', 'from', 'to', 'trace']) u.searchParams.delete(k)
  u.searchParams.set('view', 'alerts')
  if (at.page === 'new') {
    u.searchParams.set('rule', 'new')
    if (at.start) u.searchParams.set('start', at.start)
  } else if (at.page === 'rule' || at.page === 'edit') {
    u.searchParams.set('rule', String(at.id))
    if (at.page === 'edit') u.searchParams.set('edit', '1')
  }
  return u.pathname + u.search
}

export function AlertRules({ project, tabs }: { project: string; tabs: (right?: ReactNode) => ReactNode }) {
  const [at, setAt] = useState<At>(readAt)
  useEffect(() => {
    const sync = () => setAt(readAt())
    window.addEventListener('popstate', sync)
    return () => window.removeEventListener('popstate', sync)
  }, [])
  // A form opened from a page remembers it, so leaving the form goes back
  // to that page instead of adding it to the history again.
  const go = (next: At, replace = false) => {
    const form = next.page === 'new' || next.page === 'edit'
    if (replace) history.replaceState(null, '', urlOf(next))
    else history.pushState(form ? { alertsBack: true } : null, '', urlOf(next))
    setAt(next)
    window.scrollTo(0, 0)
  }
  const leave = (to: At) => {
    if ((history.state as { alertsBack?: boolean } | null)?.alertsBack) history.back()
    else go(to, true)
  }
  const base = `/api/projects/${encodeURIComponent(project)}`
  const list = useData<{ on: boolean; rules: Rule[]; channels: Channel[] }>(`${base}/alert-rules`, () => true, 30_000)
  if (list.data && !list.data.on) {
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs()}
        <TelemetryOff project={project} onOn={list.reload} />
      </main>
    )
  }
  if (at.page === 'new' || at.page === 'edit') {
    const editing = at.page === 'edit' ? list.data?.rules.find((r) => r.id === at.id) : undefined
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs()}
        {at.page === 'edit' && !list.data ? (
          <div className="panel">
            <Skeleton rows={4} tall />
          </div>
        ) : at.page === 'edit' && !editing ? (
          <Problem>There's no alert rule by that ID.</Problem>
        ) : (
          <RuleForm
            key={at.page === 'edit' ? at.id : 'new:' + (at.start ?? '')}
            project={project}
            base={base}
            start={at.page === 'new' ? at.start : undefined}
            rule={editing}
            channels={list.data?.channels ?? []}
            onCancel={() => leave(at.page === 'edit' ? { page: 'rule', id: at.id } : { page: 'list' })}
            onSaved={(r) => {
              list.reload()
              if (at.page === 'edit') leave({ page: 'rule', id: r.id })
              else go({ page: 'rule', id: r.id }, true)
            }}
          />
        )}
      </main>
    )
  }
  if (at.page === 'rule') {
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs()}
        <RulePage
          key={at.id}
          project={project}
          base={base}
          id={at.id}
          onBack={() => go({ page: 'list' })}
          onEdit={() => go({ page: 'edit', id: at.id })}
          onChanged={list.reload}
          onDeleted={() => {
            list.reload()
            go({ page: 'list' }, true)
          }}
        />
      </main>
    )
  }
  return (
    <RuleList
      project={project}
      base={base}
      tabs={tabs}
      list={list}
      onOpen={(id) => go({ page: 'rule', id })}
      onEdit={(id) => go({ page: 'edit', id })}
      onNew={(start) => go({ page: 'new', start })}
    />
  )
}

// ---- Words ------------------------------------------------------------

// amount writes a value in its unit, short: 2 s, 512 MB, 5%. It's the
// same as the alert messages pierd sends (rules.Format).
export function amount(v: number, unit: string): string {
  const trim = (n: number, places: number) => String(+n.toFixed(places))
  const time = (s: number) => {
    const a = Math.abs(s)
    if (a === 0) return '0 s'
    if (a < 1) return `${trim(s * 1000, 1)} ms`
    if (a < 60) return `${trim(s, 2)} s`
    if (a < 3600) return `${trim(s / 60, 1)} min`
    return `${trim(s / 3600, 1)} h`
  }
  const number = (n: number) => {
    const a = Math.abs(n)
    if (a >= 1e9) return `${trim(n / 1e9, 1)}G`
    if (a >= 1e6) return `${trim(n / 1e6, 1)}M`
    if (a >= 1e4) return `${trim(n / 1e3, 1)}k`
    if (a >= 100) return trim(n, 0)
    return trim(n, 2)
  }
  switch (unit) {
    case 'seconds':
      return time(v)
    case 'milliseconds':
      return time(v / 1e3)
    case 'microseconds':
      return time(v / 1e6)
    case 'nanoseconds':
      return time(v / 1e9)
    case 'bytes': {
      const a = Math.abs(v)
      if (a >= 1e9) return `${trim(v / 1e9, 1)} GB`
      if (a >= 1e6) return `${trim(v / 1e6, 0)} MB`
      if (a >= 1e3) return `${trim(v / 1e3, 0)} KB`
      return `${trim(v, 0)} bytes`
    }
    case 'ratio':
      return `${trim(v * 100, 2)}%`
    case 'percent':
      return `${trim(v, 2)}%`
    case 'per second':
      return `${number(v)}/s`
  }
  return number(v)
}

// span is a stretch of time in words: 40 sec, 11 min, 2 hours, 3 days.
function span(ms: number, long = false) {
  const m = Math.floor(ms / 60_000)
  if (m < 1) return long ? 'less than a minute' : 'under a min'
  if (m < 60) return long ? `${m} minute${m === 1 ? '' : 's'}` : `${m} min`
  const h = Math.floor(m / 60)
  if (h < 48) return `${h} hour${h === 1 ? '' : 's'}`
  const d = Math.floor(h / 24)
  return `${d} day${d === 1 ? '' : 's'}`
}

const waitWords = (s: number) => (s <= 0 ? '' : span(s * 1000, true))

const pad = (n: number) => String(n).padStart(2, '0')
const clock = (ms: number) => {
  const d = new Date(ms)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

// day names a day the way the incidents list does: Today, Yesterday, 28 Nov.
function day(ms: number, now: number) {
  const d = new Date(ms)
  const today = new Date(now)
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diff = Math.round((start(today) - start(d)) / 86_400_000)
  if (diff === 0) return 'Today'
  if (diff === 1) return 'Yesterday'
  return d.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })
}

// Code puts the parts of a sentence written `like this` in mono.
function Code({ text }: { text: string }) {
  const parts = text.split('`')
  return (
    <>
      {parts.map((p, i) =>
        i % 2 ? (
          <span key={i} className="mono rule-code">
            {p}
          </span>
        ) : (
          p
        ),
      )}
    </>
  )
}

const plain = (text: string) => text.replace(/`/g, '')

function capital(s: string) {
  if (/^[a-z][^0-9]/.test(s)) return s[0].toUpperCase() + s.slice(1)
  return s
}

// sentence is a rule's condition in words: "p95 response time of `POST
// /api/checkout` over 2 s for 5 min".
function sentence(r: Pick<Rule, 'what' | 'op' | 'threshold' | 'unit' | 'for'>, long = false) {
  const wait = r.for > 0 ? ` for ${span(r.for * 1000, long)}` : ''
  return `${capital(r.what || 'The value')} ${r.op} ${amount(r.threshold, r.unit)}${wait}`
}

const envWords: Record<Env, string> = { production: 'Production', preview: 'Previews', '': 'Production and previews' }

// sentTo says where alerts went: email and Slack.
function sentTo(names: string[]) {
  const word: Record<string, string> = { email: 'email', slack: 'Slack', discord: 'Discord', chat: 'chat', webhook: 'the webhook' }
  const w = names.map((n) => word[n] ?? n)
  if (w.length <= 1) return w[0] ?? ''
  return `${w.slice(0, -1).join(', ')} and ${w[w.length - 1]}`
}

const channelIcon = (kind: string, size = 16, color = '#A3ABBE') =>
  kind === 'email' ? <Mail size={size} color={color} /> : kind === 'chat' ? <Chat size={size} color={color} /> : <Hook size={size} color={color} />

// ---- State --------------------------------------------------------------

const stateWords: Record<State, string> = { firing: 'Firing', pending: 'Pending', nodata: 'No data', ok: 'OK', paused: 'Paused', error: "Can't check", '': 'Checking' }

function StateBadge({ r }: { r: Rule }) {
  return (
    <span className={'rule-state ' + (r.state || 'new')} data-tip={r.state === 'error' ? r.error : undefined}>
      {(r.state === 'firing' || r.state === 'pending') && <i />}
      {stateWords[r.state]}
    </span>
  )
}

function howLong(r: Rule, now: number) {
  const since = r.since ?? r.updated_at
  switch (r.state) {
    case 'firing':
      return `Firing for ${span(now - since)}`
    case 'pending': {
      const over = Math.max(1, Math.floor((now - (r.over_since ?? since)) / 60_000))
      return `Over for ${Math.min(over, Math.round(r.for / 60))} of ${Math.round(r.for / 60)} min`
    }
    case 'nodata':
      return `No data for ${span(now - since)}`
    case 'ok':
      return `OK for ${span(now - since)}`
    case 'paused':
      return `Paused ${span(now - (r.paused_at ?? since))} ago`
    case 'error':
      return "Couldn't run its query"
  }
  return 'Not checked yet'
}

// ---- The list (R1) and no rules yet (R4) --------------------------------

type Starter = { key: string; title: string; line: ReactNode; icon: ReactNode }

const starters: Starter[] = [
  { key: 'slow', title: 'Slow responses', icon: <Clock size={16} color="#A3ABBE" />, line: <>p95 response time over <b className="mono">2 s</b> for 5 minutes</> },
  { key: 'errors', title: 'Server errors', icon: <Warning size={16} color="#A3ABBE" />, line: <>More than <b className="mono">1%</b> of requests answer 5xx for 5 minutes</> },
  { key: 'lines', title: 'Error lines in logs', icon: <Rows size={16} color="#A3ABBE" />, line: <>More than <b className="mono">0</b> lines at level error in 1 minute</> },
  {
    key: 'quiet',
    title: 'No requests',
    icon: (
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="#A3ABBE" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
        <path d="M3.5 14H8L10 9.5L13 16L15 14H20.5" />
      </svg>
    ),
    line: <>Under <b className="mono">1</b> request a minute for 10 minutes</>,
  },
]

function RuleList({ project, base, tabs, list, onOpen, onEdit, onNew }: {
  project: string
  base: string
  tabs: (right?: ReactNode) => ReactNode
  list: { data: { rules: Rule[]; channels: Channel[] } | null; error: { message: string } | null; reload: () => void }
  onOpen: (id: number) => void
  onEdit: (id: number) => void
  onNew: (start?: string) => void
}) {
  const { change } = useRole()
  const rules = list.data?.rules ?? []
  const paged = usePaged(rules, 25, project)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 30_000)
    return () => window.clearInterval(t)
  }, [])
  const right = (
    <button className="btn primary medium" disabled={!change} data-tip={change ? undefined : viewerCant('make alert rules')} onClick={() => onNew()}>
      New rule
    </button>
  )
  if (list.error) {
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs(right)}
        <Problem>{list.error.message}</Problem>
      </main>
    )
  }
  if (!list.data) {
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs(right)}
        <div className="panel">
          <Skeleton rows={4} tall />
        </div>
      </main>
    )
  }
  if (rules.length === 0) {
    return (
      <main className="main" style={{ gap: 28 }}>
        {tabs(right)}
        <div className="empty rule-empty">
          <Bell size={20} color="#A3ABBE" />
          <span className="t-small t-strong">No alert rules yet</span>
          <span className="t-caption t-muted">A rule tells you once when a number crosses a line, and again when it's back.</span>
        </div>
        <section className="stack">
          <div className="rule-heading">
            <span className="t-strong">Start with one of these</span>
            <span className="t-caption t-muted">You can change everything before you save it</span>
          </div>
          <div className="panel rule-starters">
            {starters.map((s) => (
              <div key={s.key} className="rule-starter">
                <span className="rule-starter-icon">{s.icon}</span>
                <div>
                  <div className="t-small t-strong">{s.title}</div>
                  <div className="t-caption t-muted">{s.line}</div>
                </div>
                <button className="btn quiet small" disabled={!change} data-tip={change ? undefined : viewerCant('make alert rules')} onClick={() => onNew(s.key)}>
                  <Plus size={12} />
                  Use this
                </button>
              </div>
            ))}
          </div>
        </section>
      </main>
    )
  }
  const firing = rules.filter((r) => r.state === 'firing').length
  return (
    <main className="main" style={{ gap: 28 }}>
      {tabs(right)}
      <section className="stack">
        <div className="rule-heading">
          <span className="t-strong">Alert rules</span>
          <span className="t-caption t-muted">
            {rules.length} rule{rules.length === 1 ? '' : 's'}
            {firing ? `, ${firing} firing` : ''}
          </span>
        </div>
        <div className="table rule-table">
          <div className="t-head">
            <span>State</span>
            <span>Rule</span>
            <span>Last 3 hours</span>
            <span>How long</span>
            <span>Sends to</span>
            <span />
          </div>
          {paged.shown.map((r) => (
            <RuleRow key={r.id} r={r} base={base} now={now} channels={list.data!.channels} onOpen={() => onOpen(r.id)} onEdit={() => onEdit(r.id)} onChanged={list.reload} />
          ))}
        </div>
        <Paging paged={paged} noun="rule" />
        <p className="t-caption t-muted rule-note">
          Pier checks each rule every minute and sends to the channels on the <Link to="/alerts">Alerts page</Link>: one alert when a rule fires, and one when it's fixed.
        </p>
      </section>
    </main>
  )
}

function deleteItem(r: Rule, base: string, change: boolean, onDeleted: () => void): MenuItem {
  return {
    label: 'Delete',
    danger: true,
    disabled: !change,
    onSelect: async () => {
      const ok = await confirm({
        title: `Delete ${r.name}?`,
        body: r.state === 'firing' ? "It's firing. Nothing more is sent about it, not even when it's fixed." : 'Its incidents go with it.',
        action: 'Delete',
        danger: true,
        run: () => api(`${base}/alert-rules/${r.id}`, { method: 'DELETE' }),
      })
      if (ok) {
        toast(`Deleted ${r.name}`)
        onDeleted()
      }
    },
  }
}

function ruleMenu(r: Rule, base: string, change: boolean, onChanged: () => void, onEdit: () => void, onDeleted: () => void): MenuItem[] {
  const url = `${base}/alert-rules/${r.id}`
  const paused = r.state === 'paused'
  return [
    { label: 'Edit', disabled: !change, onSelect: onEdit },
    {
      label: paused ? 'Resume' : 'Pause',
      disabled: !change,
      onSelect: () =>
        api(`${url}/${paused ? 'resume' : 'pause'}`, { method: 'POST' }).then(() => {
          toast(paused ? `Resumed ${r.name}` : `Paused ${r.name}`)
          onChanged()
        }, failed),
    },
    'separator',
    deleteItem(r, base, change, onDeleted),
  ]
}

function RuleRow({ r, base, now, channels, onOpen, onEdit, onChanged }: {
  r: Rule
  base: string
  now: number
  channels: Channel[]
  onOpen: () => void
  onEdit: () => void
  onChanged: () => void
}) {
  const { change } = useRole()
  const paused = r.state === 'paused'
  const minute = now - (now % 60_000)
  const values = useData<Values>(`${base}/alert-rules/${r.id}/values?from=${minute - HOURS3}&to=${minute}`)
  return (
    <div className={'t-row clickable' + (paused ? ' rule-paused' : '')} onClick={onOpen}>
      <span>
        <StateBadge r={r} />
      </span>
      <div className="rule-what">
        <span className="t-small t-strong">{r.name}</span>
        <span className="t-caption">
          <Code text={sentence(r)} />
        </span>
      </div>
      <Spark v={values.data} r={r} />
      <span className={'t-small' + (r.state === 'firing' || r.state === 'pending' ? ' t-strong' : ' t-muted')}>{howLong(r, now)}</span>
      <span className="rule-sends">
        {r.channels.length ? (
          (['email', 'chat', 'webhook'] as const)
            .filter((k) => r.channels.includes(k))
            .map((k) => {
              const c = channels.find((x) => x.kind === k)
              return (
                <span key={k} data-tip={c?.set ? c.name : `${c?.name ?? k} isn't set up`}>
                  {channelIcon(k, 16, c?.set ? '#A3ABBE' : '#5E667B')}
                </span>
              )
            })
        ) : (
          <span className="t-note">None</span>
        )}
      </span>
      <span onClick={(e) => e.stopPropagation()}>
        <Menu label={`${r.name}'s actions`} align="end" className="icon-btn" items={ruleMenu(r, base, change, onChanged, onEdit, onChanged)} />
      </span>
    </div>
  )
}

// Spark is a rule's last 3 hours in its row: the line, its threshold, red
// where it fired and amber where it's waiting to.
function Spark({ v, r }: { v: Values | null; r: Rule }) {
  const W = 168
  const H = 32
  if (!v) return <span className="rule-spark" />
  const vals = v.points.map(([, y]) => y).filter((y): y is number => y != null)
  const lo = Math.min(r.threshold, ...vals)
  const hi = Math.max(r.threshold, ...vals)
  const pad = (hi - lo || Math.abs(hi) || 1) * 0.15
  const x = (t: number) => ((t - v.from) / (v.to - v.from || 1)) * W
  const y = (n: number) => H - 3 - ((n - (lo - pad)) / (hi + pad - (lo - pad))) * (H - 6)
  const muted = r.state === 'paused'
  const colorAt = (t: number) => {
    const b = v.bands.find((b) => t >= b.from && t <= b.to && (b.kind === 'firing' || b.open))
    if (muted || !b) return muted ? '#5E667B' : 'var(--d-blue)'
    return b.kind === 'firing' ? 'var(--d-red)' : 'var(--d-amber)'
  }
  // Segments by colour, so each stretch is drawn in its own.
  const segs: { d: string; c: string }[] = []
  let prev: { x: number; y: number } | null = null
  for (const [t, n] of v.points) {
    if (n == null) {
      prev = null
      continue
    }
    const p = { x: x(t), y: y(n) }
    const c = colorAt(t)
    if (prev) {
      const last = segs[segs.length - 1]
      if (last && last.c === c) last.d += ` L${p.x.toFixed(1)} ${p.y.toFixed(1)}`
      else segs.push({ d: `M${prev.x.toFixed(1)} ${prev.y.toFixed(1)} L${p.x.toFixed(1)} ${p.y.toFixed(1)}`, c })
    }
    prev = p
  }
  const last = [...v.points].reverse().find(([, n]) => n != null)
  const stale = last && v.points.length && v.points[v.points.length - 1][1] == null
  return (
    <svg className="rule-spark" width={W} height={H} viewBox={`0 0 ${W} ${H}`} aria-hidden>
      <path d={`M0 ${y(r.threshold).toFixed(1)}H${W}`} stroke={muted ? '#5E667B' : '#8A92A8'} strokeDasharray="3 3" />
      {segs.map((s, i) => (
        <path key={i} d={s.d} fill="none" stroke={s.c} strokeWidth="1.5" strokeLinejoin="round" />
      ))}
      {stale && last && <circle cx={x(last[0])} cy={y(last[1] as number)} r="2" fill="var(--d-blue)" />}
    </svg>
  )
}

// ---- A rule (R2) ----------------------------------------------------------

function RulePage({ project, base, id, onBack, onEdit, onChanged, onDeleted }: {
  project: string
  base: string
  id: number
  onBack: () => void
  onEdit: () => void
  onChanged: () => void
  onDeleted: () => void
}) {
  const { change } = useRole()
  const d = useData<{ on: boolean; rule: Rule; incidents: Incident[]; messages: Message[]; channels: Channel[] }>(`${base}/alert-rules/${id}`, () => true, 30_000)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 60_000)
    return () => window.clearInterval(t)
  }, [])
  const minute = now - (now % 60_000)
  const values = useData<Values>(`${base}/alert-rules/${id}/values?from=${minute - HOURS3}&to=${minute}`)
  const back = (
    <button className="tr-crumb" onClick={onBack}>
      <ChevronLeft />
      Alert rules
    </button>
  )
  if (d.error) {
    return (
      <>
        {back}
        <Problem>{d.error.message}</Problem>
      </>
    )
  }
  if (!d.data) {
    return (
      <>
        {back}
        <div className="panel">
          <Skeleton rows={5} tall />
        </div>
      </>
    )
  }
  const { rule: r, incidents, messages, channels } = d.data
  const reload = () => (d.reload(), values.reload(), onChanged())
  const paused = r.state === 'paused'
  const chat = channels.find((c) => c.kind === 'chat')
  const sends = r.channels.filter((k) => channels.find((c) => c.kind === k)?.set).map((k) => (k === 'chat' ? (chat?.name ?? 'chat') : k === 'email' ? 'email' : 'the webhook'))
  return (
    <>
      <div className="rule-top">
        <div className="stack" style={{ gap: 8 }}>
          {back}
          <div className="rule-title">
            <h1 className="t-title">{r.name}</h1>
            <StateBadge r={r} />
          </div>
          <p className="t-caption t-muted">
            <Code text={sentence(r, true)} />.
          </p>
        </div>
        <div className="rule-actions">
          <button
            className="btn quiet medium"
            disabled={!change}
            data-tip={change ? undefined : viewerCant(paused ? 'resume alert rules' : 'pause alert rules')}
            onClick={() =>
              api(`${base}/alert-rules/${r.id}/${paused ? 'resume' : 'pause'}`, { method: 'POST' }).then(() => {
                toast(paused ? `Resumed ${r.name}` : `Paused ${r.name}`)
                reload()
              }, failed)
            }
          >
            {paused ? 'Resume' : 'Pause'}
          </button>
          <button className="btn quiet medium" disabled={!change} data-tip={change ? undefined : viewerCant('change alert rules')} onClick={onEdit}>
            Edit
          </button>
          <Menu label="More" align="end" className="icon-btn" items={[deleteItem(r, base, change, onDeleted)]} />
        </div>
      </div>
      {r.state === 'error' && <Problem>Pier couldn't run this rule's query: {r.error}</Problem>}
      <section className="panel rule-chart">
        <div className="rule-chart-head">
          <span className="t-strong">Last 3 hours</span>
          <Now r={r} />
        </div>
        <RuleChart
          r={r}
          points={values.data?.points}
          problem={values.error?.message}
          bands={(values.data?.bands ?? []).map((b) => ({ ...b, label: b.kind === 'firing' ? (b.open ? `Firing since ${clock(b.from)}` : `${clock(b.from)} to ${clock(b.to)}`) : undefined }))}
          from={minute - HOURS3}
          to={minute}
        />
      </section>
      <Incidents project={project} r={r} incidents={incidents} now={now} />
      <div className="rule-grid">
        <section className="stack">
          <div className="rule-heading">
            <span className="t-strong">About this rule</span>
          </div>
          <div className="panel rule-about">
            <div className="rule-query">
              <div className="rule-query-head">
                <span className="t-caption t-muted">The query, in {r.source === 'logs' ? 'LogQL' : 'PromQL'}</span>
                <button className="rule-copy" onClick={() => copy(r.query, 'the query')}>
                  <Copy size={13} />
                  Copy
                </button>
              </div>
              <div className="mono rule-query-text">{r.query}</div>
            </div>
            <dl className="rule-facts">
              <div>
                <dt>Checked</dt>
                <dd>{paused ? 'Not while paused' : 'Every minute'}</dd>
              </div>
              <div>
                <dt>Environment</dt>
                <dd>{envWords[r.env]}</dd>
              </div>
              <div>
                <dt>Sends to</dt>
                <dd>{sends.length ? capital(sentTo(sends)) : 'Nowhere yet: it only shows here'}</dd>
              </div>
              <div>
                <dt>Made</dt>
                <dd>
                  {new Date(r.created_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: new Date(r.created_at).getFullYear() === new Date(now).getFullYear() ? undefined : 'numeric' })}
                  {r.created_by ? ` by ${r.created_by}` : ''}
                </dd>
              </div>
            </dl>
          </div>
        </section>
        <section className="stack">
          <div className="rule-heading">
            <span className="t-strong">What the alert says</span>
            <span className="t-caption t-muted">{chat?.set ? `In ${chat.name}; email sends the same words` : 'Email and webhooks send the same words'}</span>
          </div>
          <div className="panel rule-messages">
            {messages.map((m, i) => (
              <div key={i} className={'rule-msg' + (m.fixed ? ' fixed' : '')}>
                <span className="rule-msg-mark">
                  <Mark size={15} />
                </span>
                <div className="rule-msg-body">
                  <div className="rule-msg-from">
                    <b>Pier</b>
                    {m.at ? <span className="t-note">{day(m.at, now) === 'Today' ? clock(m.at) : `${day(m.at, now)}, ${clock(m.at)}`}</span> : null}
                  </div>
                  <div className="t-small t-strong">{m.title}</div>
                  <div className="t-caption">
                    <Code text={m.summary} />
                  </div>
                  {m.facts.length > 0 && (
                    <dl className="rule-msg-facts">
                      {m.facts.map(([k, v]) => (
                        <div key={k}>
                          <dt>{k}</dt>
                          <dd>{v}</dd>
                        </div>
                      ))}
                    </dl>
                  )}
                  <span className="rule-msg-button">Open in Pier</span>
                </div>
              </div>
            ))}
          </div>
        </section>
      </div>
    </>
  )
}

function Now({ r }: { r: Pick<Rule, 'value' | 'unit'> }) {
  if (r.value == null) return <span className="t-caption t-note">No value now</span>
  return (
    <span className="rule-now">
      <b className="mono">{amount(r.value, r.unit)}</b>
      <span className="t-caption t-note">now</span>
    </span>
  )
}

// RuleChart is a rule's value over time, its line, and the stretches it
// waited to fire and fired.
function RuleChart({ r, points, bands, from, to, problem, name }: {
  r: Pick<Rule, 'what' | 'unit' | 'threshold' | 'for' | 'name'>
  points?: Point[]
  bands: Band[]
  from: number
  to: number
  problem?: string
  name?: string
}) {
  const label = name ?? (plain(r.what) || r.name || 'Value')
  return (
    <>
      {problem ? (
        <div className="dash-problem rule-chart-problem">{problem}</div>
      ) : !points ? (
        <div className="rule-chart-wait">
          <Skeleton rows={3} />
        </div>
      ) : points.every(([, v]) => v == null) ? (
        <div className="rule-chart-wait t-caption t-muted">No values in the last 3 hours.</div>
      ) : (
        <Lines
          series={[{ labels: {}, values: points }]}
          names={[label]}
          from={from}
          to={to}
          unit={r.unit}
          deploys={[]}
          goal={r.threshold}
          goalLabel={`Threshold, ${amount(r.threshold, r.unit)}`}
          bands={bands}
          height={170}
        />
      )}
      <div className="rule-legend">
        <span>
          <i className="line" />
          {label}
        </span>
        {r.for > 0 && (
          <span>
            <i className="pending" />
            Over, waiting {waitWords(r.for)}
          </span>
        )}
        <span>
          <i className="firing" />
          Firing
        </span>
      </div>
    </>
  )
}

function Incidents({ project, r, incidents, now }: { project: string; r: Rule; incidents: Incident[]; now: number }) {
  const paged = usePaged(incidents, 10, r.id)
  const traces = (i: Incident) =>
    `/projects/${encodeURIComponent(project)}/analytics?view=traces&from=${i.over_at - 5 * 60_000}&to=${Math.min(now, (i.ended_at ?? now) + 5 * 60_000)}`
  return (
    <section className="stack">
      <div className="rule-heading">
        <span className="t-strong">Incidents</span>
        <span className="t-caption t-muted">
          {incidents.length === 0 ? 'None' : incidents.length === 1 ? 'Once' : `${incidents.length}`} in the last 7 days
        </span>
      </div>
      {incidents.length === 0 ? (
        <div className="panel a-empty">
          <div className="t-small">It hasn't fired in the last 7 days</div>
          <div className="t-caption t-muted">Each time it fires shows here, with how long it lasted and where the alert went.</div>
        </div>
      ) : (
        <>
          <div className="table rule-incidents">
            {paged.shown.map((i) => {
              const open = i.ended_at == null
              return (
                <div key={i.id} className="t-row">
                  <span className={'rule-dot' + (open ? ' open' : '')} />
                  <span className="t-small">
                    {day(i.fired_at, now)}, {open ? `since ${clock(i.fired_at)}` : `${clock(i.fired_at)} to ${clock(i.ended_at!)}`}
                  </span>
                  <span className="t-caption t-muted">{open ? `${span(now - i.fired_at)} so far` : span(i.ended_at! - i.fired_at)}</span>
                  <span className="t-caption">
                    {r.op === 'under' ? 'Lowest' : 'Peak'} <span className="mono">{amount(i.peak, r.unit)}</span>
                  </span>
                  <span className="t-caption t-muted">
                    {i.sent_to.length ? `Sent to ${sentTo(i.sent_to)}${open ? '' : ', and again when fixed'}` : 'Not sent: no channel was set up'}
                  </span>
                  <Link className="rule-traces" to={traces(i)}>
                    Traces from then
                  </Link>
                </div>
              )
            })}
          </div>
          <Paging paged={paged} noun="incident" />
        </>
      )}
    </section>
  )
}

// ---- A new rule, or a change (R3) --------------------------------------

type Draft = {
  name: string
  source: Source
  mode: 'builder' | 'code'
  query: string
  built?: Built
  what: string
  whatEdited: boolean // the builder stops naming it once someone has
  unit: string
  op: Op
  threshold: number
  for: number
  env: Env
  channels: string[]
}

const router = (filter = '') => `{service_name="pier", deployment_environment=~"$environment"}${filter}`

// starter fills the form for one of the four starters, or a blank query.
function starter(key: string | undefined, families: Family[], channels: Channel[]): Draft {
  const sendTo = channels.filter((c) => c.set).map((c) => c.kind)
  const base: Draft = { name: '', source: 'metrics', mode: 'builder', query: '', what: '', whatEdited: false, unit: '', op: 'over', threshold: 0, for: 300, env: 'production', channels: sendTo }
  const logs = (more: Partial<Draft>): Draft => ({ ...base, source: 'logs', mode: 'code', whatEdited: true, ...more })
  const histogram = families.find((f) => f.type === 'histogram' && /http.?server.?(request.?)?duration/.test(f.name))
  switch (key) {
    case 'slow':
      if (histogram) {
        const built: Built = { metric: histogram.name, filters: [], steps: [{ kind: 'rate', window: '5m' }, { kind: 'agg', fn: 'sum', by: [] }, { kind: 'quantile', q: 0.95 }] }
        const unit = histogram.unit ?? 'seconds'
        return { ...base, name: 'Responses are slow', built, query: promql(built, histogram), what: describe(built, histogram), unit, threshold: unit === 'milliseconds' ? 2000 : 2 }
      }
      return logs({ name: 'Responses are slow', what: 'p95 response time', unit: 'milliseconds', threshold: 2000, query: `max(quantile_over_time(0.95, ${router(' | unwrap duration_ms')} [5m]) by (service_name))` })
    case 'errors':
      return logs({
        name: 'Too many server errors',
        what: 'share of requests that answer 5xx',
        unit: 'ratio',
        threshold: 0.01,
        // No 5xx lines is a share of 0, not no data.
        query: `(sum(count_over_time(${router(' | http_response_status_code >= 500')} [5m])) or vector(0)) / sum(count_over_time(${router()} [5m]))`,
      })
    case 'lines':
      return logs({
        name: 'The app logged errors',
        what: 'error lines a minute',
        threshold: 0,
        for: 0,
        query: `sum(count_over_time({deployment_environment=~"$environment", service_name!="pier"} | detected_level="error" [1m])) or vector(0)`,
      })
    case 'quiet':
      return logs({ name: 'Requests stopped', what: 'requests a minute', op: 'under', threshold: 1, for: 600, query: `sum(count_over_time(${router()} [1m])) or vector(0)` })
  }
  const f = histogram ?? families[0]
  if (!f) return base
  const built: Built = { metric: f.name, filters: [], steps: defaults(f) }
  return { ...base, built, query: promql(built, f), what: describe(built, f), unit: unitOf(built, f), threshold: 0 }
}

// The OpenTelemetry metrics people know by another name.
const friendly: [RegExp, string][] = [
  [/^http.?server.?(request.?)?duration/, 'response time'],
  [/^http.?client.?(request.?)?duration/, 'time of outgoing requests'],
]

// describe names what a builder's query measures: "p95 response time of
// `POST /api/checkout`".
function describe(b: Built, f: Family | undefined) {
  const name = friendly.find(([re]) => re.test(b.metric))?.[1] ?? `\`${b.metric}\``
  const q = b.steps.find((s) => s.kind === 'quantile') as { q: number } | undefined
  const agg = b.steps.find((s) => s.kind === 'agg') as { fn: string } | undefined
  const rate = b.steps.some((s) => s.kind === 'rate')
  let w = name
  if (q) w = `p${Math.round(q.q * 100)} ${name}`
  else if (b.steps.some((s) => s.kind === 'average')) w = `average ${name}`
  else if (f?.type === 'histogram' || f?.type === 'summary') w = rate ? `${name} measured per second` : `${name} count`
  else if (rate) w = `${name} per second`
  else if (agg?.fn === 'max') w = `highest ${name}`
  else if (agg?.fn === 'min') w = `lowest ${name}`
  const values = b.filters.filter((x) => x.op === '=').map((x) => x.value)
  return values.length ? `${w} of \`${values.join(' ')}\`` : w
}

function draftOf(r: Rule): Draft {
  return {
    name: r.name,
    source: r.source,
    mode: r.source === 'metrics' && r.built ? 'builder' : 'code',
    query: r.query,
    built: r.built ?? undefined,
    what: r.what,
    whatEdited: true,
    unit: r.unit,
    op: r.op,
    threshold: r.threshold,
    for: r.for,
    env: r.env,
    channels: r.channels,
  }
}

// The scales a threshold can be typed in, for each unit: [label, how many
// of the unit one is].
const scales: Record<string, [string, number][]> = {
  seconds: [['ms', 0.001], ['s', 1], ['min', 60]],
  milliseconds: [['ms', 1], ['s', 1000], ['min', 60_000]],
  microseconds: [['ms', 1000], ['s', 1e6]],
  nanoseconds: [['ms', 1e6], ['s', 1e9]],
  bytes: [['bytes', 1], ['KB', 1e3], ['MB', 1e6], ['GB', 1e9]],
  ratio: [['%', 0.01]],
  percent: [['%', 1]],
  'per second': [['/s', 1], ['/min', 1 / 60]],
}

function scaleFor(unit: string, v: number): [string, number] | undefined {
  const list = scales[unit]
  if (!list?.length) return undefined
  if (list.length === 1 || v === 0) return list.find(([l]) => l === 's') ?? list[0]
  return [...list].reverse().find(([, f]) => Math.abs(v / f) >= 1) ?? list[0]
}

const waits: [number, string][] = [
  [0, 'at once'],
  [60, '1 minute'],
  [120, '2 minutes'],
  [300, '5 minutes'],
  [600, '10 minutes'],
  [900, '15 minutes'],
  [1800, '30 minutes'],
  [3600, '1 hour'],
]

const valueUnits: [string, string][] = [
  ['', 'Number'],
  ['per second', 'Per second'],
  ['milliseconds', 'Milliseconds'],
  ['seconds', 'Seconds'],
  ['bytes', 'Bytes'],
  ['ratio', 'Share, 0 to 1'],
  ['percent', 'Percent'],
]

function RuleForm({ project, base, start, rule, channels, onCancel, onSaved }: {
  project: string
  base: string
  start?: string
  rule?: Rule
  channels: Channel[]
  onCancel: () => void
  onSaved: (r: Rule) => void
}) {
  const { owner } = useRole()
  const metrics = useData<{ metrics: Family[] }>(`${base}/metrics`)
  const families = metrics.data?.metrics ?? []
  const [d, setD] = useState<Draft | null>(() => (rule ? draftOf(rule) : null))
  const [picked, setPicked] = useState(start ?? (rule ? '' : 'slow'))
  const [busy, setBusy] = useState(false)
  const [nameError, setNameError] = useState('')
  const nameRef = useRef<HTMLInputElement>(null)
  // A new rule starts once the metrics are in, so a starter can use them.
  useEffect(() => {
    if (!d && metrics.data) setD(starter(picked || undefined, families, channels))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [metrics.data])
  useEffect(() => {
    if (!d && metrics.error) setD(starter(picked === 'slow' || !picked ? 'slow' : picked, [], channels))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [metrics.error])
  const set = (more: Partial<Draft>) => setD((prev) => (prev ? { ...prev, ...more } : prev))
  const family = families.find((f) => f.name === d?.built?.metric)
  // The builder writes the query, and names it until someone does.
  useEffect(() => {
    if (!d || d.source !== 'metrics' || d.mode !== 'builder' || !d.built) return
    const q = promql(d.built, family)
    const more: Partial<Draft> = {}
    if (q !== d.query) more.query = q
    if (!d.whatEdited) {
      const w = describe(d.built, family)
      if (w !== d.what) more.what = w
      const u = unitOf(d.built, family)
      if (u !== d.unit) more.unit = u
    }
    if (Object.keys(more).length) set(more)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.built, d?.mode, d?.source, family])
  // The preview runs what's in the form, a moment after it stops changing;
  // code runs on Run.
  const [ran, setRan] = useState<{ query: string; key: string } | null>(null)
  const runKey = d ? JSON.stringify([d.source, d.query, d.op, d.threshold, d.for, d.env]) : ''
  useEffect(() => {
    if (!d || !d.query.trim()) return
    if (d.mode === 'code' && ran) return
    const t = window.setTimeout(() => setRan({ query: d.query, key: runKey }), ran ? 500 : 0)
    return () => window.clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.mode === 'builder' ? runKey : d?.query ? 'code' : '', d?.mode, ran == null])
  // The condition changing re-runs code too, with the query it last ran.
  useEffect(() => {
    if (!d || d.mode !== 'code' || !ran) return
    setRan((r) => (r ? { ...r, key: JSON.stringify([d.source, r.query, d.op, d.threshold, d.for, d.env]) } : r))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.op, d?.threshold, d?.for, d?.env, d?.source])
  const [now] = useState(() => Date.now())
  const minute = now - (now % 60_000)
  const [preview, setPreview] = useState<{ data?: Preview; problem?: string; key: string } | null>(null)
  useEffect(() => {
    if (!ran || !d) return
    let stop = false
    const body = { source: d.source, query: ran.query, what: d.what, unit: d.unit, op: d.op, threshold: d.threshold, for: d.for, env: d.env, channels: [] }
    api<Preview>(`${base}/alert-rules/preview?from=${minute - HOURS3}&to=${minute}`, { method: 'POST', body: JSON.stringify(body) }).then(
      (p) => !stop && setPreview({ data: p, key: ran.key }),
      (e) => !stop && setPreview({ problem: e instanceof Error ? e.message : "Couldn't run it", key: ran.key }),
    )
    return () => {
      stop = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [ran?.key])
  const pick = (key: string) => {
    setPicked(key)
    setNameError('')
    setRan(null)
    setPreview(null)
    setD(starter(key === 'blank' ? undefined : key, families, channels))
  }
  if (!d) {
    return (
      <div className="panel">
        <Skeleton rows={5} tall />
      </div>
    )
  }
  const episodes = preview?.data?.episodes ?? []
  const fired = episodes.filter((e) => e.fired_at).length
  const last = preview?.data ? [...preview.data.points].reverse().find(([, v]) => v != null) : undefined
  const scale = scaleFor(d.unit, d.threshold)
  const save = async () => {
    if (!d.name.trim()) {
      setNameError('Name the rule. It’s the title of every alert it sends.')
      nameRef.current?.focus()
      return
    }
    if (!d.query.trim()) {
      toast('Write the rule’s query first.', { tone: 'failed' })
      return
    }
    setBusy(true)
    const body = {
      name: d.name.trim(),
      source: d.source,
      query: d.query,
      built: d.source === 'metrics' && d.mode === 'builder' ? d.built : null,
      what: d.what,
      unit: d.unit,
      op: d.op,
      threshold: d.threshold,
      for: d.for,
      env: d.env,
      channels: d.channels.filter((k) => channels.find((c) => c.kind === k)?.set),
    }
    try {
      const saved = rule
        ? await api<Rule>(`${base}/alert-rules/${rule.id}`, { method: 'PUT', body: JSON.stringify(body) })
        : await api<Rule>(`${base}/alert-rules`, { method: 'POST', body: JSON.stringify(body) })
      toast(rule ? `Saved ${saved.name}` : `Made ${saved.name}`)
      onSaved(saved)
    } catch (e) {
      failed(e)
    } finally {
      setBusy(false)
    }
  }
  const chartBands: Band[] = episodes.flatMap((e) => {
    const to = minute
    const out: Band[] = []
    const waitEnd = e.fired_at ?? e.ended_at ?? to
    if (waitEnd > e.over_at) out.push({ from: e.over_at, to: waitEnd, kind: 'pending' })
    if (e.fired_at) out.push({ from: e.fired_at, to: e.ended_at ?? to, kind: 'firing', label: e.ended_at ? `${clock(e.fired_at)} to ${clock(e.ended_at)}` : `Firing since ${clock(e.fired_at)}` })
    return out
  })
  const stale = preview && preview.key !== runKey && d.mode === 'code'
  const back = d.op === 'over' ? 'under' : 'over'
  return (
    <>
      <div className="stack rule-head" style={{ gap: 8 }}>
        <button className="tr-crumb" onClick={onCancel}>
          <ChevronLeft />
          {rule ? rule.name : 'Alert rules'}
        </button>
        <h1 className="t-title">{rule ? 'Edit alert rule' : 'New alert rule'}</h1>
      </div>
      {!rule && (
        <div className="rule-start">
          <span className="t-caption t-muted">Start from</span>
          {[...starters.map((s) => [s.key, s.title]), ['blank', 'Blank query']].map(([k, label]) => (
            <button key={k} className={'rule-chip' + (picked === k ? ' on' : '')} onClick={() => pick(k)}>
              {label}
            </button>
          ))}
        </div>
      )}
      <section className="stack">
        <div className="rule-heading spread">
          <span className="t-strong">Query</span>
          <button className="btn quiet medium" disabled={!d.query.trim()} onClick={() => setRan({ query: d.query, key: runKey + ':' + Date.now() })}>
            <Play size={13} color="currentColor" />
            Run
          </button>
        </div>
        <div className="panel dash-queries rule-card">
          <div className="dash-query">
            <div className="m-query-head">
              <span className="m-letter">A</span>
              <input className="dash-qname rule-qname" value={plain(d.what)} placeholder="What the value is" onChange={(e) => set({ what: e.target.value, whatEdited: true })} aria-label="What the value is" />
              <div className="seg small" role="tablist" aria-label="Data">
                {(['metrics', 'logs'] as const).map((s) => (
                  <button
                    key={s}
                    role="tab"
                    aria-selected={d.source === s}
                    className={d.source === s ? 'on' : ''}
                    onClick={() => {
                      if (s === d.source) return
                      setRan(null)
                      setPreview(null)
                      if (s === 'logs') set({ source: 'logs', mode: 'code', query: '', unit: '', what: '', whatEdited: true })
                      else setD({ ...starter(undefined, families, channels), name: d.name, op: d.op, threshold: d.threshold, for: d.for, env: d.env, channels: d.channels })
                    }}
                  >
                    {s === 'metrics' ? 'Metrics' : 'Logs'}
                  </button>
                ))}
              </div>
              {d.source === 'metrics' && (
                <div className="seg small" role="tablist" aria-label="Write it with">
                  {(['builder', 'code'] as const).map((m) => (
                    <button
                      key={m}
                      role="tab"
                      aria-selected={d.mode === m}
                      className={d.mode === m ? 'on' : ''}
                      onClick={() => {
                        if (m === d.mode) return
                        if (m === 'builder' && !d.built) {
                          const f = families.find((x) => x.type === 'histogram') ?? families[0]
                          if (f) set({ mode: m, built: { metric: f.name, filters: [], steps: defaults(f) } })
                          return
                        }
                        set({ mode: m })
                      }}
                    >
                      {m === 'builder' ? 'Builder' : 'Code'}
                    </button>
                  ))}
                </div>
              )}
            </div>
            {d.source === 'metrics' && d.mode === 'builder' ? (
              d.built ? (
                <>
                  <Builder project={project} families={families} built={d.built} setBuilt={(b) => set({ built: b })} family={family} />
                  <div className="rule-query rule-built">
                    <div className="rule-query-head">
                      <span className="t-caption t-muted">The query this builds, in PromQL</span>
                      <button className="rule-copy" onClick={() => copy(d.query, 'the query')}>
                        <Copy size={13} />
                        Copy
                      </button>
                    </div>
                    <div className="mono rule-query-text">{d.query}</div>
                  </div>
                </>
              ) : (
                <div className="dash-problem">{metrics.data ? 'No metrics yet. Apps send them through OpenTelemetry, or write a query on Logs.' : 'Loading metrics'}</div>
              )
            ) : (
              <>
                <textarea
                  className="m-code mono"
                  value={d.query}
                  spellCheck={false}
                  rows={Math.min(8, Math.max(3, d.query.split('\n').length + 1))}
                  placeholder={d.source === 'logs' ? 'sum(count_over_time({deployment_environment=~"$environment", service_name="api"} |= "timeout" [5m]))' : 'histogram_quantile(0.95, sum by (le) (rate(http_server_request_duration_seconds_bucket[5m])))'}
                  onChange={(e) => set({ query: e.target.value })}
                  onKeyDown={(e) => {
                    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') setRan({ query: d.query, key: runKey + ':' + Date.now() })
                  }}
                />
                <div className="dash-queries-foot">
                  <span className="t-caption t-note">
                    {d.source === 'logs' ? 'A metric query, like count_over_time. $environment is the environment below.' : 'Pier keeps it to this project and the environment below.'} ⌘ Enter runs it.
                  </span>
                </div>
              </>
            )}
          </div>
        </div>
      </section>
      <section className="stack">
        <div className="rule-heading">
          <span className="t-strong">Preview</span>
          <span className="t-caption t-muted">
            {!preview?.data ? '' : fired === 0 ? "It wouldn't have fired in the last 3 hours" : `It would have fired ${fired === 1 ? 'once' : fired === 2 ? 'twice' : `${fired} times`}`}
            {stale ? '. Run the query to see it again' : ''}
          </span>
        </div>
        <section className="panel rule-chart">
          <div className="rule-chart-head">
            <div>
              <div className="t-strong">{capital(plain(d.what)) || 'The value'}</div>
              <div className="t-caption t-muted">Last 3 hours, with the condition below.</div>
            </div>
            {last && <Now r={{ value: last[1], unit: d.unit }} />}
          </div>
          {!ran && !preview ? (
            <div className="rule-chart-wait t-caption t-muted">{d.mode === 'code' ? 'Run the query to see where it would have fired.' : 'Pick a metric to see it here.'}</div>
          ) : (
            <RuleChart r={d} points={preview?.data?.points} problem={preview?.problem} bands={chartBands} from={minute - HOURS3} to={minute} name={capital(plain(d.what)) || 'Value'} />
          )}
          {preview?.data && preview.data.series > 1 && <div className="t-caption t-note rule-chart-note">The query returns {preview.data.series} series; the rule watches the {d.op === 'over' ? 'highest' : 'lowest'} at each minute.</div>}
        </section>
      </section>
      <div className="rule-grid wide-left">
        <section className="stack">
          <div className="rule-heading">
            <span className="t-strong">Condition</span>
          </div>
          <div className="panel rule-condition">
            <div className="rule-when">
              <span>Alert when the value is</span>
              <select className="input" value={d.op} onChange={(e) => set({ op: e.target.value as Op })} aria-label="Over or under">
                <option value="over">over</option>
                <option value="under">under</option>
              </select>
              <Threshold value={d.threshold} unit={d.unit} scale={scale} onChange={(v) => set({ threshold: v })} />
              <span>{d.for > 0 ? 'for' : ''}</span>
              <select className="input" value={d.for} onChange={(e) => set({ for: Number(e.target.value) })} aria-label="For how long">
                {waits.map(([s, l]) => (
                  <option key={s} value={s}>
                    {l}
                  </option>
                ))}
              </select>
            </div>
            <p className="t-caption t-muted">
              Checked every minute. {d.for > 0 ? `It fires after ${waitWords(d.for)} ${d.op} in a row` : `It fires as soon as it's ${d.op}`}, and sends again once it's back {back}.
            </p>
            {d.mode === 'code' && (
              <label className="field">
                <span className="field-label">The value is in</span>
                <select className="input" value={d.unit} onChange={(e) => set({ unit: e.target.value })}>
                  {valueUnits.map(([k, l]) => (
                    <option key={k} value={k}>
                      {l}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <label className={'field' + (nameError ? ' error' : '')}>
              <span className="field-label">Name</span>
              <input ref={nameRef} className="input" value={d.name} maxLength={80} placeholder="Checkout is slow" onChange={(e) => (set({ name: e.target.value }), setNameError(''))} />
              {nameError ? <span className="field-message">{nameError}</span> : <span className="t-caption t-muted">It's the title of every message this rule sends.</span>}
            </label>
            <div className="field">
              <span className="field-label">Environment</span>
              <div className="seg">
                {(
                  [
                    ['production', 'Production'],
                    ['preview', 'Preview'],
                    ['', 'Both'],
                  ] as [Env, string][]
                ).map(([k, l]) => (
                  <button key={k} type="button" className={d.env === k ? 'on' : ''} onClick={() => set({ env: k })}>
                    {l}
                  </button>
                ))}
              </div>
            </div>
          </div>
        </section>
        <section className="stack">
          <div className="rule-heading">
            <span className="t-strong">Where it goes</span>
          </div>
          <div className="panel rule-channels">
            {channels.map((c) => (
              <label key={c.kind} className={'rule-channel' + (c.set ? '' : ' unset')}>
                <span className="check">
                  <input
                    type="checkbox"
                    disabled={!c.set}
                    checked={c.set && d.channels.includes(c.kind)}
                    onChange={(e) => set({ channels: e.target.checked ? [...d.channels, c.kind] : d.channels.filter((k) => k !== c.kind) })}
                  />
                </span>
                <span className="rule-channel-icon">{channelIcon(c.kind, 16, c.set ? '#ECEEF4' : '#8A92A8')}</span>
                <span className="rule-channel-text">
                  <span className="t-small">{c.name}</span>
                  <span className="t-caption t-muted">{c.note}</span>
                </span>
                {!c.set && owner && (
                  <Link className="btn quiet small" to="/alerts">
                    Set up
                  </Link>
                )}
              </label>
            ))}
          </div>
        </section>
      </div>
      <div className="rule-foot">
        <button className="btn quiet medium" onClick={onCancel}>
          Cancel
        </button>
        <button className="btn primary medium" disabled={busy} onClick={save}>
          {rule ? 'Save rule' : 'Create rule'}
        </button>
      </div>
    </>
  )
}

// Threshold is the line, typed in the scale that reads best: 2 s, not
// 2000 ms.
function Threshold({ value, unit, scale, onChange }: { value: number; unit: string; scale?: [string, number]; onChange: (v: number) => void }) {
  const [by, setBy] = useState<[string, number] | undefined>(scale)
  const options = scales[unit] ?? []
  const active = by && options.some(([l]) => l === by[0]) ? by : scale
  const factor = active?.[1] ?? 1
  const shown = useMemo(() => String(+(value / factor).toPrecision(6)), [value, factor])
  const [text, setText] = useState(shown)
  useEffect(() => {
    if (Number(text) * factor !== value) setText(shown)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shown])
  return (
    <span className="rule-threshold">
      <input
        className="input mono"
        inputMode="decimal"
        value={text}
        aria-label="The line"
        onChange={(e) => {
          setText(e.target.value)
          const n = Number(e.target.value)
          if (e.target.value.trim() !== '' && !isNaN(n)) onChange(n * factor)
        }}
      />
      {options.length > 1 ? (
        <select
          className="input"
          value={active?.[0]}
          aria-label="Unit"
          onChange={(e) => {
            const next = options.find(([l]) => l === e.target.value)!
            setBy(next)
            const n = Number(text)
            if (!isNaN(n)) onChange(n * next[1])
          }}
        >
          {options.map(([l]) => (
            <option key={l} value={l}>
              {l}
            </option>
          ))}
        </select>
      ) : options.length === 1 ? (
        <span className="rule-unit">{options[0][0]}</span>
      ) : null}
    </span>
  )
}
