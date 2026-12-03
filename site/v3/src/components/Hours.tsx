import type { MouseEvent, PointerEvent } from 'react'
import { day } from '../story'
import s from './Hours.module.css'

const max = Math.max(...day.views)
export const hourOf = (i: number) => `${String((day.from + i) % 24).padStart(2, '0')}:00`

/** Page views an hour at a time. With `onPick`, the pointer picks an hour. */
export function Hours({ play, picked, onPick, label }: { play: boolean; picked?: number | null; onPick?: (i: number | null) => void; label: string }) {
  const hour = (e: PointerEvent<HTMLDivElement>) => {
    const b = e.currentTarget.getBoundingClientRect()
    return Math.min(23, Math.max(0, Math.floor(((e.clientX - b.left) / b.width) * 24)))
  }
  // A mouse reads the hour it's over. A finger picks one, and lets go of it
  // with a second tap.
  const on = onPick && {
    onPointerMove: (e: PointerEvent<HTMLDivElement>) => e.pointerType === 'mouse' && onPick(hour(e)),
    onPointerLeave: (e: PointerEvent<HTMLDivElement>) => e.pointerType === 'mouse' && onPick(null),
    onClick: (e: MouseEvent<HTMLDivElement>) => {
      if ((e.nativeEvent as globalThis.PointerEvent).pointerType === 'mouse') return
      const i = hour(e as PointerEvent<HTMLDivElement>)
      onPick(i === picked ? null : i)
    },
  }
  return (
    <div className={s.hours}>
      <div
        className={s.bars}
        role="img"
        aria-label={label}
        data-play={play ? '' : undefined}
        data-picks={onPick ? '' : undefined}
        data-picked={picked != null ? '' : undefined}
        {...on}
      >
        {day.views.map((v, i) => (
          <span key={i} data-on={i === picked ? '' : undefined}>
            <i style={{ height: `${(v / max) * 100}%`, transitionDelay: `${i * 18}ms` }} />
          </span>
        ))}
      </div>
      <div className={s.times} aria-hidden="true">
        {[0, 6, 12, 18].map((i) => (
          <span key={i} style={{ left: `${(i / 24) * 100}%` }}>
            {hourOf(i)}
          </span>
        ))}
      </div>
    </div>
  )
}
