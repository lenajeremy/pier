import { readdirSync, readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import type { Plugin } from 'vite'
import { linksIn, parse, walk, type Page } from './src/docs/markdown'
import { href, order } from './src/docs/nav'

const dir = resolve(import.meta.dirname, 'src/docs/pages')

/** Gives every docs page an HTML file of its own, with its title and
 * description in it, and stops the build when a link in the docs leads
 * nowhere. */
export function docs(): Plugin {
  return {
    name: 'pier-docs',
    configureServer(server) {
      server.middlewares.use((req, _, next) => {
        if (/^\/docs(\/|$|\?)/.test(req.url ?? '') && !/\.\w+($|\?)/.test(req.url!)) req.url = '/docs/index.html'
        next()
      })
    },
    buildStart() {
      for (const problem of check()) this.error(problem)
    },
    generateBundle: {
      order: 'post',
      handler(_, bundle) {
        const shell = bundle['docs/index.html']
        if (shell?.type !== 'asset') return this.error('docs/index.html was not built')
        const html = String(shell.source)
        for (const slug of order) {
          const page = read(slug)
          const source = html
            .replaceAll('Pier docs', () => escape(slug === 'introduction' ? 'Pier docs' : `${page.title} | Pier docs`))
            .replaceAll('How to install Pier, deploy to it and look after it.', () => escape(page.description))
          if (slug === 'introduction') shell.source = source
          else this.emitFile({ type: 'asset', fileName: `docs/${slug}/index.html`, source })
        }
      },
    },
  }
}

const read = (slug: string): Page => parse(readFileSync(resolve(dir, `${slug}.md`), 'utf8'))
const escape = (text: string) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/"/g, '&quot;')

function check(): string[] {
  const problems: string[] = []
  const files = readdirSync(dir).map((f) => f.replace(/\.md$/, ''))
  for (const f of files) if (!order.includes(f)) problems.push(`docs: pages/${f}.md isn't in nav.ts`)
  const pages = new Map(order.map((slug) => [href(slug), read(slug)]))
  for (const slug of order) {
    const page = pages.get(href(slug))!
    if (!page.title || !page.description) problems.push(`docs: ${slug}.md needs a title and a description`)
    const ids = walk(page.blocks).flatMap((b) => (b.kind === 'h2' || b.kind === 'h3' ? [b.id] : []))
    for (const id of ids) if (ids.indexOf(id) !== ids.lastIndexOf(id)) problems.push(`docs: ${slug}.md has two headings called #${id}`)
    for (const link of linksIn(page.blocks)) {
      if (!/^(\/docs|#)/.test(link)) continue
      const [path, id] = link.split('#')
      const target = path ? pages.get(path) : page
      if (!target) problems.push(`docs: ${slug}.md links to ${link}, which isn't a page`)
      else if (id && !walk(target.blocks).some((b) => (b.kind === 'h2' || b.kind === 'h3') && b.id === id)) problems.push(`docs: ${slug}.md links to ${link}, and that page has no such heading`)
    }
  }
  return problems
}
