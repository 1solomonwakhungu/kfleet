import * as React from 'react'
import { ArchitectureSection } from '@/components/sections/ArchitectureSection'
import { ComparisonSection } from '@/components/sections/ComparisonSection'
import { CtaSection } from '@/components/sections/CtaSection'
import { FeaturesBento } from '@/components/sections/FeaturesBento'
import { HeroSection } from '@/components/sections/HeroSection'
import { McpSection } from '@/components/sections/McpSection'
import { MetricsStrip } from '@/components/sections/MetricsStrip'
import { Navbar } from '@/components/sections/Navbar'
import { QuickstartSection } from '@/components/sections/QuickstartSection'
import { SiteFooter } from '@/components/sections/SiteFooter'
import { SpecTableSection } from '@/components/sections/SpecTableSection'
import { TradeoffsAndFaqSection } from '@/components/sections/TradeoffsAndFaqSection'

type TonalTheme = 'light' | 'dark'

const themeListeners = new Set<() => void>()

function subscribeTheme(listener: () => void) {
  themeListeners.add(listener)
  return () => {
    themeListeners.delete(listener)
  }
}

function getClientTheme(): TonalTheme {
  return document.documentElement.dataset.tonalTheme === 'dark' ? 'dark' : 'light'
}

function getServerTheme(): TonalTheme {
  return 'light'
}

function App() {
  const theme = React.useSyncExternalStore(subscribeTheme, getClientTheme, getServerTheme)

  const toggleTheme = React.useCallback(() => {
    const next: TonalTheme = getClientTheme() === 'dark' ? 'light' : 'dark'
    document.documentElement.dataset.tonalTheme = next
    try {
      window.localStorage.setItem('kfleet-tonal-theme', next)
    } catch {
      // Ignore storage access errors in restricted browsers.
    }
    for (const listener of themeListeners) {
      listener()
    }
  }, [])

  return (
    <div
      id="top"
      className="flex min-h-svh flex-col bg-[var(--t-bg)] text-[var(--t-ink)] transition-colors duration-200"
    >
      <a
        href="#main-content"
        className="sr-only rounded-full bg-[var(--t-cta-bg)] px-4 py-2 text-sm font-medium text-[var(--t-cta-fg)] focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:z-50"
      >
        Skip to content
      </a>
      <Navbar theme={theme} onToggleTheme={toggleTheme} />
      <main
        id="main-content"
        tabIndex={-1}
        className="flex flex-1 flex-col gap-20 pb-20 outline-none sm:gap-28 sm:pb-24"
      >
        <HeroSection />
        <MetricsStrip />
        <SpecTableSection />
        <FeaturesBento />
        <McpSection />
        <ArchitectureSection />
        <ComparisonSection />
        <QuickstartSection />
        <TradeoffsAndFaqSection />
        <CtaSection />
      </main>
      <SiteFooter />
    </div>
  )
}

export default App
