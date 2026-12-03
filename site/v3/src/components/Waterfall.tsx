import { useEffect, useState } from 'react'
import { gsap, motionOn } from '../lib/motion'
import { trace } from '../story'
import s from './Waterfall.module.css'

const { spans, ms: T } = trace

/** As the dashboard writes a time: 7 ms, 3.42 s. */
export const dur = (v: number) => (v < 1000 ? `${Math.round(v)} ms` : `${(v / 1000).toFixed(2)} s`)

/** Plays the request once, at the speed it really ran. */
export function useRequest(seen: boolean) {
  const [t, setT] = useState(motionOn() ? 0 : T)
  useEffect(() => {
    if (!seen || !motionOn()) return
    const state = { t: 0 }
    const play = gsap.to(state, { t: T, duration: T / 1000, delay: 0.5, ease: 'none', onUpdate: () => setT(state.t) })
    return () => {
      play.kill()
    }
  }, [seen])
  return t
}

/** A request's spans, each where it started and as long as it took. Rows are
 * buttons when `onPick` is given. */
export function Waterfall({ t, picked, onPick }: { t: number; picked: number; onPick?: (i: number) => void }) {
  return (
    <div className={s.water} data-picks={onPick ? '' : undefined}>
      <div className={s.axis} aria-hidden="true">
        <span className={s.label}>Span</span>
        <span className={s.track}>
          {[0, 1000, 2000, 3000].map((v) => (
            <span key={v} style={{ left: `${(v / T) * 100}%` }}>
              {v ? `${v / 1000} s` : '0'}
            </span>
          ))}
        </span>
      </div>
      <ol className={s.rows}>
        {spans.map((x, i) => {
          const done = Math.min(Math.max(t - x.at, 0), x.ms)
          const on = t >= x.at
          const row = (
            <>
              <span className={s.label} style={{ paddingLeft: x.depth * 14 }}>
                <i data-service={x.service} />
                <span className={s.service} data-name="service">{x.service}</span>
                <span className={s.name}>{x.name}</span>
                <span className={s.ms}>{on ? dur(done) : ''}</span>
              </span>
              <span className={s.track}>
                {on && <span className={s.span} data-service={x.service} style={{ left: `${(x.at / T) * 100}%`, width: `${(done / T) * 100}%` }} />}
              </span>
            </>
          )
          return (
            <li key={i}>
              {onPick ? (
                <button type="button" className={s.row} aria-pressed={i === picked} onClick={() => onPick(i)} onPointerEnter={(e) => e.pointerType === 'mouse' && onPick(i)} onFocus={() => onPick(i)}>
                  {row}
                </button>
              ) : (
                <span className={s.row} data-on={i === picked ? '' : undefined}>
                  {row}
                </span>
              )}
            </li>
          )
        })}
      </ol>
    </div>
  )
}
