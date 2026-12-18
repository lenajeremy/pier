import { useState, type FormEvent } from 'react'
import { api, ApiError } from '../lib/api'
import { Dialog } from './Dialog'
import { Spinner } from './Spinner'

type Renamed = { name: string; address: string }

// RenameDialog gives a project another name. Production moves to it too,
// unless its owner chose an address of its own, or says to leave it.
export function RenameDialog({ project, address, onClose, onDone }: {
  project: string
  address: string
  onClose: () => void
  onDone: (r: Renamed) => void
}) {
  const dot = address.indexOf('.')
  const domain = address.slice(dot + 1)
  const [name, setName] = useState(project)
  const [move, setMove] = useState(address.slice(0, dot) === project)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const next = name.replace(/^-+|-+$/g, '')
  const same = !next || next === project
  const to = `${next || project}.${domain}`
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (same) return
    setBusy(true)
    setProblem('')
    try {
      onDone(
        await api<Renamed>(`/api/projects/${encodeURIComponent(project)}/name`, {
          method: 'PUT',
          body: JSON.stringify({ name: next, move_address: move }),
        }),
      )
    } catch (err) {
      setProblem(err instanceof ApiError ? err.message : "Can't reach pierd.")
      setBusy(false)
    }
  }
  return (
    <Dialog
      title={`Rename ${project}`}
      busy={busy}
      onClose={onClose}
      onSubmit={submit}
      footer={
        <>
          <button className="btn quiet medium" type="button" disabled={busy} onClick={onClose}>
            Cancel
          </button>
          <button className="btn primary medium" type="submit" disabled={busy || same}>
            {busy && <Spinner />}
            {busy ? 'Renaming…' : 'Rename project'}
          </button>
        </>
      }
    >
      <p>Previews move to the new name. Data, variables and logs stay, and nothing is rebuilt.</p>
      <label className={'field' + (problem ? ' error' : '')}>
        <span className="field-label">Project name</span>
        <input
          className="input mono"
          value={name}
          maxLength={39}
          onChange={(e) => {
            setName(e.target.value.toLowerCase().replace(/[^a-z0-9-]/g, '-').replace(/-{2,}/g, '-'))
            setProblem('')
          }}
          onFocus={(e) => e.target.select()}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
        />
        {problem && (
          <span className="field-message" role="alert">
            {problem}
          </span>
        )}
      </label>
      <div className="field">
        <label className="check">
          <input type="checkbox" checked={move} disabled={busy} onChange={(e) => setMove(e.target.checked)} />
          <span title={to}>
            Move production to <span className="mono">{to}</span>
          </span>
        </label>
        <span className="t-note">
          {!move ? `Production stays at ${address}.` : to === address ? 'Production is there already.' : `${address} stops working at once.`}
        </span>
      </div>
    </Dialog>
  )
}

// DeleteDialog deletes a project. It's the one action that asks for the
// project's name: it takes a live site down and nothing brings it back.
export function DeleteDialog({ project, address, onClose, onDone }: {
  project: string
  address: string
  onClose: () => void
  onDone: () => void
}) {
  const [typed, setTyped] = useState('')
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (typed.trim() !== project) return
    setBusy(true)
    setProblem('')
    try {
      await api(`/api/projects/${encodeURIComponent(project)}`, { method: 'DELETE' })
      onDone()
    } catch (err) {
      setProblem(err instanceof ApiError ? err.message : "Can't reach pierd.")
      setBusy(false)
    }
  }
  return (
    <Dialog
      title={`Delete ${project}?`}
      busy={busy}
      onClose={onClose}
      onSubmit={submit}
      footer={
        <>
          <button className="btn quiet medium" type="button" disabled={busy} onClick={onClose}>
            Cancel
          </button>
          <button className="btn danger medium" type="submit" disabled={busy || typed.trim() !== project}>
            {busy && <Spinner />}
            {busy ? 'Deleting…' : 'Delete project'}
          </button>
        </>
      }
    >
      <p>
        {address} and every preview go offline at once. Pier deletes the project's deployments, variables, domains, logs,
        database and files. It can't be undone.
      </p>
      <label className={'field' + (problem ? ' error' : '')}>
        <span className="field-label">
          Type <span className="mono">{project}</span> to confirm
        </span>
        <input
          className="input mono"
          value={typed}
          onChange={(e) => {
            setTyped(e.target.value)
            setProblem('')
          }}
          spellCheck={false}
          autoCapitalize="off"
          autoComplete="off"
        />
        {problem && (
          <span className="field-message" role="alert">
            {problem}
          </span>
        )}
      </label>
    </Dialog>
  )
}
