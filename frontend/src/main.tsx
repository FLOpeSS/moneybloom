import '@fontsource/barlow-semi-condensed/400.css'
import '@fontsource/barlow-semi-condensed/500.css'
import '@fontsource/barlow-semi-condensed/600.css'
import '@fontsource/ibm-plex-mono/400.css'
import '@fontsource/ibm-plex-mono/500.css'
import './styles/tokens.css'
import './styles/app.css'
import './styles/panels-security.css'
import './styles/panels-market.css'
import './styles/panels-economy.css'
import './styles/panels-map.css'
import './styles/pages-osint.css'

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import { applyTheme, currentTheme } from './shell/theme'

applyTheme(currentTheme())

const qc = new QueryClient({
  defaultOptions: {
    queries: { refetchOnWindowFocus: false, gcTime: 30 * 60_000 },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={qc}>
      <App />
    </QueryClientProvider>
  </StrictMode>,
)
