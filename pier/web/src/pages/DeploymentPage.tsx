import { useEffect, useRef, useState } from 'react'
import type { Address, ContainerStatus, Deployment, Health, LogLine } from '../lib/api'
import { api, ApiError } from '../lib/api'
import { promote, redeploy, restart } from '../lib/actions'
import { useData } from '../lib/data'
import { ago, plural, seconds, short, size } from '../lib/format'
import { Link } from '../lib/router'
import * as I from '../components/Icons'
import { Menu, type MenuItem } from '../components/Menu'
import { Spinner, useBusy } from '../components/Spinner'
import { copy } from '../components/Toast'
import { deploymentStatus, Problem, Skeleton, When } from '../components/ui'
import { StatusFlaps } from '../flap/Flaps'
import { Gate, useRole, viewerCant } from '../lib/role'
import { HealthLines } from '../components/Health'

type Detail = { deployment: Deployment; addresses: Address[]; container?: ContainerStatus | null; health?: Health | null }

// DeploymentPage is one deployment (D3, D4, E3): what it is, where it's
// served, and its build log, which follows the build while it runs.
export function DeploymentPage({ project, id, now, host, current, branch }: {
  project: string
  id: string
  now: number
  host: string // the project's production address
  current?: string // the deployment production serves now
  branch: string // the branch that deploys to production
}) {
  const { data, error, reload } = useData<Detail>(
    `/api/projects/${project}/deployments/${id}`,
    (d) => d.deployment.status === 'building' || d.container?.state === 'restarting' || !!d.health,
    // A server production serves is checked every 30 seconds, so its page
    // keeps up with that; a build or a restart is followed closely.
    (d) => (d.deployment.status === 'building' || d.container?.state === 'restarting' || d.health?.state === 'restarting' ? 1500 : 10_000),
  )
  const [busy, run] = useBusy<'restart'>()
  const { change } = useRole()
  if (error) {
    return (
      <main className="main">
        <Problem>{error.status === 404 ? `${project} has no deployment ${id}.` : error.message}</Problem>
      </main>
    )
  }
  if (!data) {
    return (
      <main className="main">
        <div className="panel">
          <Skeleton rows={4} tall />
        </div>
      </main>
    )
  }
  const d = data.deployment
  const st = deploymentStatus(d)
  const building = d.status === 'building'
  const ready = d.status === 'ready'
  const env = d.target === 'production' ? 'Production' : 'Preview'
  const live = data.addresses.find((a) => a.kind !== 'deployment')
  const visit = (live ?? data.addresses[0])?.url
  const target = { project, host, current, branch }
  const stopped = data.container?.state === 'exited'
  // A viewer's menu has only what looks.
  const more: MenuItem[] = [
    ...(!building && change
      ? [{ label: 'Redeploy', icon: <I.Redeploy color="#A3ABBE" />, onSelect: () => redeploy(target, d) } as MenuItem]
      : []),
    ...(ready && d.runtime && change
      ? [
          {
            label: stopped ? 'Start the container' : 'Restart the container',
            icon: <I.RollBack color="#A3ABBE" />,
            onSelect: () => run('restart', () => restart(project, d.id, reload, stopped)),
          } as MenuItem,
        ]
      : []),
    ...(visit ? [{ label: 'Copy address', icon: <I.Copy />, onSelect: () => copy(visit) } as MenuItem] : []),
  ]

  return (
    <main className="main" style={{ gap: 24 }}>
      <nav className="breadcrumb" aria-label="Breadcrumb">
        <Link to={`/projects/${project}`}>Deployments</Link>
        <I.ChevronRight />
        <span className="mono" style={{ color: 'var(--d-text)' }}>
          {d.id}
        </span>
      </nav>

      <section className="panel">
        <div className="card-head">
          <h2 className="t-small t-strong">Deployment details</h2>
          <div className="card-actions">
            {ready && d.role !== 'production' && (
              <Gate allow={change} reason={viewerCant('promote deployments')}>
                <button className="btn primary" onClick={() => promote(target, d, reload)}>
                  Promote to production
                </button>
              </Gate>
            )}
            {ready && visit && (
              <a className="btn quiet visit" href={visit} target="_blank" rel="noreferrer">
                Visit
                <I.Visit />
              </a>
            )}
            {more.length > 0 && <Menu label={`More actions for ${d.id}`} items={more} />}
          </div>
        </div>
        <div className="card-body">
          <Preview d={d} url={data.addresses.find((a) => a.kind === 'deployment')?.url} />
          <div className="details">
            <div className="details-row">
              <Field label="Created">
                <When at={d.created_at} now={now} />
              </Field>
              <Field label="Status">
                <span className="line">
                  <StatusFlaps status={st.swatch} word={st.word} />
                  {building && <Spinner className="building" />}
                </span>
              </Field>
              <Field label="Duration">
                {building ? `${seconds(now - new Date(d.created_at).getTime())} so far` : seconds(d.build_ms)}
              </Field>
              <Field label="Environment">{env}</Field>
            </div>
            {data.container && (
              <Field label="Container">
                <ContainerSummary
                  c={data.container}
                  now={now}
                  sleeps={d.role === 'kept' || d.role === 'preview'}
                  asked={busy === 'restart' ? (stopped ? 'Starting…' : 'Restarting…') : ''}
                />
              </Field>
            )}
            {data.health && (
              <Field label="Health check">
                <HealthLines h={data.health} now={now} />
              </Field>
            )}
            <Field label="Domains">
              {data.addresses.length === 0 ? (
                <span className="t-muted">{building ? 'Given once the build works.' : 'None. A failed build gets no address.'}</span>
              ) : (
                data.addresses.map((a, i) => (
                  <span key={a.host} className="line">
                    <a className={'mono' + (i === 0 ? '' : ' t-muted')} href={a.url} target="_blank" rel="noreferrer">
                      {a.host}
                    </a>
                    <button className="copy" onClick={() => copy(a.url)} aria-label={`Copy ${a.host}`} data-tip="Copy address">
                      <I.Copy size={14} />
                    </button>
                  </span>
                ))
              )}
            </Field>
            <Field label="Source">
              {d.source === 'cli' && (
                <span className="t-muted">{d.sent_by ? `Uploaded by ${d.sent_by} with pier deploy` : 'Uploaded with pier deploy'}</span>
              )}
              {d.source !== 'cli' && d.sent_by && <span className="t-muted">Rebuilt by {d.sent_by}</span>}
              {d.branch && (
                <span className="line">
                  <I.Branch />
                  <span className="mono">{d.branch}</span>
                </span>
              )}
              {(d.commit || d.message) && (
                <span className="line">
                  <I.Commit />
                  {d.commit && <span className="mono t-muted">{short(d.commit)}</span>}
                  <span>{d.message}</span>
                </span>
              )}
            </Field>
          </div>
        </div>
      </section>

      <Sections project={project} d={d} />
    </main>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="detail">
      <span className="t-note">{label}</span>
      <div className="t-caption" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
        {children}
      </div>
    </div>
  )
}

