// The story sheet: every name, ID and number on the page comes from here, so
// the board, the push, the rollback and the dashboard tell one story.

export const INK = {
  pink: 'var(--pink)', // Caddy: production
  violet: 'var(--violet)', // git: building, preview
  teal: 'var(--teal)', // Docker: healthy, awake
  blue: 'var(--blue)', // pierd
  asleep: 'var(--asleep)',
}

export type BoardRow = { address: string; sub: string; deployment: string; branch: string; status: string; ink: string }

export const board: BoardRow[] = [
  { address: 'blog.pier.example.com', sub: 'blog', deployment: '8f3a2c', branch: 'main', status: 'live', ink: INK.pink },
  { address: 'feat-search--blog', sub: 'feat-search', deployment: 'c19e77', branch: 'feat-search', status: 'building', ink: INK.violet },
  { address: 'docs.pier.example.com', sub: 'docs', deployment: '2b71e0', branch: 'main', status: 'live', ink: INK.pink },
  { address: 'status.pier.example.com', sub: 'status', deployment: '3d9c04', branch: 'main', status: 'healthy', ink: INK.teal },
  { address: 'shop.pier.example.com', sub: 'shop', deployment: '7b44d2', branch: 'main', status: 'rollback', ink: INK.pink },
  { address: 'feat-cart--shop', sub: 'feat-cart', deployment: '9a0f31', branch: 'feat-cart', status: 'asleep', ink: INK.asleep },
  { address: 'fix-rss--blog', sub: 'fix-rss', deployment: '41d0e9', branch: 'fix-rss', status: 'preview', ink: INK.violet },
]

/** Column widths, in tiles. */
export const COLS = { address: 23, deployment: 6, branch: 11, status: 8 }

export const pushLog: { at: string; tag?: [string, string]; text: string; strong?: boolean }[] = [
  { at: '0.00', text: '$ git push pier feat-search', strong: true },
  { at: '0.18', text: 'Writing objects: 100% (24/24), 8.31 KiB, done.' },
  { at: '0.21', tag: ['pier', INK.violet], text: 'received feat-search at c19e77' },
  { at: '0.40', tag: ['build', INK.teal], text: 'astro 4.16, found in package.json' },
  { at: '6.51', tag: ['build', INK.teal], text: 'npm ci, 312 packages in 6.1s' },
  { at: '9.71', tag: ['build', INK.teal], text: 'astro build, 214 files, 1.3 MB' },
  { at: '10.6', tag: ['deploy', INK.blue], text: 'kept as c19e77, never changed again' },
  { at: '11.0', tag: ['alias', INK.pink], text: 'feat-search--blog.pier.example.com' },
  { at: '11.2', tag: ['pier', INK.violet], text: 'preview ready in 11.2s', strong: true },
]

export const steps = [
  { title: 'Push', text: 'git push pier feat-search', time: '0.2s', until: 0.21 },
  { title: 'Build', text: 'astro build in a throwaway Docker container', time: '9.5s', until: 9.71 },
  { title: 'Deploy', text: 'kept as c19e77, never changed again', time: '0.9s', until: 10.6 },
  { title: 'Go live', text: 'feat-search--blog gets its address', time: '0.6s', until: 11.2 },
]

/** Why shop is rolled back on the board: its checkout got slow after d05e18.
 * Minutes count from 13:52. The rule, its alerts and its times follow
 * Pier's own: over 2 s at 14:02, fires after 5 minutes, fixed at 14:26. */
