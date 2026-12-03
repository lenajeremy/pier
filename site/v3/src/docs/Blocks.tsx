import { Fragment } from 'react'
import { Code, Tabs } from './Code'
import { figures } from './figures'
import { plain, type Block, type Inline } from './markdown'
import s from './Blocks.module.css'

export function Text({ text }: { text: Inline[] }) {
  return text.map((t, i) => {
    if (typeof t === 'string') return <Fragment key={i}>{t}</Fragment>
    if ('code' in t) return <code key={i} data-long={t.code.length > 30 || undefined}>{t.code}</code>
    if ('strong' in t) return <strong key={i}><Text text={t.strong} /></strong>
    return <a key={i} href={t.href}><Text text={t.text} /></a>
  })
}

export function Blocks({ blocks }: { blocks: Block[] }) {
  return blocks.map((b, i) => <One key={i} block={b} />)
}

function One({ block: b }: { block: Block }) {
  switch (b.kind) {
    case 'p':
      return <p className={s.p}><Text text={b.text} /></p>
    case 'h2':
    case 'h3': {
      const H = b.kind
      return (
        <H id={b.id} className={s[b.kind]}>
          <a href={`#${b.id}`}>{b.title}</a>
        </H>
      )
    }
    case 'code':
      return <Code block={b} />
    case 'tabs':
      return <Tabs tabs={b.tabs} />
    case 'list':
      return (
        <ul className={s.list}>
          {b.items.map((item, i) => (
            <li key={i}><Blocks blocks={item} /></li>
          ))}
        </ul>
      )
    case 'steps':
      return (
        <ol className={s.steps} data-short={b.items.every((i) => i.length === 1) || undefined}>
          {b.items.map((item, i) => (
            <li key={i}>
              <span className={s.number} aria-hidden="true">
                {i + 1}
              </span>
              <div className={s.step}><Blocks blocks={item} /></div>
            </li>
          ))}
        </ol>
      )
    case 'table':
      return <Table head={b.head} rows={b.rows} />
    case 'note':
      return (
        <aside className={s.note} data-careful={b.careful || undefined} aria-label={b.careful ? 'Careful' : 'Note'}>
          <svg width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
            {b.careful ? <path d="M9 2.6 16.2 15H1.8L9 2.6ZM9 7.4v3.4M9 12.9v.1" /> : <path d="M9 16A7 7 0 1 0 9 2a7 7 0 0 0 0 14ZM9 8.4v3.8M9 5.8v.1" />}
          </svg>
          <div><Blocks blocks={b.body} /></div>
        </aside>
      )
    case 'links':
      return (
        <ul className={s.links}>
          {b.links.map((l) => (
            <li key={l.href}>
              <a href={l.href}>{l.title}</a>
              <span><Text text={l.text} /></span>
            </li>
          ))}
        </ul>
      )
    case 'figure': {
      const Figure = figures[b.name]
      return Figure ? <Figure /> : null
    }
  }
}

/** On a phone each row stands on its own: its first cell, then the rest with
 * their column's name where there's more than one. */
function Table({ head, rows }: { head: Inline[][]; rows: Inline[][][] }) {
  // Three columns or more stack on a phone with their names, unless they're only a word each.
  const tight = head.length > 2 && rows.every((r) => r.slice(1).every((c) => plain(c).length < 7))
  const named = head.length > 2 && !tight
  return (
    <table className={s.table} data-columns={head.length} data-tight={tight || undefined}>
      <thead>
        <tr>
          {head.map((h, i) => (
            <th key={i} scope="col"><Text text={h} /></th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={i}>
            {r.map((c, j) =>
              j === 0 ? (
                <th key={j} scope="row"><Text text={c} /></th>
              ) : (
                <td key={j} data-label={named ? plain(head[j]) : undefined}><div><Text text={c} /></div></td>
              ),
            )}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
