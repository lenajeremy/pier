import { Flaps } from '../flap/Flaps'
import { Heading } from '../components/Heading'
import { Hours } from '../components/Hours'
import { useRequest, Waterfall } from '../components/Waterfall'
import { useInView } from '../lib/motion'
import { around, day, trace } from '../story'
import k from './Kinds.module.css'
import s from './See.module.css'

/** Traces, analytics and logs, each at a glance. The monitoring page has the
 * rest. The trace is the slow checkout that the next section's alert is about. */
export function See() {
  const water = useInView<HTMLDivElement>({ margin: '0px 0px -30% 0px' })
  const visits = useInView<HTMLDivElement>({ margin: '0px 0px -20% 0px' })
  const t = useRequest(water.seen)
  return (
    <section id="monitoring" className={k.section} aria-labelledby="see-title">
      <div className={k.head}>
        <Heading id="see-title" text="See every visit and every request." className={k.title} />
        <p className={k.lede}>
          Analytics works from the first deploy. Turn on traces, metrics and app logs when you want them.{' '}
          <a href="/monitoring/" className={s.more}>
            More about monitoring
          </a>
        </p>
      </div>
      <div className={s.grid}>
        <div className={`${s.panel} ${s.trace}`}>
          <div className={s.text}>
            <h3>Traces</h3>
            <p>Follow a slow request through your app, down to the query that held it up.</p>
          </div>
          <div ref={water.ref} className={s.water}>
            <Waterfall t={t} picked={trace.slow} />
          </div>
        </div>
        <div className={s.panel}>
          <div className={s.text}>
            <h3>Analytics</h3>
            <p>Visitors, pages and referrers, with no script to add.</p>
          </div>
          <div ref={visits.ref} className={s.visits}>
            <div className={s.count}>
              <Flaps size="sm" columns={[{ width: 2 }, { width: 3 }]} values={['48', '213']} play={visits.seen} stagger={50} label="48,213 visitors" />
              <p>visitors in 24 hours</p>
            </div>
            <Hours play={visits.seen} label={`Page views each hour for a day, ${day.views.reduce((a, b) => a + b, 0).toLocaleString('en')} in all. They are lowest at 03:00.`} />
          </div>
        </div>
        <div className={s.panel}>
          <div className={s.text}>
            <h3>Logs</h3>
            <p>Search every request and everything your apps print.</p>
          </div>
          <ul className={s.lines}>
            {around.lines.map((l) => (
              <li key={l.trace}>
                <i />
                <span>{l.at.slice(0, 8)}</span>
                <span>slow query: SELECT prices took {l.ms} ms</span>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </section>
  )
}
