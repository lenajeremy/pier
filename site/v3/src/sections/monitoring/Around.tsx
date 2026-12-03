import { useState, type PointerEvent } from 'react'
import { Heading } from '../../components/Heading'
import { useInView } from '../../lib/motion'
import { around, incident } from '../../story'
import k from '../Kinds.module.css'
import s from './Around.module.css'

const { slow, orders, lines } = around
const END = slow.length - 1
const TOP = 3 // orders a minute at the top of the chart
const total = slow.reduce((a, b) => a + b, 0)
const top = Math.max(...slow)
const clock = (m: number) => `${Math.floor((incident.start + m) / 60)}:${String((incident.start + m) % 60).padStart(2, '0')}`
const line = 'M' + orders.map((v, m) => `${((m / END) * 1000).toFixed(1)},${(100 - (v / TOP) * 100).toFixed(2)}`).join('L')
const plural = (v: number, one: string, many: string) => `${v} ${v === 1 ? one : many}`

/** The slow checkout again, in what the app printed and in what it counted.
 * The two share their minutes, so the pointer reads both. */
export function Around() {
  const { ref, seen } = useInView<HTMLDivElement>({ margin: '0px 0px -25% 0px' })
  const [m, setM] = useState<number | null>(null)
  const pick = (e: PointerEvent<HTMLDivElement>) => {
    const b = e.currentTarget.getBoundingClientRect()
    setM(Math.round(Math.min(1, Math.max(0, (e.clientX - b.left) / b.width)) * END))
  }
  const point = { onPointerMove: pick, onPointerDown: pick, onPointerLeave: (e: PointerEvent) => e.pointerType === 'mouse' && setM(null) }
  const over = (
    <>
      {incident.deploys.map((d) => (
        <span key={d.id} className={s.deploy} style={{ left: `${(d.at / END) * 100}%` }}>
          <code>{d.id}</code>
        </span>
      ))}
      {m !== null && <span className={s.cursor} style={{ left: `${(m / END) * 100}%` }} />}
    </>
  )
  const times = (
    <div className={s.times} aria-hidden="true">
      {[8, 18, 28, 38].map((x) => (
        <span key={x} style={{ left: `${(x / END) * 100}%` }}>
          {clock(x)}
        </span>
      ))}
    </div>
  )

  return (
    <section id="logs" className={k.section} aria-labelledby="around-title">
      <div className={k.head}>
        <Heading id="around-title" text="Logs and metrics, to the minute." className={k.title} />
        <p className={k.lede}>A slow query fills the logs and the orders drop. Both stop when shop is rolled back.</p>
      </div>
      <div ref={ref} className={s.grid}>
        <div className={s.panel}>
          <div className={s.text}>
            <h3>Logs</h3>
            <p>Every request and everything your apps print. Click a line's trace to open the request it came from.</p>
          </div>
          <p className={s.query}>slow query</p>
          <p className={s.read}>{m === null ? `${total} lines` : `${plural(slow[m], 'line', 'lines')} at ${clock(m)}`}</p>
          <div className={s.chart} role="img" aria-label={`Lines that say slow query, a minute at a time. There are none until 14:00, then up to ${top} a minute until 14:26.`} {...point}>
            <div className={s.bars} data-on={seen ? '' : undefined}>
              {slow.map((v, i) => (
                <i key={i} style={{ height: `${(v / top) * 100}%`, transitionDelay: `${i * 14}ms` }} />
              ))}
            </div>
            {over}
          </div>
          {times}
          <ul className={s.lines}>
            {lines.map((l) => (
              <li key={l.trace}>
                <span className={s.dim}>{l.at}</span>
                <span className={s.level}>
                  <i />
                  Warning
                </span>
                <span className={s.message}>slow query: SELECT prices took {l.ms} ms</span>
                <span className={s.trace}>{l.trace}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className={s.panel}>
          <div className={s.text}>
            <h3>Metrics</h3>
            <p>Chart anything your app counts with the query builder or PromQL. Keep the charts you like on a dashboard.</p>
          </div>
          <p className={s.query}>sum(rate(orders_total[5m])) * 60</p>
          <p className={s.read}>{m === null ? 'Orders a minute' : `${orders[m].toFixed(1)} orders a minute at ${clock(m)}`}</p>
          <div className={`${s.chart} ${s.tall}`} role="img" aria-label="Orders a minute. About 2.5 until 14:00, down to 0.9 while the checkout was slow, and back to 2.5 by 14:32." {...point}>
            {[1, 2].map((v) => (
              <span key={v} className={s.grid1} style={{ bottom: `${(v / TOP) * 100}%` }}>
                <span>{v}</span>
              </span>
            ))}
            <svg viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden="true" data-on={seen ? '' : undefined}>
              <path d={line} />
            </svg>
            {over}
            {m !== null && <i className={s.dot} style={{ left: `${(m / END) * 100}%`, bottom: `${(orders[m] / TOP) * 100}%` }} />}
          </div>
          {times}
        </div>
      </div>
    </section>
  )
}