export const incident = {
  start: 13 * 60 + 52,
  /** p95 of POST /api/checkout, in seconds, a minute apart. */
  p95: [
    0.42, 0.4, 0.45, 0.41, 0.43, 0.4, 0.46, 0.7, 1.1, 1.6, 2.1, 2.5, 2.9, 3.1, 3.4, 3.7, 3.6, 3.9, 4.1, 3.9, 4.2, 4.4, 4.2, 4.0, 4.1, 3.8,
    4.0, 4.2, 4.1, 3.9, 4.0, 3.8, 3.9, 3.2, 1.8, 0.9, 0.5, 0.43, 0.45, 0.41, 0.44, 0.4, 0.42, 0.45, 0.41,
  ],
  line: 2,
  over: 10,
  fired: 15,
  found: 17,
  back: 34,
  deploys: [
    { id: 'd05e18', at: 6 },
    { id: '7b44d2', at: 32 },
  ],
  steps: [
    { title: 'Over the line', text: 'the checkout takes longer than 2 s' },
    { title: 'Alert', text: 'still over after 5 minutes, so #ops hears about it' },
    { title: 'Cause', text: 'its traces show one query taking 3.1 s' },
    { title: 'Fixed', text: 'rolled back to 7b44d2, and #ops hears that too' },
  ],
  posts: [
    { at: 15, ink: 'var(--red)', title: 'Firing: Checkout is slow', text: 'p95 response time of POST /api/checkout is 3.7 s, over 2 s for 5 minutes.' },
    { at: 34, ink: INK.teal, title: 'Fixed: Checkout is slow', text: 'Back under 2 s at 14:26 GMT, after 19 minutes. The peak was 4.4 s.' },
  ],
}

/** A day of shop's visitors, an hour at a time from 18:00 to 18:00. The hour
 * from 14:00 is the slow checkout's. */
export const day = {
  from: 18,
  views: [13028, 13750, 14303, 12643, 9251, 6041, 3689, 2021, 1302, 996, 1032, 1935, 3542, 6330, 9347, 11480, 12712, 13218, 13922, 13544, 10424, 12841, 13578, 13537],
  visitors: [3904, 4084, 4100, 3527, 2664, 1767, 1027, 610, 366, 294, 309, 580, 1044, 1786, 2787, 3304, 3641, 3874, 4019, 4081, 3142, 3820, 3875, 3949],
  /** Failed requests. A page view comes with about five requests. */
  errors: [96, 124, 118, 92, 95, 59, 26, 18, 11, 11, 10, 14, 40, 39, 75, 115, 82, 111, 80, 129, 683, 115, 146, 100],
  p95: [0.22, 0.23, 0.24, 0.22, 0.21, 0.2, 0.19, 0.18, 0.18, 0.17, 0.18, 0.18, 0.2, 0.21, 0.22, 0.23, 0.23, 0.24, 0.24, 0.23, 0.87, 0.24, 0.23, 0.23],
  /** Over the whole day: someone who comes back counts once. */
  total: { visitors: 48213, p95: 0.23 },
  pages: [
    ['/', 61204],
    ['/products', 38917],
    ['/products/linen-apron', 27455],
    ['/cart', 12108],
    ['/checkout', 5266],
  ] as [string, number][],
  referrers: [
    ['Direct', 88410],
    ['google.com', 52036],
    ['instagram.com', 31872],
    ['pinterest.com', 14290],
    ['t.co', 3118],
  ] as [string, number][],
  funnel: [
    ['Visited a page', 48213],
    ['add_to_cart', 6940],
    ['checkout_started', 3318],
    ['order', 2341],
  ] as [string, number][],
}

export type Span = { name: string; service: 'pier' | 'shop'; depth: number; at: number; ms: number; by?: string; attrs: [string, string][] }

