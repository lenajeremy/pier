import { useEffect, useState } from 'react'
import { Fit } from '../../components/Fit'
import { Nav } from '../../components/Nav'
import { Flaps } from '../../flap/Flaps'
import { motionOn, useMedia } from '../../lib/motion'
import { around, INK } from '../../story'
import h from '../Hero.module.css'
import s from './Intro.module.css'

const slow = around.slow.reduce((a, b) => a + b, 0)

/** The page's contents, as a board: each row is a part of monitoring and the
 * latest thing it has to say. A row goes to its section. */
export function Intro() {
  const phone = useMedia('(max-width: 899px)')
  const [fixed, setFixed] = useState(!motionOn())
  useEffect(() => {
    if (fixed) return
    const t = setTimeout(() => setFixed(true), 5200)
    return () => clearTimeout(t)
  }, [fixed])

  const rows: [string, string, string, string, string][] = [
    ['analytics', 'Analytics', '48213 visitors', 'live', INK.teal],
    ['traces', 'Traces', 'checkout took 3.42s', 'slow', 'var(--amber)'],
    ['logs', 'Logs', `${slow} slow queries`, 'warning', 'var(--amber)'],
    ['logs', 'Metrics', '2.5 orders a minute', 'steady', INK.teal],
    ['alerts', 'Alerts', 'checkout is slow', fixed ? 'fixed' : 'firing', fixed ? INK.teal : 'var(--red)'],
  ]
  const title = phone ? ['SEE', 'EVERY', 'REQUEST'] : ['SEE EVERY REQUEST']

  return (
    <section className={`${h.hero} ${s.hero}`} id="top" aria-labelledby="monitoring-title">
      <Nav page="/monitoring/" />
      <h1 id="monitoring-title" className="visually-hidden">
        See every request
      </h1>
      <div className={`${h.headline} housing`} aria-hidden="true" key={phone ? 'p' : 'd'}>
        {title.map((l, i) => (
          <Flaps key={l} size={phone ? 'lg' : 'xl'} columns={[{ width: phone ? 7 : 17 }]} values={[l]} delay={250 + i * 170} stagger={36} />
        ))}
      </div>
      <div className={h.intro}>
        <p>
          Pier counts your visitors, follows slow requests through your app, keeps its logs and tells you when something breaks.
          All of it stays on your server.
        </p>
      </div>
      <nav className={s.board} aria-label="On this page">
        <Fit>
          <div className="housing" key={phone ? 'p' : 'd'}>
            {rows.map(([id, name, latest, status, ink], i) => (
              <a key={name} href={`#${id}`} className={s.row}>
                <Flaps
                  size={phone ? 'xs' : 'md'}
                  columns={phone ? [{ width: 9 }, { width: 7 }] : [{ width: 9 }, { width: 20 }, { width: 7 }]}
                  values={phone ? [name, status] : [name, latest, status]}
                  inks={phone ? [undefined, ink] : [undefined, undefined, ink]}
                  delay={600 + i * 110}
                  stagger={14}
                  label={`${name}: ${latest}, ${status}`}
                />
              </a>
            ))}
          </div>
        </Fit>
      </nav>
    </section>
  )
}
