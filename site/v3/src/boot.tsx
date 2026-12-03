import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource/schibsted-grotesk/400.css'
import '@fontsource/schibsted-grotesk/500.css'
import '@fontsource/schibsted-grotesk/600.css'
import '@fontsource/red-hat-mono/400.css'
import '@fontsource/red-hat-mono/500.css'
import './styles/tokens.css'
import './styles/base.css'

/** Starts a page. Each page has its own HTML file and entry. */
export function boot(page: ReactNode) {
  // Motion is opt-in: only with JS running and no request for reduced motion.
  if (!window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    document.documentElement.classList.add('motion')
  }
  createRoot(document.getElementById('root')!).render(<StrictMode>{page}</StrictMode>)
}
