import { useEffect, useLayoutEffect, useRef, useState, type MouseEvent } from 'react'
import { flushSync } from 'react-dom'
import { Logo } from '../components/Logo'
import { Blocks } from './Blocks'
import { walk } from './markdown'
import { groups, href, order, slugOf } from './nav'
import { page } from './pages'
import { Glass, Search } from './Search'
import s from './Docs.module.css'

const repo = 'https://github.com/lenajeremy/pier'

export function Docs() {
  const [slug, setSlug] = useState(() => slugOf(location.pathname))
  // Counts the pages opened, so opening the one you're on still goes to its place.
  const [opened, setOpened] = useState(0)
  const [searching, setSearching] = useState(false)
  const [menu, setMenu] = useState(false)
  const title = useRef<HTMLHeadingElement>(null)
  const p = page(slug)
  const headings = walk(p.blocks).flatMap((b) => (b.kind === 'h2' ? [b] : []))
  const i = order.indexOf(slug)

  const go = (to: string) => {
    history.pushState(null, '', to)
    setSlug(slugOf(location.pathname))
    setOpened((n) => n + 1)
    setMenu(false)
  }

  // Links between the docs' pages swap the page. Everything else, the rest of
  // the site included, loads as a link does.
  const onClick = (e: MouseEvent) => {
    const a = (e.target as HTMLElement).closest('a')
    if (!a || a.host !== location.host || a.target || !/^\/docs(\/|$)/.test(a.pathname)) return
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return
    if (a.hash && a.pathname === location.pathname) return setMenu(false)
    e.preventDefault()
    go(a.pathname + a.hash)
  }

  useEffect(() => {
    // Back and forward: the page is there before the browser puts the scroll back.
    const back = () => flushSync(() => setSlug(slugOf(location.pathname)))
    const key = (e: KeyboardEvent) => {
      const typing = /^(INPUT|TEXTAREA|SELECT)$/.test((e.target as HTMLElement).tagName)
      if ((e.key === '/' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) || (e.key.toLowerCase() === 'k' && (e.metaKey || e.ctrlKey))) {
        e.preventDefault()
        setMenu(false)
        setSearching(true)
      }
    }
    addEventListener('popstate', back)
    addEventListener('keydown', key)
    return () => {
      removeEventListener('popstate', back)
      removeEventListener('keydown', key)
    }
  }, [])

  useEffect(() => {
    document.title = slug === 'introduction' ? 'Pier docs' : `${p.title} | Pier docs`
  }, [slug, p])

  useLayoutEffect(() => {
    const at = location.hash && document.getElementById(location.hash.slice(1))
    if (at) at.scrollIntoView({ behavior: 'instant' })
    else if (opened) scrollTo({ top: 0, behavior: 'instant' })
    if (opened) title.current?.focus({ preventScroll: true })
  }, [opened])

  return (
    <div className={s.docs} onClick={onClick}>
      <a className="skip-link" href="#page">
        Skip to the page
      </a>
      <header className={s.header}>
        <div className={s.headerIn}>
          <div className={s.home}>
            <a href="/" className={s.logo} aria-label="Pier, home">
              <Logo />
              <span>pier</span>
            </a>
            <a href="/docs/" className={s.name}>
              Docs
            </a>
          </div>
          <button type="button" className={s.search} onClick={() => setSearching(true)} aria-label="Search the docs">
            <Glass />
            <span>Search the docs</span>
            <kbd>/</kbd>
          </button>
          <div className={s.top}>
            <a href="/monitoring/">Monitoring</a>
            <a href={repo}>GitHub</a>
            <a href="/docs/quickstart/" className={s.cta}>
              Install
            </a>
          </div>
        </div>
        <button type="button" className={s.menu} aria-haspopup="dialog" aria-expanded={menu} onClick={() => setMenu(true)}>
          <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" aria-hidden="true">
            <path d="M2 4h12M2 8h12M2 12h8" />
          </svg>
          <span className="visually-hidden">All pages. You're on</span>
          {p.title}
        </button>
      </header>

      <div className={s.frame}>
        <nav className={s.side} aria-label="All pages">
          <Pages slug={slug} />
        </nav>
        <main id="page" className={s.main}>
          <article className={s.article} key={slug}>
            <h1 ref={title} tabIndex={-1}>
              {p.title}
            </h1>
            <p className={s.lede}>{p.description}</p>
            {headings.length > 2 && (
              <details className={s.inside}>
                <summary>On this page</summary>
                <ul>
                  {headings.map((h) => (
                    <li key={h.id}>
                      <a href={`#${h.id}`} onClick={(e) => e.currentTarget.closest('details')?.removeAttribute('open')}>
                        {h.title}
                      </a>
                    </li>
                  ))}
                </ul>
              </details>
            )}
            <Blocks blocks={p.blocks} />
          </article>
          <nav className={s.next} aria-label="Next and previous pages">
            {order[i - 1] ? (
              <a href={href(order[i - 1])} rel="prev">
                <span>Previous</span>
                {page(order[i - 1]).title}
              </a>
            ) : (
              <span />
            )}
            {order[i + 1] && (
              <a href={href(order[i + 1])} rel="next">
                <span>Next</span>
                {page(order[i + 1]).title}
              </a>
            )}
          </nav>
          <footer className={s.foot}>
            <a href={`${repo}/edit/main/site/v3/src/docs/pages/${slug}.md`}>Edit this page</a>
            <a href={`${repo}/issues`}>Report a problem</a>
            <a href={`${repo}/releases`}>Releases</a>
          </footer>
        </main>
        <aside className={s.contents}>{headings.length > 1 && <Contents key={slug} headings={headings} />}</aside>
      </div>

      <Menu open={menu} onClose={() => setMenu(false)} slug={slug} />
      <Search open={searching} onClose={() => setSearching(false)} go={go} />
    </div>
  )
}

