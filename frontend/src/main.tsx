import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'

import { getRuntime } from './api/client'
import { setViewNamespace } from './viewState'

const root = document.getElementById('root')!
root.textContent = 'Loading Sentinel…'
async function mount() {
  try {
    const runtime = await getRuntime(AbortSignal.timeout(5000))
    setViewNamespace(runtime.demoSession || undefined)
  } catch { setViewNamespace() }
  createRoot(root).render(<StrictMode><App /></StrictMode>)
}
void mount()
