import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import Portal from './Portal'
import Guest from './Guest'
import PublicSite from './PublicSite'

import { getRuntime } from './api/client'
import { setViewNamespace } from './viewState'
import { setPortalSession } from './portalSession'

const root = document.getElementById('root')!
root.textContent = 'Loading Sentinel…'
async function mount() {
  if(!window.sentinelDesktop){createRoot(root).render(<StrictMode><PublicSite/></StrictMode>);return;}
  try {
    const response = await fetch('/api/portal', { signal: AbortSignal.timeout(5000), credentials: 'same-origin' })
    const portal = response.ok ? await response.json() : undefined
    if(portal?.guest===true){setPortalSession(undefined);setViewNamespace('guest');createRoot(root).render(<StrictMode><Guest/></StrictMode>);return;}
    if (portal?.enabled === true) {
      createRoot(root).render(<StrictMode><Portal demo={portal.demoAccounts === true} /></StrictMode>)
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
