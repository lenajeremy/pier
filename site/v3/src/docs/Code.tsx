import { Fragment, useEffect, useId, useState, useSyncExternalStore, type KeyboardEvent } from 'react'
import { highlight, type Piece } from './highlight'
import type { Code as Block } from './markdown'
import s from './Code.module.css'

/** What a terminal block holds: the lines someone types, and what's printed. */
const typed = (line: string) => line.startsWith('$ ')
const toCopy = (b: Block) =>
  b.lang === 'console' ? b.code.split('\n').filter(typed).map((l) => l.slice(2)).join('\n') : b.code

export function Code({ block }: { block: Block }) {
  return (
    <figure className={s.block}>
      {block.title && <figcaption className={s.bar}>{block.title}</figcaption>}
      <Body block={block} />
    </figure>
  )
}

function Body({ block }: { block: Block }) {
  const copy = toCopy(block)
  return (
    <div className={s.body} data-bare={copy ? undefined : ''}>
      <pre tabIndex={0} aria-label={block.title ?? 'Code'}>
        <code>{block.lang === 'console' ? block.code.split('\n').map((l, i) => <Line key={i} text={l} />) : shaded(block)}</code>
      </pre>
      {copy && <Copy text={copy} />}
    </div>
  )
}

/** A command's words, so that a line breaks between them and never inside `--create`. */
const words = (text: string) => text.split(/(\s+)/).map((w, i) => (w.includes('-') ? <span key={i} className={s.word}>{w}</span> : w))

const coloured = (pieces: Piece[], lang: string) =>
  pieces.map((p, i) => {
    const text = lang === 'sh' ? words(p.text) : p.text
    return p.kind ? <span key={i} data-is={p.kind}>{text}</span> : <Fragment key={i}>{text}</Fragment>
  })

function Line({ text }: { text: string }) {
  // A sentence wraps when it's too long. Other output keeps its columns.
  if (!typed(text)) {
    const [, space, tick, rest] = text.match(/^(\s*)(✓?)(.*)$/)!
    return (
      <span className={s.line} data-printed="" data-wraps={text.length > 64 || text.endsWith('.') || undefined}>
        {space}
        {tick && <span data-is="done">{tick}</span>}
        {rest}
      </span>
    )
  }
  return (
    <span className={s.line} data-typed="">
      <span className={s.note}>$ </span>
      {coloured(highlight(text.slice(2), 'sh'), 'sh')}
    </span>
  )
}

/** Code in its language's colours. Its comments step back. */
function shaded({ code, lang }: Block) {
  const mark = lang === 'js' || lang === 'ts' || lang === 'go' ? /(^|\s)(\/\/ .*)$/ : lang === 'sh' || lang === 'py' ? /(^|\s)(# .*)$/ : null
  return code.split('\n').map((l, i, all) => {
    const m = mark && l.match(mark)
    const at = m ? m.index! + m[1].length : l.length
    const before = l.slice(0, at).trimEnd()
    return (
      <span key={i} className={s.line} data-typed={lang === 'sh' || undefined}>
        {before ? coloured(highlight(before, lang, all[i - 1]?.endsWith('\\')), lang) : l.slice(0, at)}
        {m && before && <span className={s.gap}>{l.slice(before.length, at)}</span>}
        {m && <span className={s.note} data-beside={before ? '' : undefined}>{l.slice(at)}</span>}
      </span>
    )
  })
}

function Copy({ text }: { text: string }) {
  const [state, setState] = useState<'' | 'Copied' | "Couldn't copy">('')
  useEffect(() => {
    if (!state) return
    const t = setTimeout(() => setState(''), 2000)
    return () => clearTimeout(t)
  }, [state])
  return (
    <>
      <button type="button" className={s.copy} data-done={state === 'Copied' || undefined} onClick={() => navigator.clipboard.writeText(text).then(() => setState('Copied'), () => setState("Couldn't copy"))} aria-label="Copy" title="Copy">
        <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
          {state === 'Copied' ? (
            <path d="M3.5 8.5 6.5 11.5 12.5 4.5" />
          ) : (
            <>
              <rect x="5.5" y="5.5" width="7.5" height="8" rx="1.5" />
              <path d="M10.5 5.5V4A1.5 1.5 0 0 0 9 2.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" />
            </>
          )}
        </svg>
      </button>
      <span className="visually-hidden" role="status">
        {state}
      </span>
    </>
  )
}

// The language someone picks is picked in every example that has it.
const KEY = 'pier-docs-language'
const listeners = new Set<() => void>()
let language = ''
try {
  language = localStorage.getItem(KEY) ?? ''
} catch {
  // Storage can be off. The choice then lasts until the page closes.
}
function pick(name: string) {
  language = name
  try {
    localStorage.setItem(KEY, name)
  } catch {
    // As above.
  }
  listeners.forEach((l) => l())
}
const listen = (l: () => void) => {
  listeners.add(l)
  return () => listeners.delete(l)
}

export function Tabs({ tabs }: { tabs: Block[] }) {
  const id = useId()
  const wanted = useSyncExternalStore(listen, () => language)
  const at = Math.max(0, tabs.findIndex((t) => t.title === wanted))
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
    if (!step) return
    e.preventDefault()
    const next = (at + step + tabs.length) % tabs.length
    pick(tabs[next].title ?? '')
    ;(e.currentTarget.children[next] as HTMLElement).focus()
  }
  return (
    <div className={s.block}>
      <div className={`${s.bar} ${s.tabs}`} role="tablist" aria-label="Examples" onKeyDown={onKeyDown}>
        {tabs.map((t, i) => (
          <button key={t.title} type="button" role="tab" id={`${id}-${i}`} aria-selected={i === at} aria-controls={`${id}-panel`} tabIndex={i === at ? 0 : -1} onClick={() => pick(t.title ?? '')}>
            {t.title}
          </button>
        ))}
      </div>
      <div role="tabpanel" id={`${id}-panel`} aria-labelledby={`${id}-${at}`}>
        <Body key={at} block={tabs[at]} />
      </div>
    </div>
  )
}
