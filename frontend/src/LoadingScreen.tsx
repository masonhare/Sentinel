import SentinelLogo from "./SentinelLogo";
export default function LoadingScreen({initial=false,local=false}:{initial?:boolean;local?:boolean}) {
  return <main className="portal-loading" aria-busy="true" aria-label="Loading Sentinel">
    <section className="portal-loading-content">
      <div className="portal-loading-brand"><span className="portal-loading-mark"><SentinelLogo/></span><span>SENTINEL<small>NETWORK MONITORING</small></span></div>
      <h1>{initial?"Connecting to Sentinel":"Opening your workspace"}</h1>
      <p>Your network overview will be ready shortly.</p>
      <div className="portal-loading-status" role="status"><span className="portal-loading-spinner" aria-hidden="true"/>{initial?"Checking your session…":local?"Preparing local monitoring…":"Loading workspace…"}</div>
    </section>
  </main>;
}
