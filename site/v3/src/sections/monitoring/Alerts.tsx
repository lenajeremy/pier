import { useEffect, useState } from 'react'
import { Flaps } from '../../flap/Flaps'
import { Heading } from '../../components/Heading'
import { motionOn, useInView } from '../../lib/motion'
import { alerts, INK } from '../../story'
import k from '../Kinds.module.css'
import s from './Alerts.module.css'

/** Each alert in Pier's words, and the message that ends it. They all fire,
 * then get fixed one by one. */
export function Alerts() {
  const { ref, seen } = useInView<HTMLUListElement>({ margin: '0px 0px -30% 0px' })
  const [fixed, setFixed] = useState(motionOn() ? 0 : alerts.length)
  useEffect(() => {
    if (!seen || fixed >= alerts.length) return
    const t = setTimeout(() => setFixed(fixed + 1), fixed ? 650 : 2200)
    return () => clearTimeout(t)
  }, [seen, fixed])

  return (
    <section id="alerts" className={k.section} aria-labelledby="alerts-title">
      <div className={k.head}>
        <Heading id="alerts-title" text="An alert, then the all-clear." className={k.title} />
        <p className={k.lede}>One message for each problem and one when it's over, by email, Slack, Discord or webhook.</p>
      </div>
      <ul ref={ref} className={s.table}>
        {alerts.map((a, i) => {
          const ok = i < fixed
          return (
            <li key={a.when}>
              <p className={s.when}>{a.when}</p>
              <p className={s.bad}>{a.bad}</p>
              <p className={s.good} data-on={ok ? '' : undefined}>
                {a.good}
              </p>
              <Flaps size="sm" columns={[{ width: 6 }]} values={[ok ? 'fixed' : 'failed']} inks={[ok ? INK.teal : 'var(--red)']} play={seen} delay={i * 90} stagger={30} />
            </li>
          )
        })}
      </ul>
    </section>
  )
}
