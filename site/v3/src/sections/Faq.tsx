import { useState } from 'react'
import { Flaps } from '../flap/Flaps'
import { Heading } from '../components/Heading'
import s from './Faq.module.css'

const items = [
  {
    q: 'What do I need to run Pier?',
    a: "A Linux server with Docker, and a wildcard DNS record such as *.pier.example.com pointing at it. Pier has Caddy built in for routing and certificates, so there's no proxy to set up. Traces, metrics and app logs are off until you turn them on, and use up to 1.6 GB of memory.",
  },
  {
    q: 'How close is it to Vercel?',
    a: "Close in workflow: git push deploys, a URL for every deployment, branch and pull request, previews that sleep when idle, instant rollbacks, scheduled jobs and analytics. It isn't a global network. Everything runs on your one server, so there's no CDN, no regions and no edge middleware.",
  },
  {
    q: 'Does it work with GitHub and monorepos?',
    a: 'Yes. Connect GitHub from the dashboard: the production branch goes live, other branches and pull requests get previews, and Pier comments with the link. One repository can deploy several projects, and a push builds only the ones it changes.',
  },
  {
    q: 'Where do my databases and files live?',
    a: "Postgres runs on your server, one for each project. Pier keeps the last 7 nightly backups of every database there too, and you can download them. Files go to buckets in your own Cloudflare R2 account.",
  },
  {
    q: 'Can my team use it?',
    a: 'Yes. Invite people as members, who can deploy and change every project, or as viewers, who can look but never see a variable\'s value. Nobody pays for a seat.',
  },
  {
    q: 'What happens to old deployments?',
    a: "Their containers stop right away when replaced, while their images and files stay on disk so rollbacks work without rebuilding. When you want the space back, the Server page removes inactive previews, old production deployments (keeping live production and the latest 3 per project), and Docker build cache.",
  },
  {
    q: 'Do sleeping apps use any memory?',
    a: "No. When a preview of a server app has had no visits for 30 minutes (you can change it), Pier stops its container. The next visit starts it again, so that one request waits while it boots. Production never sleeps.",
  },
  {
    q: 'How are environment variables stored?',
    a: "Encrypted in pierd's database on your server. Each variable is available to production, to previews, or to both, and reaches builds and containers as an ordinary environment variable.",
  },
  {
    q: 'How do I install and update it?',
    a: "Run the install command at the top of this page on a Linux server with Docker. It sets up Pier, then asks you to create the owner's account. On your computer, install the pier command with the second command under Install, then run pier login and pier deploy in a project. To update, press Update on the Server page or run pier upgrade --server.",
  },
]

/** The toggle is one tile that flips between + and −. */
export function Faq() {
  const [open, setOpen] = useState<Set<number>>(() => new Set([0]))
  const toggle = (i: number) =>
    setOpen((o) => {
      const n = new Set(o)
      if (n.has(i)) n.delete(i)
      else n.add(i)
      return n
    })

  return (
    <section id="faq" className={s.section} aria-labelledby="faq-title">
      <div className={s.inner}>
      <div className={s.intro}>
        <Heading id="faq-title" text="Questions about running Pier." className={s.title} />
        <p className={s.lede}>
          Something we didn't cover? Look in <a href="/docs/">the docs</a>, or <a href="https://github.com/lenajeremy/pier/issues">open an issue</a> and we'll answer it there.
        </p>
      </div>
      <ul className={s.list}>
        {items.map((it, i) => {
          const on = open.has(i)
          return (
            <li key={it.q} className={s.item}>
              <h3>
                <button type="button" className={s.q} aria-expanded={on} aria-controls={`faq-${i}`} id={`faq-q-${i}`} onClick={() => toggle(i)}>
                  <span>{it.q}</span>
                  <span className={s.tile} aria-hidden="true">
                    <Flaps size="sm" columns={[{ width: 1 }]} values={[on ? '-' : '+']} stagger={0} />
                  </span>
                </button>
              </h3>
              <div id={`faq-${i}`} role="region" aria-labelledby={`faq-q-${i}`} className={s.a} data-open={on ? '' : undefined}>
                <div>
                  <p>{it.a}</p>
                </div>
              </div>
            </li>
          )
        })}
      </ul>
      </div>
    </section>
  )
}