function ContainerSummary({ c, now, sleeps, asked }: {
  c: ContainerStatus
  now: number
  sleeps: boolean
  asked: string // a restart or start asked for from the menu, while pierd does it
}) {
  if (asked) {
    return (
      <span className="line">
        <Spinner className="warning" />
        <span>{asked}</span>
      </span>
    )
  }
  // Pier puts a container to sleep when nothing serves its deployment any
  // more, or nobody has visited a preview for a while, to save memory. The
  // next visit wakes it. That's a rest, not a failure, so it doesn't read as one.
  const resting = sleeps && c.state === 'exited' && !c.oom_killed
  const swatch =
    c.state === 'running' && c.health !== 'unhealthy'
      ? 'done'
      : c.state === 'restarting' || c.health === 'starting'
        ? 'warning'
        : c.state === 'not_found' || resting
          ? ''
          : 'failed'
  if (resting) {
    return (
      <span className="line">
        <i className="swatch" aria-hidden />
        <span>Asleep</span>
        <span className="t-muted">The next visit to its address starts it again.</span>
      </span>
    )
  }
  const label =
    c.state === 'oom_killed'
      ? 'Out of memory (OOM killed)'
      : c.state === 'running'
        ? c.health === 'unhealthy'
          ? 'Running (unhealthy)'
          : 'Running'
        : c.state === 'restarting'
          ? 'Restarting'
          : c.state === 'not_found'
            ? 'Container removed'
            : `Stopped (exit ${c.exit_code ?? 0})`
  const parts: string[] = []
  if (c.memory_limit_mb) {
    parts.push(c.memory_limit_mb >= 1024 && c.memory_limit_mb % 1024 === 0 ? `${c.memory_limit_mb / 1024} GB RAM` : `${c.memory_limit_mb} MB RAM`)
  }
  if (c.cpu_limit) parts.push(`${c.cpu_limit} vCPU`)
  if (c.restarts) parts.push(plural(c.restarts, 'restart'))
  if (c.oom_killed && c.state !== 'oom_killed') parts.push('OOM killed')
  if (c.state === 'running' && c.started_at) parts.push(`started ${ago(c.started_at, now).toLowerCase()}`)
  // A container on its way up turns where its swatch would be.
  const coming = c.state === 'restarting' || (c.state === 'running' && c.health === 'starting')
  return (
    <span className="line">
      {coming ? <Spinner className="warning" /> : <i className={swatch ? 'swatch ' + swatch : 'swatch'} aria-hidden />}
      <span>{label}</span>
      {parts.length > 0 && <span className="t-muted">{parts.join(', ')}</span>}
    </span>
  )
}

