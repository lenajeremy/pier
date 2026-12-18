import { SharedVariables } from './pages/SharedVariables'
import { Activity } from './pages/Activity'
import { Server } from './pages/Server'
import { Alerts } from './pages/Alerts'
import { Settings } from './pages/Settings'
import { GitHubImport } from './pages/GitHub'
import { GitHubIntegration, Integrations } from './pages/Integrations'
import { CloudflareIntegration } from './pages/Cloudflare'
import { useCallback, useEffect, useState } from 'react'
import { api, ApiError, type Project, type ProjectSummary, type Session } from './lib/api'
import { useData, useNow } from './lib/data'
import { Link, match, navigate, usePath } from './lib/router'
import { Shell } from './components/Shell'
import { Problem, ProjectHeader, Skeleton } from './components/ui'
import { SignIn } from './pages/SignIn'
import { Projects } from './pages/Projects'
import { ProjectDeployments } from './pages/ProjectDeployments'
import { DeploymentPage } from './pages/DeploymentPage'
import { NewProject } from './pages/NewProject'
import { Approve } from './pages/Approve'
import { Members } from './pages/Members'
import { ProjectSettings } from './pages/ProjectSettings'
import { Variables } from './pages/Variables'
import { Domains } from './pages/Domains'
import { Analytics, viewNames } from './pages/Analytics'
import { Invite } from './pages/Invite'
import { RoleProvider } from './lib/role'
import { Jobs } from './pages/Jobs'
import { Database } from './pages/Database'
import { Storage } from './pages/Storage'
import { JobPage, JobRunPage } from './pages/JobPage'

type Auth = { state: 'loading' } | { state: 'out'; address: string } | { state: 'in'; session: Session }

export function App() {
  const [auth, setAuth] = useState<Auth>({ state: 'loading' })
  const path = usePath()

  const check = useCallback(async () => {
    try {
      setAuth({ state: 'in', session: await api<Session>('/api/session') })
    } catch (e) {
      setAuth({ state: 'out', address: e instanceof ApiError && e.status === 401 ? '' : location.host })
    }
  }, [])

  useEffect(() => {
    check()
    const out = () => setAuth({ state: 'out', address: '' })
    // pierd reads a role on every request, so when it refuses something
    // the role has changed since the page loaded: ask again, and the page
    // switches off what the new role can't use.
    const changed = () => check()
    window.addEventListener('pier:signed-out', out)
    window.addEventListener('pier:role-changed', changed)
    // pierd came back as another release: the session says which.
    window.addEventListener('pier:refresh-session', changed)
    return () => {
      window.removeEventListener('pier:signed-out', out)
      window.removeEventListener('pier:role-changed', changed)
      window.removeEventListener('pier:refresh-session', changed)
    }
  }, [check])

  if (auth.state === 'loading') return null
  // An invite link opens its page signed in or not: it makes a new account.
  if (path === '/invite') {
    return <Invite signedIn={auth.state === 'in' ? auth.session : null} onJoined={(session) => setAuth({ state: 'in', session })} />
  }
  if (auth.state === 'out') return <SignIn address={auth.address} onSignedIn={(session) => setAuth({ state: 'in', session })} />
  return (
    <RoleProvider role={auth.session.user?.role ?? 'viewer'}>
      <Dashboard session={auth.session} />
    </RoleProvider>
  )
}

function Dashboard({ session }: { session: Session }) {
  const path = usePath()
  const now = useNow(15_000)
  if (path === '/approve') {
    return <Approve code={new URLSearchParams(location.search).get('code') ?? ''} now={now} />
  }
  return <Signed session={session} path={path} now={now} />
}