/** One of the checkouts the alert was about, at 14:09. Times are in ms. */
export const trace = {
  id: '5c1e08f2',
  ms: 3420,
  started: '14:09:12.204',
  deployment: 'd05e18',
  slow: 5,
  spans: [
    { name: 'POST /api/checkout', service: 'pier', depth: 0, at: 0, ms: 3420, attrs: [['http.response.status_code', '200'], ['pier.deployment', 'd05e18'], ['pier.environment', 'production']] },
    { name: 'POST /api/checkout', service: 'shop', depth: 1, at: 6, ms: 3406, by: 'POST /api/checkout', attrs: [['http.route', '/api/checkout'], ['http.response.status_code', '200']] },
    { name: 'auth.session', service: 'shop', depth: 2, at: 9, ms: 11, by: 'POST /api/checkout', attrs: [['customer.id', 'cus_8fLw2Rq0']] },
    { name: 'SELECT sessions', service: 'shop', depth: 3, at: 11, ms: 7, by: 'auth.session', attrs: [['db.system', 'postgresql'], ['db.query.text', 'SELECT * FROM sessions WHERE id = $1']] },
    { name: 'cart.price', service: 'shop', depth: 2, at: 24, ms: 3128, by: 'POST /api/checkout', attrs: [['cart.items', '3']] },
    { name: 'SELECT prices', service: 'shop', depth: 3, at: 28, ms: 3104, by: 'cart.price', attrs: [['db.system', 'postgresql'], ['db.namespace', 'production'], ['db.query.text', 'SELECT * FROM prices WHERE product_id = ANY($1) ORDER BY valid_from DESC']] },
    { name: 'payments.charge', service: 'shop', depth: 2, at: 3160, ms: 238, by: 'POST /api/checkout', attrs: [['payment.amount', '48.20'], ['payment.currency', 'usd']] },
    { name: 'POST api.stripe.com', service: 'shop', depth: 3, at: 3166, ms: 226, by: 'payments.charge', attrs: [['server.address', 'api.stripe.com'], ['http.response.status_code', '200']] },
    { name: 'INSERT orders', service: 'shop', depth: 2, at: 3400, ms: 9, by: 'POST /api/checkout', attrs: [['db.system', 'postgresql'], ['db.query.text', 'INSERT INTO orders (customer_id, total) VALUES ($1, $2)']] },
  ] as Span[],
  logs: [
    { at: 20, level: 'info', service: 'shop', span: 2, text: 'session ok for cus_8fLw2Rq0' },
    { at: 3132, level: 'warn', service: 'shop', span: 5, text: 'slow query: SELECT prices took 3,104 ms' },
    { at: 3398, level: 'info', service: 'shop', span: 6, text: 'charged $48.20, pi_3QkT8mZr' },
    { at: 3420, level: 'info', service: 'pier', span: 0, text: 'POST /api/checkout 200 in 3.42 s' },
  ],
}

/** The same 45 minutes as the incident, in its logs and in a metric. */
export const around = {
  slow: [0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 4, 3, 4, 5, 4, 4, 3, 5, 4, 4, 5, 3, 4, 4, 5, 4, 3, 5, 4, 4, 3, 4, 4, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
  lines: [
    { at: '14:09:15.336', ms: '3,104', trace: '5c1e08f2' },
    { at: '14:08:57.871', ms: '2,960', trace: 'e27f4401' },
    { at: '14:08:41.410', ms: '3,377', trace: '77ad01c3' },
    { at: '14:08:20.092', ms: '2,815', trace: '1c2be7d0' },
  ],
  orders: [
    2.5, 2.4, 2.5, 2.4, 2.6, 2.5, 2.5, 2.4, 2.3, 2.2, 2.0, 1.8, 1.5, 1.3, 1.2, 1.1, 1.0, 0.9, 1.0, 0.9, 0.9, 0.9, 0.9, 0.8, 0.9, 0.9, 0.9, 0.9,
    1.0, 0.9, 0.9, 0.9, 0.9, 1.0, 1.2, 1.5, 1.8, 2.1, 2.3, 2.4, 2.5, 2.4, 2.5, 2.5, 2.5,
  ],
}

/** What Pier sends by itself, in its own words: the trouble, then the fix. */
export const alerts = [
  { when: 'A build fails', bad: 'blog: production deploy failed', good: 'blog: production deploys work again' },
  { when: 'An app fails three health checks', bad: 'status: production is failing its health check', good: 'status: production is healthy again' },
  { when: 'Postgres stops answering', bad: "shop: the database isn't answering", good: 'shop: the database is answering again' },
  { when: 'A nightly backup fails', bad: 'shop: the nightly database backup failed', good: 'shop: the nightly database backup worked again' },
  { when: 'A scheduled job fails', bad: 'blog: job send-digest failed', good: 'blog: job send-digest works again' },
  { when: 'A rule you wrote is crossed', bad: 'Firing: Checkout is slow', good: 'Fixed: Checkout is slow' },
]
