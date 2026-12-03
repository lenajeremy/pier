import { useState, type ReactNode } from 'react'
import { Flaps } from '../flap/Flaps'
import { INK } from '../story'
import s from './figures.module.css'

type Deployment = { id: string; branch: 'main' | 'feat/search'; failed?: boolean }
type Board = {
  /** Newest first. */
  made: Deployment[]
  live: string
  preview: string
  /** What production served before it was rolled back. */
  before?: string
  said: ReactNode
}

const ids = ['c19e77', '40be12', '9d3f58', 'e2a604', '71c8bd', 'a6f093', '2d5b1e', 'f87c40']
const ROWS = 6
const start: Board = {
  made: [
    { id: 'b41d07', branch: 'feat/search' },
    { id: '8f3a2c', branch: 'main' },
    { id: '41d0e9', branch: 'main' },
    { id: '7a2b10', branch: 'feat/search' },
    { id: '5e7a33', branch: 'main' },
    { id: '0c4fd9', branch: 'main' },
  ],
  live: '8f3a2c',
  preview: 'b41d07',
  said: 'Production serves 8f3a2c, and the branch serves b41d07.',
}

/** The newest deployments, with any that an address points at kept in. */
function trim(b: Board): Board {
  const made = [...b.made]
  while (made.length > ROWS) made.splice(made.map((d) => [b.live, b.preview, b.before].includes(d.id)).lastIndexOf(false), 1)
  return { ...b, made }
}

function push(b: Board, branch: Deployment['branch'], failed = false): Board {
  const id = ids.find((i) => !b.made.some((d) => d.id === i))!
  const made = [{ id, branch, failed }, ...b.made]
  if (failed) return trim({ ...b, made, said: `The build failed, so nothing moved. Production still serves ${b.live}.` })
  if (branch !== 'main') return trim({ ...b, made, preview: id, said: `The branch's address moved to ${id}. Production didn't change.` })
  if (b.before) return trim({ ...b, made, said: `${id} was built, but production is rolled back, so it waits. Promote it, or undo the rollback.` })
  return trim({ ...b, made, live: id, said: `Production moved to ${id}. The one before it, ${b.live}, is still there.` })
}

function rollback(b: Board): Board {
  if (b.before) return { ...b, live: b.before, before: undefined, said: `Production serves ${b.before} again, and new builds go live on their own.` }
  const older = b.made.slice(b.made.findIndex((d) => d.id === b.live) + 1).find((d) => d.branch === 'main' && !d.failed)
  return older ? { ...b, live: older.id, before: b.live, said: `Production moved back to ${older.id}. Nothing was built, so it took no time.` } : b
}

/** Deploys, branches and rollbacks to try. Only the addresses' tiles move. */
function Addresses() {
  const [board, setBoard] = useState(start)
  const touched = board !== start
  const canGoBack = rollback(board) !== board
  return (
    <div className={s.figure} role="group" aria-label="Try it: what each address serves">
      <div className={s.actions}>
        <button type="button" onClick={() => setBoard(push(board, 'main'))}>Push to main</button>
        <button type="button" onClick={() => setBoard(push(board, 'feat/search'))}>Push to feat/search</button>
        <button type="button" onClick={() => setBoard(push(board, 'main', true))}>Push a build that fails</button>
        <button type="button" disabled={!canGoBack} onClick={() => setBoard(rollback(board))}>{board.before ? 'Undo the rollback' : 'Roll back'}</button>
      </div>
      <dl className={s.addresses}>
        {([['shop.example.com', 'Production', board.live, INK.pink], ['feat-search--shop.example.com', 'The branch feat/search', board.preview, INK.violet]] as const).map(([host, what, id, ink]) => (
          <div key={host}>
            <dt>
              <code>{host}</code>
              <span>{what}</span>
            </dt>
            <dd>
              <Flaps size="md" columns={[{ width: 6 }]} values={[id]} inks={[ink]} stagger={40} label={id} />
            </dd>
          </div>
        ))}
      </dl>
      <p className={s.said} role="status">
        {board.said}
      </p>
      <div className={s.kept}>
        <p>The newest deployments, each with an address of its own</p>
        <ul>
          {board.made.map((d) => (
            <li key={d.id} data-failed={d.failed || undefined}>
              <code>{d.failed ? d.id : `shop-${d.id}.example.com`}</code>
              <span className={s.branch}>{d.branch}</span>
              <span className={s.state} data-state={d.failed ? 'failed' : d.id === board.live ? 'live' : d.id === board.preview ? 'preview' : undefined}>
                {d.failed ? 'Failed' : d.id === board.live ? 'Production' : d.id === board.preview ? 'Newest preview' : 'Kept'}
              </span>
            </li>
          ))}
        </ul>
        <button type="button" className={s.again} hidden={!touched} onClick={() => setBoard(start)}>
          Start again
        </button>
      </div>
    </div>
  )
}

export const figures: Record<string, () => ReactNode> = { addresses: Addresses }