function Signed({ session, path, now }: { session: Session; path: string; now: number }) {
  const list = useData<{ projects: ProjectSummary[] }>('/api/projects', () => true, 5000)
  const projects = list.data?.projects ?? []

  const importing = match('/new/github/:id', path)
  const deployment = match('/projects/:name/deployments/:id', path)
  const jobRun = match('/projects/:name/jobs/:id/runs/:run', path)
  const job = match('/projects/:name/jobs/:id', path)
  const tab = match('/projects/:name/:tab', path)
  const home = match('/projects/:name', path)
  const name = deployment?.name ?? jobRun?.name ?? job?.name ?? tab?.name ?? home?.name

  let page: React.ReactNode
  if (name) {
    page = (
      // A deployment's page has its own Visit, for that deployment; one more
      // in the header, going somewhere else, would be a duplicate.
      <ProjectPage key={name} name={name} path={path} visit={!deployment}>
        {(project, reload) =>
          deployment ? (
            <DeploymentPage
              project={name}
              id={deployment.id}
              now={now}
              host={project.address}
              current={project.production?.deployment?.id}
              branch={project.production_branch || session.server.production_branch}
            />
          ) : jobRun ? (
            <JobRunPage key={jobRun.run} project={name} id={jobRun.id} run={jobRun.run} now={now} />
          ) : job ? (
            <JobPage key={job.id} project={name} id={job.id} now={now} />
          ) : tab?.tab === 'database' ? (
            <Database key={name} project={name} now={now} />
          ) : tab?.tab === 'storage' ? (
            <Storage key={name} project={name} now={now} />
          ) : tab?.tab === 'jobs' ? (
            <Jobs project={name} now={now} />
          ) : tab?.tab === 'analytics' || tab?.tab === 'logs' ? (
            <Analytics
              key={name}
              project={name}
              initial={tab.tab === 'logs' ? 'logs' : viewNames.find((v) => v === new URLSearchParams(location.search).get('view')) ?? 'overview'}
            />
          ) : tab?.tab === 'variables' ? (
            <Variables project={name} now={now} />
          ) : tab?.tab === 'settings' ? (
            <ProjectSettings key={name} project={name} address={project.address} onChanged={list.reload} />
          ) : tab?.tab === 'domains' ? (
            <Domains key={name} project={name} now={now} />
          ) : (
            <ProjectDeployments project={project} session={session} now={now} reload={reload} />
          )
        }
      </ProjectPage>
    )
  } else if (path === '/') {
    page = list.data ? (
      <Projects session={session} projects={projects} now={now} onChanged={list.reload} />
    ) : list.error ? (
      <main className="main global">
        <Problem>{list.error.message}</Problem>
      </main>
    ) : (
      <main className="main global">
        <div className="panel">
          <Skeleton rows={4} tall />
        </div>
      </main>
    )
  } else if (path === '/integrations') {
    page = <Integrations />
  } else if (path === '/integrations/github') {
    page = <GitHubIntegration />
  } else if (path === '/integrations/cloudflare') {
    page = <CloudflareIntegration />
  } else if (importing) {
    page = <GitHubImport id={importing.id} session={session} onCreated={list.reload} />
  } else if (path === '/new') {
    page = <NewProject session={session} onCreated={list.reload} />
  } else if (path === '/members') {
    page = <Members now={now} />
  } else if (path === '/activity') {
    page = <Activity projects={projects} now={now}/>
  } else if (path === '/shared-variables') {
    page = <SharedVariables projects={projects}/>
  } else if (path === '/server') {
    page = <Server version={session.server.version} />
  } else if (path === '/alerts') {
    page = <Alerts />
  } else if (path === '/settings') {
    page = <Settings email={session.user?.email ?? ''} />
  } else {
    page = (
      <main className="main global">
        <div className="empty">
          <span className="t-small t-strong">There's no page at {path}</span>
          <span className="t-caption t-muted">The address may be mistyped, or the page may have moved.</span>
          <Link className="btn quiet" to="/">
            Go to Projects
          </Link>
        </div>
      </main>
    )
  }

  return (
    <Shell session={session} projects={projects} path={path} project={name}>
      {page}
    </Shell>
  )
}

function ProjectPage({ name, path, visit, children }: {
  name: string
  path: string
  visit: boolean
  children: (p: Project, reload: () => void) => React.ReactNode
}) {
  // The answer carries every deployment of the project, so it's asked for
  // often only while a build or a restart is under way, to show it moving.
  const { data, error, reload } = useData<Project>(
    `/api/projects/${encodeURIComponent(name)}`,
    () => true,
    // A build GitHub has queued but not started has no record yet, so the
    // page asks often until it appears, instead of waiting 15 seconds.
    (p) =>
      p.github?.queued
        ? 2000
        : p.deployments.some((d) => d.status === 'building') || p.container?.state === 'restarting' || p.health?.state === 'restarting'
          ? 3000
          : 15_000,
  )
  // A link from before the project was renamed still finds it: the page
  // goes on at the name it has now.
  const called = data?.name
  useEffect(() => {
    if (called && called !== name) {
      navigate(`/projects/${called}` + path.slice(`/projects/${name}`.length) + location.search + location.hash, true)
    }
  }, [called, name, path])
  // A project that's gone, or pierd being away before anything has loaded.
  // Once it has loaded, a failed refresh keeps what's on screen.
  if (error && (error.status === 404 || !data)) {
    return (
      <main className="main global">
        <div className="empty">
          <span className="t-small t-strong">{error.status === 404 ? `There's no project called ${name}` : `Couldn't load ${name}`}</span>
          <span className="t-caption t-muted">
            {error.status === 404 ? 'It may have been deleted, or the address may be mistyped.' : error.message}
          </span>
          <Link className="btn quiet" to="/">
            Go to Projects
          </Link>
        </div>
      </main>
    )
  }
  return (
    <>
      <ProjectHeader
        name={name}
        address={data?.address ?? ''}
        url={data?.url ?? ''}
        live={visit && !!data?.production}
        path={path}
      />
      {data ? (
        children(data, reload)
      ) : (
        <main className="main">
          <div className="panel">
            <Skeleton rows={2} tall />
          </div>
          <div className="panel">
            <Skeleton rows={5} />
          </div>
        </main>
      )}
    </>
  )
}
