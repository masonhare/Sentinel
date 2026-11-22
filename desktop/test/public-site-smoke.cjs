const {app,BrowserWindow}=require('electron');const {readFileSync,writeFileSync,mkdirSync}=require('node:fs');const {join}=require('node:path');const capture=require('./capture.cjs');
const directory=process.env.SENTINEL_TEST_DIR,server=process.env.SENTINEL_TEST_SERVER;if(!directory||!server)throw new Error('Isolated public-site test required.');mkdirSync(directory,{recursive:true});app.setPath('userData',join(directory,'browser'));
app.commandLine.appendSwitch('host-resolver-rules','MAP '+new URL(server).hostname+' '+process.env.SENTINEL_TEST_LAN_ADDRESS);
const accounts=JSON.parse(readFileSync(process.env.SENTINEL_TEST_ACCOUNTS,'utf8')),pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn){for(let i=0;i<220;i++){if(await fn())return;await pause(150);}throw new Error('Public-site check timed out.');}
const watchdog=setTimeout(()=>app.exit(1),60000);
app.whenReady().then(async()=>{try{
 const win=new BrowserWindow({width:1400,height:1050,webPreferences:{sandbox:true,contextIsolation:true,nodeIntegration:false}});win.webContents.setWindowOpenHandler(()=>({action:'deny'}));await win.loadURL(server);
 await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('.public-download-button')`));await pause(400);writeFileSync(join(directory,'windows-download.png'),(await capture(win)).toPNG());
 if(await win.webContents.executeJavaScript(`!!document.querySelector('.sentinel-app,.portal-toolbar')`))throw new Error('Browser root exposed monitoring UI.');
 if(!await win.webContents.executeJavaScript(`document.querySelector('.public-changelog[open]')?.textContent.includes('Bug fixes')&&document.querySelector('.public-release-label')?.textContent.includes('v0.1.0')`))throw new Error('Release version or grouped changelog missing.');
 await win.webContents.executeJavaScript(`document.querySelector('.public-release-section').scrollIntoView({block:'start'})`);win.webContents.invalidate();await pause(600);writeFileSync(join(directory,'changelog.png'),(await capture(win)).toPNG());
 win.webContents.setZoomFactor(.8);await win.webContents.executeJavaScript(`window.scrollTo(0,0)`);win.webContents.invalidate();await pause(600);writeFileSync(join(directory,'download-overview.png'),(await capture(win)).toPNG());
 win.webContents.setZoomFactor(1);win.setSize(420,900);await pause(400);writeFileSync(join(directory,'download-mobile.png'),(await capture(win)).toPNG());
 if(await win.webContents.executeJavaScript(`document.documentElement.scrollWidth>innerWidth`))throw new Error('Download page overflows on mobile.');
 win.setSize(1400,1050);win.webContents.setZoomFactor(1);

 const token=await win.webContents.executeJavaScript(`(async()=>{const post=async(path,body,headers={})=>{const r=await fetch('/api/portal/'+path,{method:'POST',headers:{'Content-Type':'application/json',...headers},body:JSON.stringify(body)});if(!r.ok)throw new Error('Test request failed: '+path);return r.json();};const a=await post('login',${JSON.stringify({email:accounts[0].email,password:accounts[0].password})});const list=await(await fetch('/api/portal/workspaces')).json();const own=list.find(w=>w.role==='owner');const invitation=await post('invite',{email:${JSON.stringify(accounts[1].email)}},{'X-Sentinel-CSRF':a.csrf,'X-Sentinel-Workspace':own.id});await post('logout',{}, {'X-Sentinel-CSRF':a.csrf});return invitation.token;})()`);
 const requests=[];win.webContents.session.webRequest.onBeforeRequest({urls:[server+'/api/*']},(details,done)=>{requests.push(new URL(details.url).pathname);done({});});
 await win.loadURL(server+'/?invite='+encodeURIComponent(token));await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('input[name=email]')`));
 if(await win.webContents.executeJavaScript(`!!document.querySelector('.sentinel-app,.portal-toolbar')||!!location.search.includes('invite=')`))throw new Error('Invitation page exposed monitoring UI or retained its token.');
 await win.webContents.executeJavaScript(`(()=>{document.querySelector('input[name=email]').value=${JSON.stringify(accounts[1].email)};document.querySelector('input[name=password]').value=${JSON.stringify(accounts[1].password)};document.querySelector('form').requestSubmit();})()`);
 await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].some(b=>b.textContent==='Accept invitation')`));await pause(250);writeFileSync(join(directory,'accept-invitation.png'),(await capture(win)).toPNG());
 await win.webContents.executeJavaScript(`[...document.querySelectorAll('button')].find(b=>b.textContent==='Accept invitation').click()`);await until(()=>win.webContents.executeJavaScript(`document.body.textContent.includes('Invitation accepted')`));
 if(requests.some(path=>/\/api\/(devices|overview|changes|baselines|live|email)/.test(path)))throw new Error('Browser invitation fetched desktop monitoring data.');
 if(await win.webContents.executeJavaScript(`!!document.querySelector('.sentinel-app,.portal-toolbar')`))throw new Error('Acceptance opened the dashboard.');
 writeFileSync(join(directory,'invitation-accepted.png'),(await capture(win)).toPNG());console.log('PASS: browser download page, sign-in-first invitation, explicit acceptance and no desktop monitoring UI or API requests.');clearTimeout(watchdog);app.quit();
 }catch(error){console.error('FAIL:',error.message);clearTimeout(watchdog);app.exit(1);}});
