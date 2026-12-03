import { useEffect, type ReactNode } from 'react'
import { ScrollTrigger, startSmoothScroll } from '../lib/motion'
import { Footer } from '../sections/Footer'

/** What every page shares: smooth scrolling, links to sections, the footer. */
export function Page({ top, children }: { top: ReactNode; children: ReactNode }) {
  useEffect(() => {
    const lenis = startSmoothScroll()
    const find = (hash: string) => (hash === '#top' ? document.body : document.getElementById(hash.slice(1)))
    // Links within this page go through Lenis so pinned scenes stay in step.
    const onClick = (e: MouseEvent) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return
      const a = (e.target as HTMLElement).closest('a[href*="#"]') as HTMLAnchorElement | null
      if (!a || !lenis || a.pathname !== location.pathname || a.host !== location.host) return
      const el = find(a.hash)
      if (!el) return
      e.preventDefault()
      lenis.scrollTo(el, { offset: 0 })
      history.replaceState(null, '', a.hash)
    }
    document.addEventListener('click', onClick)
    // Pins are measured once the fonts have set the real line heights. A link
    // from another page lands on its section after that.
    let gone = false
    document.fonts?.ready.then(() => {
      if (gone) return
      ScrollTrigger.refresh()
      const el = location.hash.length > 1 && find(location.hash)
      if (!el) return
      if (lenis) lenis.scrollTo(el, { immediate: true, force: true })
      else el.scrollIntoView()
    })
    return () => {
      gone = true
      document.removeEventListener('click', onClick)
      lenis?.destroy()
    }
  }, [])

  return (
    <>
      <a className="skip-link" href="#install">
        Skip to installing Pier
      </a>
      {top}
      <main>{children}</main>
      <Footer />
    </>
  )
}
