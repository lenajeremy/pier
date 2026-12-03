import { Page } from './components/Page'
import { Hero } from './sections/Hero'
import { Push } from './sections/Push'
import { Kinds } from './sections/Kinds'
import { Rollback } from './sections/Rollback'
import { Data } from './sections/Data'
import { See } from './sections/See'
import { Watch } from './sections/Watch'
import { Dashboard } from './sections/Dashboard'
import { Architecture } from './sections/Architecture'
import { Compare } from './sections/Compare'
import { Faq } from './sections/Faq'
import { Ending } from './sections/Ending'

export function App() {
  return (
    <Page top={<Hero />}>
      <Push />
      <Kinds />
      <Rollback />
      <Data />
      <See />
      <Watch />
      <Dashboard />
      <Architecture />
      <Compare />
      <Faq />
      <Ending />
    </Page>
  )
}