function Pages({ slug }: { slug: string }) {
  const here = useRef<HTMLAnchorElement>(null)
  // A page far down the list is in view in the list too.
  useEffect(() => {
    const box = here.current?.closest('nav')
    if (!box || !here.current) return
    const a = here.current.getBoundingClientRect()
    const b = box.getBoundingClientRect()
    if (a.top < b.top || a.bottom > b.bottom) box.scrollTop += a.top - b.top - b.height / 3
  }, [slug])
  return groups.map((g) => (
    <section key={g.title} className={s.group}>
      <h2>{g.title}</h2>
      <ul>
        {g.pages.map((name) => (
          <li key={name}>
            <a ref={name === slug ? here : undefined} href={href(name)} aria-current={name === slug ? 'page' : undefined}>
              {page(name).title}
            </a>
          </li>
        ))}
      </ul>
    </section>
  ))
}

/** The page's headings, with the one being read lit. */
function Contents({ headings }: { headings: { id: string; title: string }[] }) {
  const [at, setAt] = useState(headings[0].id)
  const ids = headings.map((h) => h.id).join(' ')
  useEffect(() => {
    let frame = 0
    const look = () => {
      frame = 0
      const end = innerHeight + scrollY >= document.documentElement.scrollHeight - 4
      const passed = ids.split(' ').filter((id) => (document.getElementById(id)?.getBoundingClientRect().top ?? Infinity) < 140)
      setAt(end && scrollY > 0 ? ids.split(' ').at(-1)! : (passed.at(-1) ?? ids.split(' ')[0]))
    }
    const on = () => (frame ||= requestAnimationFrame(look))
    look()
    addEventListener('scroll', on, { passive: true })
    addEventListener('resize', on)
    return () => {
      cancelAnimationFrame(frame)
      removeEventListener('scroll', on)
      removeEventListener('resize', on)
    }
  }, [ids])
  return (
    <nav aria-label="On this page">
      <h2>On this page</h2>
      <ul>
        {headings.map((h) => (
          <li key={h.id}>
            <a href={`#${h.id}`} aria-current={h.id === at ? 'true' : undefined}>
              {h.title}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  )
}

/** The list of pages on a phone or a small tablet. */
function Menu({ open, onClose, slug }: { open: boolean; onClose: () => void; slug: string }) {
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    if (open) dialog.current?.showModal()
    else dialog.current?.close()
  }, [open])
  return (
    <dialog ref={dialog} className={s.drawer} aria-label="All pages" onClose={onClose} onClick={(e) => e.target === e.currentTarget && onClose()}>
      <div className={s.drawerIn}>
        <div className={s.drawerTop}>
          <span>Docs</span>
          <button type="button" onClick={onClose}>
            Close
          </button>
        </div>
        <nav aria-label="All pages">{open && <Pages slug={slug} />}</nav>
      </div>
    </dialog>
  )
}
