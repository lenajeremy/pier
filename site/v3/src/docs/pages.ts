import { origin } from '../components/InstallCommand'
import { parse, plain, walk, type Block, type Page } from './markdown'
import { order } from './nav'

const files = import.meta.glob<string>('./pages/*.md', { query: '?raw', import: 'default', eager: true })
const parsed = new Map<string, Page>()

/** A page, read when it's first needed. The commands in it name this site. */
export function page(slug: string): Page {
  let p = parsed.get(slug)
  if (!p) parsed.set(slug, (p = parse(files[`./pages/${slug}.md`].replaceAll('{{origin}}', origin))))
  return p
}

export type Hit = { slug: string; page: string; id: string; title: string; text: string }
let index: Hit[] | undefined

/** Every section of every page, in reading order. */
function sections(): Hit[] {
  if (index) return index
  index = []
  for (const slug of order) {
    const p = page(slug)
    let at: Hit = { slug, page: p.title, id: '', title: p.title, text: p.description }
    index.push(at)
    for (const b of walk(p.blocks)) {
      if (b.kind === 'h2' || b.kind === 'h3') index.push((at = { slug, page: p.title, id: b.id, title: b.title, text: '' }))
      else at.text = `${at.text} ${words(b)}`.trim()
    }
  }
  return index
}

function words(b: Block): string {
  if (b.kind === 'p') return plain(b.text)
  if (b.kind === 'code') return b.code
  if (b.kind === 'tabs') return b.tabs.map((t) => t.code).join(' ')
  if (b.kind === 'table') return [...b.head, ...b.rows.flat()].map(plain).join(' ')
  if (b.kind === 'links') return b.links.map((l) => `${l.title} ${plain(l.text)}`).join(' ')
  return ''
}

/** "rollback" is also "roll back", and "log in" is "login". */
const closed = (text: string) => text.toLowerCase().replace(/[\s-]+/g, '')

export const terms = (query: string) => query.toLowerCase().split(/\s+/).filter(Boolean)

/** The sections that hold every word asked for, headings first. */
export function search(query: string): Hit[] {
  const all = terms(query)
  if (!all.length) return []
  const found: { hit: Hit; score: number }[] = []
  for (const hit of sections()) {
    const title = hit.title.toLowerCase()
    const name = hit.page.toLowerCase()
    const text = hit.text.toLowerCase()
    const whole = closed(title).includes(closed(query))
    let score = whole ? 16 : 0
    for (const t of all) {
      if (title.split(/\W+/).some((w) => w.startsWith(t))) score += 12
      else if (title.includes(t)) score += 6
      else if (name.includes(t)) score += 4
      else if (text.includes(t)) score += 1
      else if (!whole) score = -Infinity
    }
    if (score <= 0) continue
    if (!hit.id) score += 6
    if (all.length > 1 && text.includes(all.join(' '))) score += 4
    found.push({ hit, score })
  }
  const perPage: Record<string, number> = {}
  return found
    .sort((a, b) => b.score - a.score)
    .filter(({ hit }) => (perPage[hit.slug] = (perPage[hit.slug] ?? 0) + 1) <= 3)
    .slice(0, 14)
    .map((f) => f.hit)
}
