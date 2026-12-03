import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { href } from './nav'
import { page, search, terms, type Hit } from './pages'
import s from './Search.module.css'

const common: Hit[] = ['quickstart', 'deploy', 'domains', 'variables', 'troubleshooting'].map((slug) => {
  const p = page(slug)
  return { slug, page: p.title, id: '', title: p.title, text: p.description }
})

const to = (h: Hit) => href(h.slug) + (h.id && `#${h.id}`)

/** Search, in a dialog: type, move with the arrows, press Enter. */
export function Search({ open, onClose, go }: { open: boolean; onClose: () => void; go: (to: string) => void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const [query, setQuery] = useState('')
  const [at, setAt] = useState(0)
  const all = useMemo(() => terms(query), [query])
  const hits = useMemo(() => (all.length ? search(query) : common), [all, query])

  useEffect(() => {
    const d = dialog.current
    if (!d) return
    if (open && !d.open) {
      d.showModal()
      d.querySelector('input')?.select()
    } else if (!open && d.open) d.close()
  }, [open])
  useEffect(() => {
    list.current?.children[at]?.scrollIntoView({ block: 'nearest' })
  }, [at])

  const choose = (h: Hit) => {
    onClose()
    go(to(h))
  }
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (hits.length) setAt((at + (e.key === 'ArrowDown' ? 1 : -1) + hits.length) % hits.length)
    } else if (e.key === 'Enter' && hits[at]) {
      e.preventDefault()
      choose(hits[at])
    }
  }

  return (
    <dialog ref={dialog} className={s.dialog} aria-label="Search the docs" onClose={onClose} onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className={s.box}>
        <div className={s.field}>
          <Glass />
          <input
            type="text"
            value={query}
            placeholder="Search the docs"
            onChange={(e) => {
              setQuery(e.target.value)
              setAt(0)
            }}
            onKeyDown={onKeyDown}
            role="combobox"
            aria-expanded={hits.length > 0}
            aria-controls="docs-hits"
            aria-activedescendant={hits[at] ? `docs-hit-${at}` : undefined}
            aria-label="Search the docs"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            enterKeyHint="go"
          />
          <button type="button" onClick={onClose}>
            Close
          </button>
        </div>
        {hits.length > 0 ? (
          <ul ref={list} id="docs-hits" role="listbox" aria-label="Results" className={s.hits}>
            {hits.map((h, i) => (
              <li key={to(h)} id={`docs-hit-${i}`} role="option" aria-selected={i === at} onPointerMove={() => i !== at && setAt(i)} onClick={() => choose(h)}>
                <span className={s.title}>
                  <b>
                    <Marked text={h.title} all={all} />
                  </b>
                  {h.id && <span>{h.page}</span>}
                </span>
                <span className={s.text}>
                  <Marked text={near(h.text, all)} all={all} />
                </span>
              </li>
            ))}
          </ul>
        ) : (
          <p className={s.none}>Nothing has all of those words. Try fewer, or one that's in an error you see.</p>
        )}
      </div>
    </dialog>
  )
}

/** The part of a section around the first word that matched. */
function near(text: string, all: string[]) {
  const found = all.map((t) => text.toLowerCase().indexOf(t)).filter((i) => i >= 0)
  const first = found.length ? Math.min(...found) : 0
  const from = first < 60 ? 0 : text.indexOf(' ', first - 50) + 1
  const to = text.length - from > 180 ? text.lastIndexOf(' ', from + 180) : text.length
  return (from ? '…' : '') + text.slice(from, to) + (to < text.length ? '…' : '')
}

function Marked({ text, all }: { text: string; all: string[] }) {
  if (!all.length) return text
  const any = new RegExp(`(${all.map((t) => t.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|')})`, 'gi')
  return text.split(any).map((part, i) => (i % 2 ? <mark key={i}>{part}</mark> : part))
}

export function Glass() {
  return (
    <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" aria-hidden="true">
      <circle cx="7" cy="7" r="4.5" />
      <path d="m10.5 10.5 3 3" />
    </svg>
  )
}
