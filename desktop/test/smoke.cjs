const capture=require('./capture.cjs');
// Native Electron integration driver. Use only with the isolated test server.
const {app,Menu,safeStorage}=require('electron');
console.log('Native integration driver starting.');
const {mkdirSync,writeFileSync,readFileSync}=require('node:fs');
const {join}=require('node:path');
const directory=process.env.SENTINEL_TEST_DIR;
if(!directory||!process.env.SENTINEL_TEST_SERVER||!process.env.SENTINEL_TEST_ACCOUNTS)throw new Error('Isolated smoke-test configuration required.');
app.setPath('userData',directory);mkdirSync(directory,{recursive:true});
const deployment=join(directory,'managed-deployment.json');writeFileSync(deployment,JSON.stringify({server:process.env.SENTINEL_TEST_SERVER,mode:'live'}));process.env.SENTINEL_TEST_DEPLOYMENT=deployment;
writeFileSync(join(directory,'connection.json'),JSON.stringify({server:'https://old-user-entered-server.invalid',mode:'live'}));
process.argv.push('--demo');
const client=require('../main.cjs');
const watchdog=setTimeout(()=>{console.error('FAIL: Native window stalled at',client.getWindow()?.webContents.getURL());app.exit(1);},70000);
app.on('before-quit',()=>clearTimeout(watchdog));
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(predicate,timeout=45000){const until=Date.now()+timeout;while(Date.now()<until){try{const result=await predicate();if(result)return result;}catch(error){if(!/Render frame was disposed|Execution context was destroyed/.test(error.message))throw error;}await pause(300);}throw new Error('Native client integration timed out.');}
app.whenReady().then(async()=>{
 try{
  const win=await until(()=>{const w=client.getWindow();return w&&!w.isDestroyed()&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith(process.env.SENTINEL_TEST_SERVER)?w:undefined;});
  if(await win.webContents.executeJavaScript(`!!document.querySelector('#server')||typeof window.sentinelDesktop.configure!=='undefined'`))throw new Error('End-user server setup is still exposed.');
  const account=JSON.parse(readFileSync(process.env.SENTINEL_TEST_ACCOUNTS,'utf8'))[0];
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('input[name="email"]')`));
  const controls=await win.webContents.executeJavaScript(`[...document.querySelectorAll('#sentinel-window-chrome button')].map(button=>{const b=button.getBoundingClientRect(),icon=button.querySelector('svg').getBoundingClientRect();return {x:b.x,y:b.y,width:b.width,height:b.height,iconY:icon.y,iconHeight:icon.height};})`);
  if(controls.length!==3||controls.some(c=>c.y!==controls[0].y||c.height!==32||c.iconY!==controls[0].iconY))throw new Error('Window controls are not aligned.');
  win.webContents.sendInputEvent({type:'mouseMove',x:Math.round(controls[1].x+20),y:Math.round(controls[1].y+16)});await pause(150);
  const hovered=await win.webContents.executeJavaScript(`[...document.querySelectorAll('#sentinel-window-chrome button')].map(button=>{const b=button.getBoundingClientRect();return {y:b.y,height:b.height};})`);
  if(hovered.some((c,i)=>c.y!==controls[i].y||c.height!==controls[i].height))throw new Error('Window control hover shifted its geometry.');
  // Exercise actual DOM values and the public sign-in form, including autofill.
  await win.webContents.executeJavaScript(`(()=>{document.querySelector('input[name="email"]').value=${JSON.stringify(account.email)};document.querySelector('input[name="password"]').value=${JSON.stringify(account.password)};document.querySelector('form').requestSubmit();})()`);
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('.portal-loading-content h1')`));
  await pause(200);writeFileSync(join(directory,'workspace-loading.png'),(await capture(win)).toPNG());
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('.portal-toolbar')`));
  await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('img.sentinel-logo')].some(image=>image.complete&&image.naturalWidth>0)`));
  const status=await win.webContents.executeJavaScript(`window.sentinelDesktop.connect()`);
  if(!status.running)throw new Error('Native collector did not start.');
  if(Menu.getApplicationMenu().getMenuItemById('sign-in'))throw new Error('Duplicate sign-in menu remains.');
  if(Menu.getApplicationMenu().items.some(item=>item.label==='Edit'))throw new Error('Edit menu still present.');
  await until(()=>win.webContents.executeJavaScript(`(async()=>{const account=await(await fetch('/api/portal/me')).json();const list=await(await fetch('/api/portal/workspaces')).json();const own=list.find(w=>w.role==='owner');return own&&own.collectionStatus==='Live collection connected';})()`),60000);
  await until(()=>win.webContents.executeJavaScript(`document.querySelector('.portal-toolbar')?.textContent.includes('Live collection connected')`));
  if(process.env.SENTINEL_TEST_LEGACY_DIRECTORY){
   const records=JSON.parse(safeStorage.decryptString(readFileSync(join(directory,'collector-credentials.json'))));
   if(!Object.values(records).includes(process.env.SENTINEL_TEST_LEGACY_DIRECTORY))throw new Error('Legacy database directory was not reused.');
   await win.webContents.executeJavaScript(`document.querySelector('button[aria-label="Settings"]').click()`);
   await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].some(b=>b.textContent==='Reset network data…'&&!b.disabled)`));
   const reset=await win.webContents.executeJavaScript(`(async()=>{const me=await(await fetch('/api/portal/me')).json();const list=await(await fetch('/api/portal/workspaces')).json();const own=list.find(w=>w.role==='owner');const response=await fetch('/api/network/reset',{method:'POST',headers:{'Content-Type':'application/json','X-Sentinel-CSRF':me.csrf,'X-Sentinel-Workspace':own.id,'X-Sentinel-Reset':'network'},body:JSON.stringify({confirmation:'RESET NETWORK'})});return {ok:response.ok,body:await response.json()};})()`);
   if(!reset.ok)throw new Error('Recovered collector reset failed: '+JSON.stringify(reset.body));
   console.log('PASS: automatic legacy collector reuse and network reset in an isolated demo workspace.');
   console.log('PASS: native sign-in with the existing demo database and collector credential.');
   app.quit();return;
  }
  await pause(1000);
  const image=await capture(win);writeFileSync(join(directory,'desktop.png'),image.toPNG());
  // Create an isolated shared workspace via the second seeded account, without changing app cookies.
  const teammate=JSON.parse(readFileSync(process.env.SENTINEL_TEST_ACCOUNTS,'utf8'))[1];
  const testAPI='http://127.0.0.1:18083';
  const login=await fetch(testAPI+'/api/portal/login',{method:'POST',headers:{'Content-Type':'application/json','Origin':testAPI},body:JSON.stringify({email:teammate.email,password:teammate.password})});
  if(!login.ok)throw new Error('Could not prepare investigator leave fixture.');
  const teammateSession=await login.json();const cookie=login.headers.get('set-cookie').split(';')[0];
  const headers={'Content-Type':'application/json','Origin':testAPI,'Cookie':cookie,'X-Sentinel-CSRF':teammateSession.csrf};
  const spaces=await(await fetch(testAPI+'/api/portal/workspaces',{headers})).json();const shared=spaces.find(w=>w.role==='owner');
  const invitation=await(await fetch(testAPI+'/api/portal/invite',{method:'POST',headers:{...headers,'X-Sentinel-Workspace':shared.id},body:JSON.stringify({email:account.email})})).json();
  const accepted=await win.webContents.executeJavaScript(`(async()=>{const me=await(await fetch('/api/portal/me')).json();return(await fetch('/api/portal/accept',{method:'POST',headers:{'Content-Type':'application/json','X-Sentinel-CSRF':me.csrf},body:JSON.stringify({token:${JSON.stringify(invitation.token)}})})).ok;})()`);
  if(!accepted)throw new Error('Could not accept isolated shared workspace.');
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('.portal-toolbar option[value="${shared.id}"]')`));
  await win.webContents.executeJavaScript(`(()=>{const select=document.querySelector('.portal-toolbar select');select.value=${JSON.stringify(shared.id)};select.dispatchEvent(new Event('change',{bubbles:true}));[...document.querySelectorAll('button')].find(b=>b.textContent==='Workspace access').click();})()`);
  await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].some(b=>b.textContent==='Leave workspace')`));
  if(await win.webContents.executeJavaScript(`document.querySelector('dialog').textContent.includes('Collector connection')`))throw new Error('Manual collector management is still visible.');
  await win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].find(b=>b.textContent==='Leave workspace').click()`);
  await pause(1200);writeFileSync(join(directory,'leave-workspace.png'),(await capture(win)).toPNG());
  await win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].find(b=>b.textContent==='Confirm leave').click()`);
  await until(()=>win.webContents.executeJavaScript(`!document.querySelector('.portal-toolbar option[value="${shared.id}"]')&&!document.querySelector('dialog[open]')`));
  if(!(await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`)).running)throw new Error('Leaving an invited workspace stopped the own collector.');
  // Fake only the email API so visual/report-flow checks never send real mail.
  await win.webContents.executeJavaScript(`(()=>{
   const original=window.fetch;window.__restoreEmailFetch=()=>{window.fetch=original;};window.__reportDelivery='queued';window.__reportRequested=false;
   const config={from:'sentinelnet.noreply@gmail.com',senderName:'Sentinel',managerName:'Clinic Manager',replyTo:'manager@example.test',networkName:'Clinic',baseURL:location.origin,alerts:['manager@example.test'],digests:['manager@example.test'],audits:['it@example.test'],immediate:false,auditEnabled:true,minimum:'high',cooldownMinutes:60,hourlyLimit:10,digestSchedule:'off',auditSchedule:'off',hourUTC:9,weekdayUTC:1,auditHours:24};
   window.fetch=(url,options)=>{const path=String(url);if(!path.startsWith('/api/email/'))return original(url,options);let result=[];
    if(path.endsWith('/settings'))result={config,senderReady:true,nextAudit:0,nextDigest:0};
    if(path.endsWith('/audit')){window.__reportRequested=true;result={id:'visual-report',state:'queued'};}
    if(path.endsWith('/history')&&window.__reportRequested)result=[{id:'visual-report',kind:'audit',state:window.__reportDelivery,recipients:['it@example.test'],subject:'Network report',created:Date.now()/1000,attempts:1,error:''}];
    return Promise.resolve(new Response(JSON.stringify(result),{headers:{'Content-Type':'application/json'}}));};
   document.querySelector('button[aria-label="Settings"]').click();
  })()`);
  await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].some(b=>b.textContent==='Review report email')`));
  await win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].find(b=>b.textContent==='Review report email').click()`);
  await win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].find(b=>b.textContent==='Send report to IT').click()`);
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('button[data-delivery-state="queued"]')`));
  await win.webContents.executeJavaScript(`window.__reportDelivery='accepted'`);
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('button[data-delivery-state="accepted"]')`));
  await win.webContents.executeJavaScript(`document.querySelector('.email-confirmation').scrollIntoView({block:'center'})`);await pause(500);
  writeFileSync(join(directory,'report-confirmation.png'),(await capture(win)).toPNG());
  await win.webContents.executeJavaScript(`window.__restoreEmailFetch()`);
  await win.webContents.executeJavaScript(`(()=>{const button=[...document.querySelectorAll('button')].find(b=>b.textContent==='Sign out');button.click();})()`);
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('input[name="email"]')`));
  const stillRunning=await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`);
  if(!stillRunning.running)throw new Error('Signing out stopped local collection.');
  await win.webContents.executeJavaScript(`window.sentinelDesktop.guest()`).catch(error=>{if(!/Render frame was disposed|Execution context was destroyed/.test(error.message))throw error;});
  const guest=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('http://127.0.0.1:')?w:undefined;});
  if(guest!==win||win.isDestroyed())throw new Error('Guest mode replaced the native window.');
  await until(()=>guest.webContents.executeJavaScript(`document.body.textContent.includes('Server available')`));
  const available=await guest.webContents.executeJavaScript(`window.sentinelDesktop.serverStatus()`);if(!available.online)throw new Error('Read-only server availability probe failed.');
  if(!guest.webContents.getURL().startsWith('http://127.0.0.1:'))throw new Error('Server availability redirected the guest workspace automatically.');
  writeFileSync(join(directory,'server-available.png'),(await capture(guest)).toPNG());
  await guest.webContents.executeJavaScript(`document.querySelector('.guest-account-action button').click()`);
  await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith(process.env.SENTINEL_TEST_SERVER)?w:undefined;});
  if(client.getWindow()!==guest||guest.isDestroyed())throw new Error('Guest sign-in replaced the native window.');
  console.log('PASS: native sign-in, automatic owner pairing, local simulated collector, HTTPS synchronization, and collection after sign-out.');
  app.quit();
 }catch(error){
  console.error('FAIL:',error.message);
  const current=client.getWindow();
  if(current&&!current.isDestroyed()){
   console.error('SCREEN:',await current.webContents.executeJavaScript('document.body.innerText'));
   writeFileSync(join(directory,'failure.png'),(await capture(current)).toPNG());
  }
  process.exitCode=1;app.quit();
 }
});
