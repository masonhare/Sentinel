import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import Portal from './Portal'

import { getRuntime } from './api/client'
import { setViewNamespace } from './viewState'

const root = document.getElementById('root')!
root.textContent = 'Loading Sentinel…'
async function mount() {
  try {
    const response = await fetch('/api/portal', { signal: AbortSignal.timeout(5000), credentials: 'same-origin' })
    if (response.ok && (await response.json()).enabled === true) {
      createRoot(root).render(<StrictMode><Portal /></StrictMode>)
      return
    }
  } catch { /* Legacy desktop mode has no account portal endpoint. */ }
  try {
    const runtime = await getRuntime(AbortSignal.timeout(5000))
    setViewNamespace(runtime.demoSession || undefined)
  } catch { setViewNamespace() }
  createRoot(root).render(<StrictMode><App /></StrictMode>)
}
void mount()
