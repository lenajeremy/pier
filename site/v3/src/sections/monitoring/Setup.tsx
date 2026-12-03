import { useState } from 'react'
import { Flaps } from '../../flap/Flaps'
import { Heading } from '../../components/Heading'
import { useInView } from '../../lib/motion'
import p from '../Push.module.css'
import s from './Setup.module.css'

const steps = [
  ['Turn it on', 'in Server, on the dashboard'],
  ['Trace your app', "with OpenTelemetry's own package"],
  ['Deploy', 'the app already knows where to send it'],
]

const code: Record<string, [string, string?][]> = {
  Node: [
    ['# once', 'note'],
    ['npm install @opentelemetry/auto-instrumentations-node'],
    [''],
    ['# start command', 'note'],
    ['node --require @opentelemetry/auto-instrumentations-node/register server.js'],
  ],
  Python: [
    ['# once', 'note'],
    ['pip install opentelemetry-distro opentelemetry-exporter-otlp'],
    ['opentelemetry-bootstrap -a install'],
    [''],
    ['# start command', 'note'],
    ['opentelemetry-instrument python app.py'],
  ],
  Go: [
    ['// the exporter reads the variables Pier sets', 'note'],
    ['exp, _ := otlptracehttp.New(ctx)'],
    ['otel.SetTracerProvider(trace.NewTracerProvider(trace.WithBatcher(exp)))'],
    ['otel.SetTextMapPropagator(propagation.TraceContext{})'],
    ['http.ListenAndServe(addr, otelhttp.NewHandler(mux, "server"))'],
  ],
}

/** What turning traces on takes. The code is the dashboard's own. */
export function Setup() {
  const { ref, seen } = useInView<HTMLOListElement>()
  const [lang, setLang] = useState('Node')
  return (
    <section id="setup" className={s.section} aria-labelledby="setup-title">
      <div className={p.inner}>
        <div className={p.copy}>
          <Heading id="setup-title" text="On when you want it." className={p.title} />
          <p className={p.lede}>
            Analytics works from the start, and so do alerts about builds, health, databases and jobs. Traces, metrics and app
            logs are one switch. They use up to 1.6 GB of memory and keep 14 days.
          </p>
          <ol ref={ref} className={`${p.steps} ${s.steps}`}>
            {steps.map(([title, text], i) => (
              <li key={title}>
                <Flaps size="sm" columns={[{ width: 2 }]} values={[`0${i + 1}`]} play={seen} delay={i * 120} stagger={40} label={`Step ${i + 1}`} />
                <div className={p.stepText}>
                  <p className={p.stepTitle}>{title}</p>
                  <p className={p.stepSub}>{text}</p>
                </div>
              </li>
            ))}
          </ol>
          <a href="/docs/traces/" className={s.docs}>
            Traces and metrics in the docs
          </a>
        </div>
        <div className={s.side}>
          <div className={p.terminal}>
            <div className={s.bar}>
              <span>Trace your app</span>
              <div role="tablist" aria-label="Language" className={s.tabs}>
                {Object.keys(code).map((l) => (
                  <button key={l} type="button" role="tab" id={`tab-${l}`} aria-selected={l === lang} aria-controls="setup-code" onClick={() => setLang(l)}>
                    {l}
                  </button>
                ))}
              </div>
            </div>
            <pre id="setup-code" role="tabpanel" aria-labelledby={`tab-${lang}`} className={s.code}>
              {code[lang].map(([l, note], i) => (
                <code key={i} className={note && s.note}>
                  {l}
                </code>
              ))}
            </pre>
          </div>
          <dl className={s.runs}>
            {[
              ['Tempo', 'keeps the traces'],
              ['Loki', 'keeps the logs'],
              ['Prometheus', 'keeps the metrics'],
              ['Grafana', 'opens all three, for your own views'],
            ].map(([a, b]) => (
              <div key={a}>
                <dt>{a}</dt>
                <dd>{b}</dd>
              </div>
            ))}
          </dl>
        </div>
      </div>
    </section>
  )
}
