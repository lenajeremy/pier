import { useState } from 'react'
import { Flaps } from '../../flap/Flaps'
import { Heading } from '../../components/Heading'
import { hourOf, Hours } from '../../components/Hours'
import { useInView, useMedia } from '../../lib/motion'
import { day } from '../../story'
import k from '../Kinds.module.css'
import s from './Visits.module.css'

const sum = (a: number[]) => a.reduce((x, y) => x + y, 0)
const n = (v: number) => v.toLocaleString('en')
const requests = (views: number) => views * 5

/** A count in tiles, with a gap where the comma goes. */
const count = (v: number, width: number) => {
  const text = String(v).padStart(width, ' ')
  return [text.slice(0, -3), text.slice(-3)]
}

function List({ title, unit, rows, play, rest }: { title: string; unit: string; rows: [string, number][]; play: boolean; rest: (v: number) => string }) {
  return (
    <div className={s.list}>
      <div className={s.listHead}>
        <h3>{title}</h3>
        <span>{unit}</span>
      </div>
      <ul>
        {rows.map(([name, v], i) => (
          <li key={name}>
            <span className={/^[/a-z_.]+/.test(name) ? s.mono : undefined}>{name}</span>
            <span className={s.value}>{rest(v)}</span>
            <span className={s.meter}>
              <i data-on={play ? '' : undefined} style={{ width: `${(v / rows[0][1]) * 100}%`, transitionDelay: `${300 + i * 70}ms` }} />
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}

/** Analytics' overview: the day's numbers in tiles, and the hour under the
 * pointer flips them to what they were then. */
export function Visits() {
  const { ref, seen } = useInView<HTMLDivElement>({ margin: '0px 0px -25% 0px' })
  const phone = useMedia('(max-width: 599px)')
  const [at, setAt] = useState<number | null>(null)

  const views = at === null ? sum(day.views) : day.views[at]
  const visitors = at === null ? day.total.visitors : day.visitors[at]
  const rate = ((at === null ? sum(day.errors) : day.errors[at]) / requests(views)) * 100
  const p95 = at === null ? day.total.p95 : day.p95[at]
  const when = at === null ? 'Last 24 hours' : `${hourOf(at)} to ${hourOf(at + 1)}`

  const cells = [
    { name: 'visitors', columns: [{ width: 2 }, { width: 3 }], values: count(visitors, 5), label: n(visitors) },
    { name: 'page views', columns: [{ width: 3 }, { width: 3 }], values: count(views, 6), label: n(views) },
    { name: 'errors', columns: [{ width: 4 }], values: [`${rate.toFixed(1)}%`], label: `${rate.toFixed(1)}%`, bad: rate >= 1 },
    { name: 'response time, p95', columns: [{ width: 5 }], values: [`${p95.toFixed(2)}S`], label: `${p95.toFixed(2)} seconds` },
  ]

  return (
    <section id="analytics" className={k.section} aria-labelledby="visits-title">
      <div className={k.head}>
        <Heading id="visits-title" text="Every visit, already counted." className={k.title} />
        <p className={k.lede}>
          Pier counts the requests it already serves, so there's no script to add. Visitors' addresses are never stored.
        </p>
      </div>
      <div ref={ref} className={s.panel}>
        <div className={s.top}>
          <span>shop</span>
          <span>{when}</span>
        </div>
        <dl className={s.cells}>
          {cells.map((c) => (
            <div key={c.name}>
              <dt>{c.name}</dt>
              <dd>
                <Flaps
                  key={phone ? 'p' : 'd'}
                  size={phone ? 'sm' : 'lg'}
                  columns={c.columns}
                  values={c.values}
                  inks={c.columns.map(() => (c.bad ? 'var(--red)' : undefined))}
                  play={seen}
                  stagger={at === null ? 40 : 12}
                  extra={at === null ? 4 : 0}
                  label={c.label}
                />
              </dd>
            </div>
          ))}
        </dl>
        <div className={s.chart}>
          <Hours
            play={seen}
            picked={at}
            onPick={setAt}
            label={`Page views each hour for a day, ${n(sum(day.views))} in all. They dip at 14:00, when 1.3% of requests failed.`}
          />
        </div>
        <div className={s.lists}>
          <List title="Pages" unit="Views" rows={day.pages} play={seen} rest={n} />
          <List title="Referrers" unit="Views" rows={day.referrers} play={seen} rest={n} />
          <List title="Funnel, from your own events" unit="People" rows={day.funnel} play={seen} rest={n} />
        </div>
      </div>
    </section>
  )
}
