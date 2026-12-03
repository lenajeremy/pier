/** The Markdown the docs are written in, and nothing more:
 *
 *   ---                     the page's title and description
 *   ## and ###              headings, linked to by their words
 *   - item                  a list
 *   1. Step                 steps; what's indented under one belongs to it
 *   | a | b |               a table
 *   ```console              a terminal: `$ ` lines are typed, the rest is printed
 *   ```js title="app.js"    code
 *   > text                  a note; `> Careful: text` is a warning
 *   :::tabs                 the code blocks inside, one at a time
 *   :::links                a list of links, each with a line about it
 *   :::figure NAME          a drawing from figures.tsx
 */
export type Inline = string | { code: string } | { strong: Inline[] } | { href: string; text: Inline[] }
export type Code = { kind: 'code'; lang: string; title?: string; code: string }
export type Block =
  | Code
  | { kind: 'p'; text: Inline[] }
  | { kind: 'h2' | 'h3'; id: string; title: string }
  | { kind: 'list'; items: Block[][] }
  | { kind: 'steps'; items: Block[][] }
  | { kind: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { kind: 'note'; careful: boolean; body: Block[] }
  | { kind: 'tabs'; tabs: Code[] }
  | { kind: 'links'; links: { href: string; title: string; text: Inline[] }[] }
  | { kind: 'figure'; name: string }
export type Page = { title: string; description: string; blocks: Block[] }

export function parse(source: string): Page {
  const [, head = '', body = ''] = source.match(/^---\n([\s\S]*?)\n---\n([\s\S]*)$/) ?? [, '', source]
  const field = (name: string) => head.match(new RegExp(`^${name}: (.*)$`, 'm'))?.[1] ?? ''
  return { title: field('title'), description: field('description'), blocks: blocks(body.split('\n')) }
}

export const idOf = (title: string) =>
  title
    .toLowerCase()
    .replace(/['’`]/g, '')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')

const inlines = /`([^`]+)`|\*\*([^*]+)\*\*|\[([^\]]+)\]\(([^)]+)\)/g

export function inline(text: string): Inline[] {
  const out: Inline[] = []
  let at = 0
  for (const m of text.matchAll(inlines)) {
    if (m.index > at) out.push(text.slice(at, m.index))
    if (m[1] !== undefined) out.push({ code: m[1] })
    else if (m[2] !== undefined) out.push({ strong: inline(m[2]) })
    else out.push({ href: m[4], text: inline(m[3]) })
    at = m.index + m[0].length
  }
  if (at < text.length) out.push(text.slice(at))
  return out
}

/** The words alone, for search and for headings. */
export const plain = (text: Inline[]): string =>
  text.map((t) => (typeof t === 'string' ? t : 'code' in t ? t.code : plain('strong' in t ? t.strong : t.text))).join('')

const starts = /^(#{2,3} |```|- |\d+\. |\||> |:::)/

function blocks(lines: string[]): Block[] {
  const out: Block[] = []
  let i = 0
  // The lines from here on that `belongs` accepts.
  const take = (belongs: (line: string) => boolean) => {
    const from = i
    while (i < lines.length && belongs(lines[i])) i++
    return lines.slice(from, i)
  }
  while (i < lines.length) {
    const line = lines[i]
    if (!line.trim()) {
      i++
    } else if (line.startsWith('## ') || line.startsWith('### ')) {
      const title = plain(inline(line.replace(/^#+ /, '')))
      out.push({ kind: line.startsWith('### ') ? 'h3' : 'h2', id: idOf(title), title })
      i++
    } else if (line.startsWith('```')) {
      const [, lang = '', title] = line.match(/^```(\w*)(?: title="(.*)")?/) ?? []
      i++
      const code = take((l) => !l.startsWith('```')).join('\n')
      i++
      out.push({ kind: 'code', lang, title, code })
    } else if (/^(- |\d+\. )/.test(line)) {
      const marker = line.startsWith('- ') ? /^- / : /^\d+\. /
      const items: Block[][] = []
      while (i < lines.length && marker.test(lines[i])) {
        const indent = lines[i].match(marker)![0].length
        const first = lines[i++].replace(marker, '')
        const rest = take((l) => !l.trim() || l.startsWith(' '.repeat(indent)))
        items.push(blocks([first, ...rest.map((l) => l.slice(indent))]))
      }
      out.push({ kind: marker.source.startsWith('^-') ? 'list' : 'steps', items })
    } else if (line.startsWith('|')) {
      const rows = take((l) => l.startsWith('|')).map((l) => l.split(/(?<!\\)\|/).slice(1, -1).map((c) => inline(c.trim().replace(/\\\|/g, '|'))))
      out.push({ kind: 'table', head: rows[0], rows: rows.slice(2) })
    } else if (line.startsWith('> ')) {
      const text = take((l) => l.startsWith('>')).map((l) => l.replace(/^> ?/, ''))
      const careful = text[0].startsWith('Careful: ')
      out.push({ kind: 'note', careful, body: blocks([text[0].replace(/^Careful: /, ''), ...text.slice(1)]) })
    } else if (line.startsWith(':::')) {
      const [, name, arg] = line.match(/^:::(\w+) ?(.*)$/) ?? []
      i++
      if (name === 'figure') {
        out.push({ kind: 'figure', name: arg })
        continue
      }
      const inside = blocks(take((l) => l !== ':::'))
      i++
      if (name === 'tabs') out.push({ kind: 'tabs', tabs: inside.filter((b) => b.kind === 'code') })
      else if (name === 'links' && inside[0]?.kind === 'list') out.push({ kind: 'links', links: inside[0].items.map(link) })
      else throw new Error(`don't know :::${name}`)
    } else {
      out.push({ kind: 'p', text: inline(take((l) => !!l.trim() && !starts.test(l)).join(' ')) })
    }
  }
  return out
}

/** `[Title](address) What it's about.` */
function link([first]: Block[]) {
  const text = first?.kind === 'p' ? first.text : []
  const [a, ...rest] = text
  if (!a || typeof a === 'string' || !('href' in a)) throw new Error('a :::links item starts with a link')
  return { href: a.href, title: plain(a.text), text: rest.map((t, i) => (i === 0 && typeof t === 'string' ? t.trimStart() : t)) }
}

/** Every block, with the ones inside steps, lists and notes. */
export function walk(list: Block[]): Block[] {
  return list.flatMap((b) => [b, ...(b.kind === 'list' || b.kind === 'steps' ? b.items.flatMap(walk) : b.kind === 'note' ? walk(b.body) : [])])
}

/** Where a page's text links to. */
export function linksIn(list: Block[]): string[] {
  const of = (text: Inline[]): string[] => text.flatMap((t) => (typeof t === 'string' || 'code' in t ? [] : 'strong' in t ? of(t.strong) : [t.href, ...of(t.text)]))
  return walk(list).flatMap((b) =>
    b.kind === 'p' ? of(b.text) : b.kind === 'table' ? [...b.head, ...b.rows.flat()].flatMap(of) : b.kind === 'links' ? b.links.flatMap((l) => [l.href, ...of(l.text)]) : [],
  )
}
