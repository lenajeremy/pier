/** The docs in reading order. Each slug is a file in pages/, and its address. */
export const groups: { title: string; pages: string[] }[] = [
  { title: 'Get started', pages: ['introduction', 'quickstart', 'how-it-works'] },
  { title: 'Set up the server', pages: ['install', 'domains', 'github'] },
  { title: 'Deploy', pages: ['deploy', 'frameworks', 'previews', 'rollbacks', 'variables', 'monorepos'] },
  { title: 'Add to your app', pages: ['sqlite', 'postgres', 'storage', 'jobs'] },
  { title: 'Watch your apps', pages: ['analytics', 'logs', 'traces', 'alerts'] },
  { title: 'Look after the server', pages: ['members', 'updates', 'maintenance'] },
  { title: 'Reference', pages: ['cli', 'server-options', 'environment', 'agents', 'troubleshooting'] },
]

export const order = groups.flatMap((g) => g.pages)

/** Where a page lives. The introduction is the docs' own address. */
export const href = (slug: string) => (slug === 'introduction' ? '/docs/' : `/docs/${slug}/`)

export function slugOf(path: string) {
  const name = path.replace(/^\/docs\/?/, '').replace(/\/$/, '')
  return order.includes(name) ? name : 'introduction'
}
