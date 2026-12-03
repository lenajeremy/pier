import { Page } from './components/Page'
import { Ending } from './sections/Ending'
import { Intro } from './sections/monitoring/Intro'
import { Visits } from './sections/monitoring/Visits'
import { Traces } from './sections/monitoring/Traces'
import { Around } from './sections/monitoring/Around'
import { Alerts } from './sections/monitoring/Alerts'
import { Setup } from './sections/monitoring/Setup'

/** One day of the shop, from its visitors to the alert about its checkout. */
export function Monitoring() {
  return (
    <Page top={<Intro />}>
      <Visits />
      <Traces />
      <Around />
      <Alerts />
      <Setup />
      <Ending />
    </Page>
  )
}
