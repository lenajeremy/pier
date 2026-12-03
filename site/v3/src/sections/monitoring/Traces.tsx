import { useState } from 'react'
import { Heading } from '../../components/Heading'
import { Logo } from '../../components/Logo'
import { dur, useRequest, Waterfall } from '../../components/Waterfall'
import { useInView } from '../../lib/motion'
import { trace } from '../../story'
import d from '../Dashboard.module.css'
import k from '../Kinds.module.css'
import s from './Traces.module.css'

const tabs = ['Overview', 'Logs', 'Traces', 'Metrics', 'Dashboards', 'Alerts', 'Events']
const level = { info: 'var(--faint)', warn: 'var(--amber)' } as Record<string, string>

/** One slow checkout, played at the speed it ran: the visitor waits for the
 * query as the shopper did. After that, any span can be opened. */
export function Traces() {
  const { ref, seen } = useInView<HTMLDivElement>({ margin: '0px 0px -35% 0px' })
  const t = useRequest(seen)
  const [at, setAt] = useState(trace.slow)
  const span = trace.spans[at]
  const done = Math.min(Math.max(t - span.at, 0), span.ms)

  return (
    <section id="traces" className={k.section} aria-labelledby="traces-title">
      <div className={k.head}>
        <Heading id="traces-title" text="See where the time went." className={k.title} />
        <p className={k.lede}>
          Pier starts a trace for every request to a server app. Add OpenTelemetry, and your queries and calls join it.
        </p>
      </div>
      <div ref={ref} className={d.window}>
        <div className={d.bar} aria-hidden="true">
          <div className={d.crumbs}>
            <Logo size={18} />
            <span className={d.slash}>/</span>
            <span>shop</span>
          </div>
          <div className={d.tabs}>
            {tabs.map((x) => (
              <span key={x} className={x === 'Traces' ? d.tabOn : undefined}>
                {x}
              </span>
            ))}
          </div>
        </div>
        <div className={s.head}>
          <p className={s.name}>POST /api/checkout</p>
          <dl className={s.meta}>
            <div>
              <dt>Duration</dt>
              <dd>{dur(Math.min(t, trace.ms))}</dd>
            </div>
            <div>
              <dt>Spans</dt>
              <dd>{trace.spans.length}</dd>
            </div>
            <div>
              <dt>Started</dt>
              <dd>{trace.started}</dd>
            </div>
            <div>
              <dt>Deployment</dt>
              <dd>{trace.deployment}</dd>
            </div>
          </dl>
        </div>
        <div className={s.body}>
          <Waterfall t={t} picked={at} onPick={setAt} />
          <div className={s.detail}>
            <div>
              <p className={s.spanName}>{span.name}</p>
              <p className={s.by}>
                <i data-service={span.service} />
                <span>
                  <code>{span.service}</code>
                  {span.by && (
                    <>
                      , called by <code>{span.by}</code>
                    </>
                  )}
                </span>
              </p>
            </div>
            <dl className={s.facts}>
              <div>
                <dt>Duration</dt>
                <dd>
                  {dur(done)}
                  {done === span.ms && <span>, {Math.round((span.ms / trace.ms) * 100)}% of the trace</span>}
                </dd>
              </div>
              <div>
                <dt>Started</dt>
                <dd>
                  {dur(span.at)}
                  <span> in</span>
                </dd>
              </div>
            </dl>
            <dl className={s.attrs}>
              {span.attrs.map(([a, v]) => (
                <div key={a}>
                  <dt>{a}</dt>
                  <dd>{v}</dd>
                </div>
              ))}
            </dl>
          </div>
        </div>
        <div className={s.logs}>
          <p className={s.logsTitle}>Logs from this request</p>
          <ul>
            {trace.logs.map((l) => (
              <li key={l.at} data-on={t >= l.at ? '' : undefined} data-span={l.span === at ? '' : undefined}>
                <span className={s.logAt}>+{dur(l.at)}</span>
                <span className={s.level}>
                  <i style={{ background: level[l.level] }} />
                  {l.level}
                </span>
                <span className={s.logService}>{l.service}</span>
                <span className={s.logText}>{l.text}</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  )
}
