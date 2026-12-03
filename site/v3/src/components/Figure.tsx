import { useEffect, useRef } from 'react'
import { gsap, motionOn } from '../lib/motion'
import frontends from '../figures/frontends.svg?raw'
import functions from '../figures/functions.svg?raw'
import services from '../figures/services.svg?raw'
import postgres from '../figures/postgres.svg?raw'
import files from '../figures/files.svg?raw'
import schedule from '../figures/schedule.svg?raw'

const SVG = { frontends, functions, services, postgres, files, schedule }

export type FigureKind = keyof typeof SVG

/** A Linear-style line figure. On entry its solid edges draw themselves and
 * the dashed ones fade in; then each figure keeps one small motion that says
 * what it's about. */
export function Figure({ kind, className }: { kind: FigureKind; className?: string }) {
  const box = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const el = box.current
    if (!el || !motionOn()) return
    const ctx = gsap.context(() => {
      const solid = el.querySelectorAll<SVGElement>('.e')
      const dashed = el.querySelectorAll<SVGElement>('.d')
      gsap.set(solid, { strokeDasharray: 1, strokeDashoffset: 1 })
      if (dashed.length) gsap.set(dashed, { opacity: 0 })
      const tl = gsap.timeline({ scrollTrigger: { trigger: el, start: 'top 80%', once: true } })
      tl.to(solid, { strokeDashoffset: 0, duration: 1.1, ease: 'power2.inOut', stagger: { each: 0.012, from: 'end' } })
      if (dashed.length) tl.to(dashed, { opacity: 1, duration: 0.6, ease: 'power1.out' }, '-=0.5')
      tl.set(solid, { clearProps: 'strokeDasharray,strokeDashoffset' })

      if (kind === 'frontends') {
        // The built files lift apart as the card scrolls through the screen.
        el.querySelectorAll<SVGGElement>('.sheet').forEach((g) => {
          const i = Number(g.dataset.i)
          gsap.to(g, {
            y: -i * 9,
            ease: 'none',
            scrollTrigger: { trigger: el, start: 'top 85%', end: 'bottom 20%', scrub: 0.8 },
          })
        })
      }

      if (kind === 'functions') {
        // The two containers take turns: one wakes for a request while the
        // other sleeps.
        const a = el.querySelectorAll('.awake, .asleep')
        const b = el.querySelectorAll('.awake2, .asleep2')
        gsap.set(b, { opacity: 0 })
        gsap.timeline({ repeat: -1, delay: 2, repeatDelay: 2.4 })
          .to(a, { opacity: 0, duration: 0.5, ease: 'power1.inOut' })
          .to(b, { opacity: 1, duration: 0.5, ease: 'power1.inOut' }, '<')
          .to(b, { opacity: 0, duration: 0.5, ease: 'power1.inOut' }, '+=2.4')
          .to(a, { opacity: 1, duration: 0.5, ease: 'power1.inOut' }, '<')
      }

      if (kind === 'services') {
        // The health check: a pulse travels round the ring every 30 seconds of
        // the service's life, shown every 5.
        const p = el.querySelector<SVGCircleElement>('.pulse')
        if (p) {
          const cx = Number(p.dataset.cx)
          const cy = Number(p.dataset.cy)
          const r = Number(p.dataset.r)
          const a = { t: Math.PI * 0.25 }
          gsap.to(a, {
            t: Math.PI * 2.25,
            duration: 5,
            ease: 'none',
            repeat: -1,
            onUpdate: () => {
              p.setAttribute('cx', String(cx + r * (Math.cos(a.t) - Math.sin(a.t))))
              p.setAttribute('cy', String(cy + (r * (Math.cos(a.t) + Math.sin(a.t))) / 2))
            },
          })
        }
      }

      if (kind === 'postgres') {
        // The nightly backup: a copy lifts off the stack and lands beside it.
        const copy = el.querySelector<SVGGElement>('.copy')
        if (copy) {
          const [dx, dy] = [Number(copy.dataset.dx), Number(copy.dataset.dy)]
          gsap.set(copy, { x: dx, y: dy, opacity: 0 })
          gsap
            .timeline({ repeat: -1, delay: 1.8, repeatDelay: 1.2 })
            .to(copy, { opacity: 1, y: dy - 26, duration: 0.7, ease: 'power2.out' })
            .to(copy, { x: 0, duration: 1.1, ease: 'power1.inOut' })
            .to(copy, { y: 0, duration: 1.1, ease: 'power1.inOut' }, '<')
            .to(copy, { opacity: 0, duration: 0.6 }, '+=1.8')
            .set(copy, { x: dx, y: dy })
        }
      }

      if (kind === 'files') {
        // Files are put in and taken out, one at a time.
        const tl = gsap.timeline({ repeat: -1, delay: 1.8 })
        for (const i of [1, 3, 0, 2]) {
          tl.to(el.querySelector(`.file[data-i="${i}"]`), { y: -18, duration: 0.8, ease: 'power2.out' })
          tl.to(el.querySelector(`.file[data-i="${i}"]`), { y: 0, duration: 0.8, ease: 'power2.inOut' }, '+=0.3')
        }
      }

      if (kind === 'schedule') {
        // The hand goes round, and the job's hour lights when it's reached.
        const hand = el.querySelector<SVGLineElement>('.hand')
        const due = el.querySelector<SVGCircleElement>('.due')
        if (hand && due) {
          const cx = Number(hand.dataset.cx)
          const cy = Number(hand.dataset.cy)
          const r = Number(hand.dataset.r)
          const eight = (8 * Math.PI) / 6 - 0.75 * Math.PI
          const a = { t: eight }
          gsap
            .timeline({ repeat: -1, delay: 1.6 })
            .to(due, { attr: { r: 6 }, duration: 0.35, ease: 'power2.out' })
            .to(due, { attr: { r: 3.5 }, duration: 0.6, ease: 'power2.inOut' })
            .to(
              a,
              {
                t: eight + Math.PI * 2,
                duration: 7,
                ease: 'none',
                onUpdate: () => {
                  hand.setAttribute('x2', String(cx + r * (Math.cos(a.t) - Math.sin(a.t))))
                  hand.setAttribute('y2', String(cy + (r * (Math.cos(a.t) + Math.sin(a.t))) / 2))
                },
              },
              0,
            )
        }
      }
    }, el)
    return () => ctx.revert()
  }, [kind])

  return <div ref={box} className={className} dangerouslySetInnerHTML={{ __html: SVG[kind] }} />
}
