import { Heading } from '../components/Heading'
import { INK } from '../story'
import { Card } from './Kinds'
import s from './Kinds.module.css'

/** What an app needs beside it: the same cards as the kinds of app. */
export function Data() {
  return (
    <section id="data" className={s.section} aria-labelledby="data-title">
      <div className={s.head}>
        <Heading id="data-title" text="Postgres, files and jobs included." className={s.title} />
        <p className={s.lede}>Add them to a project from its dashboard. Your app gets what it needs to connect on its next deploy.</p>
      </div>
      <ul className={s.cards}>
        <Card
          figure="postgres"
          status="ready"
          ink={INK.teal}
          title="Postgres"
          text="A Postgres 18 server with pgvector for each project, on a network only its apps can reach. Production and previews get a database each, backed up every night."
        >
          <dl className={s.facts}>
            <div>
              <dt>Databases</dt>
              <dd>production, preview</dd>
            </div>
            <div>
              <dt>Apps read</dt>
              <dd>DATABASE_URL</dd>
            </div>
            <div>
              <dt>Last backup</dt>
              <dd className={s.teal}>03:00, 18.4 MB</dd>
            </div>
          </dl>
        </Card>
        <Card
          figure="files"
          status="public"
          ink={INK.pink}
          title="File storage"
          text="Private or public buckets in your own Cloudflare R2 account, each with a key that opens nothing else. S3 clients work with no setup."
        >
          <p className={s.mono}>$ pier storage put hero.jpg media</p>
          <p className={s.mono}>Uploaded hero.jpg to media/hero.jpg, 412 KB.</p>
          <p className={`${s.mono} ${s.break}`}>https://files-shop-media.pier.example.com/hero.jpg</p>
        </Card>
        <Card
          figure="schedule"
          status="daily"
          ink={INK.blue}
          title="Scheduled jobs"
          text="Run a command in a fresh container from production's image, or call a path on your app. Every run keeps its output, and a failed one sends an alert."
        >
          <dl className={s.facts}>
            <div>
              <dt>send-digest</dt>
              <dd>Every day at 08:00</dd>
            </div>
            <div>
              <dt>Last run</dt>
              <dd className={s.teal}>Done in 4.2s</dd>
            </div>
            <div>
              <dt>Next run</dt>
              <dd>Tomorrow at 08:00</dd>
            </div>
          </dl>
        </Card>
      </ul>
    </section>
  )
}