function Preview({ d, url }: { d: Deployment; url?: string }) {
  if (d.status === 'failed') {
    return (
      <div className="preview-box failed">
        <span className="t-caption t-strong" style={{ color: 'var(--d-red-text)' }}>
          Build failed
        </span>
        <span className="t-caption t-muted" style={{ marginTop: 4 }}>
          {d.error}
        </span>
      </div>
    )
  }
  if (d.status === 'building' || !url) {
    return (
      <div className="preview-box">
        <span className="t-note">The preview appears once it's live</span>
      </div>
    )
  }
  return (
    <a className="preview-box" href={url} target="_blank" rel="noreferrer" aria-label={`Open ${d.id}`}>
      <iframe src={url} title={`Preview of ${d.id}`} tabIndex={-1} loading="lazy" sandbox="allow-scripts" />
    </a>
  )
}

function Sections({ project, d }: { project: string; d: Deployment }) {
  const building = d.status === 'building'
  const [open, setOpen] = useState(d.status !== 'ready')
  const [lines, setLines] = useState<LogLine[]>([])
  const next = useRef(0)

  useEffect(() => {
    setLines([])
    next.current = 0
  }, [d.id])

  useEffect(() => {
    let stopped = false
    let timer: number | undefined
    const pull = async () => {
      try {
        const r = await api<{ lines: LogLine[]; next: number; done: boolean }>(
          `/api/projects/${project}/deployments/${d.id}/log?from=${next.current}`,
        )
        if (stopped) return
        if (r.lines.length) {
          next.current = r.next
          setLines((ls) => [...ls, ...r.lines])
        }
        if (!r.done) timer = window.setTimeout(pull, 1000)
      } catch {
        if (!stopped) timer = window.setTimeout(pull, 3000)
      }
    }
    pull()
    return () => {
      stopped = true
      window.clearTimeout(timer)
    }
  }, [project, d.id, building])

  useEffect(() => {
    if (d.status === 'failed') setOpen(true)
  }, [d.status])

  const errors = lines.filter(isError).length
  const meta = lines.length === 0 ? '' : plural(lines.length, 'line') + (errors ? `, ${plural(errors, 'error')}` : '')

  return (
    <section className="sections">
      <button className={'section-row' + (open ? ' open' : '')} onClick={() => setOpen(!open)} aria-expanded={open}>
        <I.Disclosure />
        <span className="title">Build log</span>
        <span className="t-note">{meta}</span>
        <span className="mono t-caption" style={{ color: 'var(--d-note)' }}>
          {building ? '' : seconds(d.build_ms)}
        </span>
        {building ? <I.Working /> : d.status === 'failed' ? <I.FailedMark /> : <I.Done />}
      </button>
      {open && (
        <div className="section-body">
          <Log lines={lines} following={building} />
        </div>
      )}
      {d.runtime && d.status === 'ready' && <RuntimeLogSection project={project} id={d.id} />}
      <div className="section-row" style={{ cursor: 'default', opacity: d.status === 'ready' ? 1 : 0.6 }}>
        <span style={{ width: 14 }} />
        <span className="title">Output</span>
        <span className="t-note">
          {d.status === 'ready'
            ? d.runtime ? `An HTTP server, built with ${d.framework}` : `${plural(d.files, 'file')}, ${size(d.bytes)}${d.framework ? `, built with ${d.framework}` : ''}`
            : d.status === 'building'
              ? 'Waiting for the build'
              : 'Skipped'}
        </span>
      </div>
    </section>
  )
}

