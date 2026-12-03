import { Logo } from './Logo'
import s from './Nav.module.css'

const links = [
  ['How it works', '/#push'],
  ['Rollbacks', '/#rollback'],
  ['Data', '/#data'],
  ['Monitoring', '/monitoring/'],
  ['FAQ', '/#faq'],
  ['Docs', '/docs/'],
] as const

export function Nav({ page = '/' }: { page?: string }) {
  return (
    <header className={s.nav}>
      <a href={page === '/' ? '/#top' : '/'} className={s.logo} aria-label={page === '/' ? 'Pier, back to top' : 'Pier, home'}>
        <Logo />
        <span>pier</span>
      </a>
      <nav aria-label="Main" className={s.links}>
        {links.map(([l, h]) => (
          <a key={h} href={h} aria-current={h === page ? 'page' : undefined}>
            {l}
          </a>
        ))}
      </nav>
      <div className={s.end}>
        <a href="/docs/" className={s.docs}>
          Docs
        </a>
        <a href="#install" className={s.cta}>
          Install
        </a>
      </div>
    </header>
  )
}
