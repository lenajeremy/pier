import { useEffect, useRef, useState, type CSSProperties, type PointerEvent } from 'react'
import { Flaps } from '../flap/Flaps'
import { Heading } from '../components/Heading'
import { gsap, motionOn, useInView } from '../lib/motion'
import { incident } from '../story'
import p from './Push.module.css'
import s from './Watch.module.css'

const { start, p95, line, over, fired, found, back, deploys, steps, posts } = incident
const END = p95.length - 1
const TOP = 5 // seconds at the top of the chart

const clock = (m: number) => {
  const t = start + Math.round(m)
  return `${String(Math.floor(t / 60)).padStart(2, '0')}:${String(t % 60).padStart(2, '0')}`
}
const left = (m: number) => `${(m / END) * 100}%`
const bottom = (v: number) => `${(v / TOP) * 100}%`
const points = p95.map((v, m) => `${((m / END) * 1000).toFixed(1)},${(100 - (v / TOP) * 100).toFixed(2)}`)
const path = (from: number, to: number) => 'M' + points.slice(from, to + 1).join('L')

/** An alert rule's page, replayed: the line crosses 2 s, the rule waits five
 * minutes and fires, and a rollback brings it back. The hour plays once when
 * it's seen; after that the pointer picks the minute. */
export function Watch() {
  const { ref, seen } = useInView<HTMLDivElement>({ margin: '0px 0px -35% 0px' })
  const [t, setT] = useState(motionOn() ? 0 : END)
  const [hover, setHover] = useState(false)
  const play = useRef<gsap.core.Tween | null>(null)

  useEffect(() => {
    if (!seen || !motionOn()) return
    const state = { t: 0 }
    play.current = gsap.to(state, { t: END, duration: 7, delay: 0.3, ease: 'none', onUpdate: () => setT(state.t) })
    return () => {
      play.current?.kill()
    }
  }, [seen])

  const pick = (e: PointerEvent<HTMLDivElement>) => {
    const b = e.currentTarget.getBoundingClientRect()
    play.current?.kill()
    setHover(true)
    setT(Math.round(Math.min(1, Math.max(0, (e.clientX - b.left) / b.width)) * END))
  }
  const leave = () => {
    if (!hover) return
    setHover(false)
    setT(END)
  }

  const at = [over, fired, found, back]
  const step = at.filter((m) => t >= m).length - 1
  const state = t >= back || t < over ? 'ok' : t >= fired ? 'firing' : 'pending'
  const ink = { ok: 'var(--teal)', pending: 'var(--asleep)', firing: 'var(--red)' }[state]
  const until = (from: number, to: number): CSSProperties => ({ left: left(from), width: left(Math.max(0, Math.min(t, to) - from)) })

  return (
    <section id="watch" className={s.section} aria-labelledby="watch-title">
      <div className={p.inner}>
        <div className={p.copy}>
          <Heading id="watch-title" text="Hear about it before your users do." className={p.title} />
          <p className={p.lede}>
            Put a rule on response times, errors, or any metric or log your app sends. Pier tells you by email, Slack, Discord
            or webhook when it's crossed, and again when it's fixed.
          </p>
          <ol className={p.steps}>
            {steps.map((x, i) => (
              <li key={x.title} className={i === step ? p.active : i < step ? p.done : undefined}>
                <Flaps size="sm" columns={[{ width: 2 }]} values={[`0${i + 1}`]} delay={0} stagger={40} label={`Step ${i + 1}`} />
                <div className={p.stepText}>
                  <p className={p.stepTitle}>{x.title}</p>
                  <p className={p.stepSub}>{x.text}</p>
                </div>
                <p className={p.stepTime}>{clock(at[i])}</p>
              </li>
            ))}
          </ol>
        </div>

        <div className={p.terminal}>
          <div className={s.bar}>
            <span className={s.rule}>Checkout is slow</span>
            <Flaps size="xs" columns={[{ width: 7 }]} values={[state]} inks={[ink]} stagger={30} label={`The rule is ${state}`} />
          </div>
          <p className={s.what}>p95 response time of POST /api/checkout, over 2 s for 5 minutes</p>
          <div
            ref={ref}
            className={s.chart}
            role="img"
            aria-label="Response time of the checkout from 13:52 to 14:36. It crosses 2 seconds at 14:02, peaks at 4.4 seconds and is back under 2 seconds at 14:26, after a rollback."
            onPointerMove={pick}
            onPointerDown={pick}
            onPointerLeave={leave}
          >
            <span className={s.pending} style={until(over, fired)} />
            <span className={s.firing} style={until(fired, back)} />
            <span className={s.line} style={{ bottom: bottom(line) }}>
              <span>2 s</span>
            </span>
            {deploys.map((d) => (
              <span key={d.id} className={s.deploy} data-on={t >= d.at ? '' : undefined} style={{ left: left(d.at) }}>
                <code>{d.id}</code>
              </span>
            ))}
            <svg viewBox="0 0 1000 100" preserveAspectRatio="none" aria-hidden="true" style={{ clipPath: `inset(-4px ${100 - ((hover ? END : t) / END) * 100}% -4px 0)` }}>
              <path d={path(0, END)} stroke="var(--blue)" />
              <path d={path(fired, back)} stroke="var(--red)" />
            </svg>
            {hover && (
              <span className={s.cursor} data-flip={t > END * 0.7 ? '' : undefined} style={{ left: left(t) }}>
                <i style={{ bottom: bottom(p95[t]) }} />
                <span>
                  {p95[t].toFixed(1)} s at {clock(t)}
                </span>
              </span>
            )}
          </div>
          <div className={s.times} aria-hidden="true">
            {[8, 18, 28, 38].map((m) => (
              <span key={m} style={{ left: left(m) }}>
                {clock(m)}
              </span>
            ))}
          </div>
          <div className={s.posts}>
            <p className={s.postsTitle}>Posted in #ops</p>
            {posts.map((x) => (
              <div key={x.title} className={s.post} data-on={t >= x.at ? '' : undefined}>
                <i style={{ background: x.ink }} />
                <div>
                  <p className={s.postTitle}>{x.title}</p>
                  <p className={s.postText}>{x.text}</p>
                </div>
                <span className={s.postTime}>{clock(x.at)}</span>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  )
}