function isError(l: LogLine) {
  return (l.tag === 'build' || l.tag === 'app' || l.tag === 'pier') && /\b(error|ERR!|failed|fatal)\b/i.test(l.text) && !/\b0 errors?\b/i.test(l.text)
}

function Log({ lines, following }: { lines: LogLine[]; following: boolean }) {
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const el = box.current
    if (el && following) el.scrollTop = el.scrollHeight
  }, [lines.length, following])
  if (lines.length === 0) {
    return <div className="log-empty">{following ? 'Waiting for the first line…' : 'This build kept no log.'}</div>
  }
  return (
    <div className="log" ref={box}>
      {lines.map((l, i) => (
        <div key={i} className={'line' + (isError(l) ? ' error' : '')}>
          <span className="time">{(l.ms / 1000).toFixed(2)}</span>
          {/* .app is the dashboard's own frame, so the app's lines wear the build's colour. */}
          <span className={'tag ' + (l.tag === 'app' ? 'build' : l.tag)}>{l.tag}</span>
          <span className={'text' + (l.text.startsWith('$ ') ? ' cmd' : '')}>{l.text}</span>
        </div>
      ))}
    </div>
  )
}

type RuntimeLine = { at?: string; stream: string; text: string }

function RuntimeLogSection({ project, id }: { project: string; id: string }) {
  const [open, setOpen] = useState(false)
  const [lines, setLines] = useState<RuntimeLine[]>([])
  const [err, setErr] = useState('')
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setLines([])
    setErr('')
  }, [id])

  useEffect(() => {
    if (!open) return
    let stopped = false
    let timer: number | undefined
    const pull = async () => {
      try {
        const r = await api<{ lines: RuntimeLine[] }>(
          `/api/projects/${encodeURIComponent(project)}/deployments/${encodeURIComponent(id)}/runtime-log?tail=200`,
        )
        if (stopped) return
        setLines(r.lines)
        setErr('')
      } catch (e) {
        if (!stopped) setErr(e instanceof ApiError ? e.message : "Can't reach pierd.")
      }
      if (!stopped) timer = window.setTimeout(pull, 2000)
    }
    pull()
    return () => {
      stopped = true
      window.clearTimeout(timer)
    }
  }, [project, id, open])

  useEffect(() => {
    if (open && box.current) box.current.scrollTop = box.current.scrollHeight
  }, [lines.length, open])

  return (
    <>
      <button className={'section-row' + (open ? ' open' : '')} onClick={() => setOpen(!open)} aria-expanded={open}>
        <I.Disclosure />
        <span className="title">Runtime logs</span>
        <span className="t-note">{lines.length ? plural(lines.length, 'line') : 'stdout and stderr'}</span>
      </button>
      {open && (
        <div className="section-body">
          {err ? (
            <div className="log-empty">{err}</div>
          ) : lines.length === 0 ? (
            <div className="log-empty">No container output yet.</div>
          ) : (
            <div className="log" ref={box}>
              {lines.map((l, i) => (
                <div key={i} className={'line' + (l.stream === 'stderr' ? ' error' : '')}>
                  <span className="time">{l.at ? l.at.slice(11, 19) : ''}</span>
                  <span className={'tag ' + (l.stream === 'stderr' ? 'build' : 'pier')}>{l.stream}</span>
                  <span className="text">{l.text}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </>
  )
}
