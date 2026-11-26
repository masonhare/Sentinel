const capture=require('./capture.cjs');
const {app,Menu,dialog}=require('electron');const {mkdirSync,writeFileSync,readFileSync,existsSync}=require('node:fs');const {join}=require('node:path');
const directory=process.env.SENTINEL_TEST_DIR;if(!directory)throw new Error('Isolated test profile required.');
mkdirSync(directory,{recursive:true});app.setPath('userData',directory);
const deployment=join(directory,'deployment.json');writeFileSync(deployment,JSON.stringify({server:'https://127.0.0.1:1',mode:'demo'}));process.env.SENTINEL_TEST_DEPLOYMENT=deployment;
process.argv.push('--demo');
const client=require('../main.cjs');
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(predicate,timeout=45000){const end=Date.now()+timeout;while(Date.now()<end){const result=await predicate();if(result)return result;await pause(250);}throw new Error('Guest test timed out.');}
const timer=setTimeout(()=>{console.error('FAIL: Guest test stalled.');app.exit(1);},80000);app.on('before-quit',()=>clearTimeout(timer));
app.whenReady().then(async()=>{try{
 if(!process.env.SENTINEL_GUEST_RESTART){
  const entry=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()?w:undefined;});
  await until(()=>entry.webContents.executeJavaScript(`!!document.querySelector('#guest')`));
  // Wait until the unavailable server was handled before entering local mode.
  await until(()=>client.getWindow()?.webContents.executeJavaScript(`document.querySelector('#status')?.textContent.includes('servers are unavailable')`));
  await client.getWindow().webContents.executeJavaScript(`document.querySelector('#guest').click()`);
 }
 let win=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('http://127.0.0.1:')?w:undefined;});
 await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('[aria-label="Guest workspace"]')`));
 await until(()=>win.webContents.executeJavaScript(`[...document.querySelectorAll('img.sentinel-logo')].some(image=>image.complete&&image.naturalWidth>0)`));
 await until(()=>win.webContents.executeJavaScript(`fetch('/api/devices').then(r=>r.json()).then(data=>Array.isArray(data)&&data.length>0)`));
 if(!process.env.SENTINEL_GUEST_RESTART){
  await until(()=>win.webContents.executeJavaScript(`fetch('/api/devices').then(r=>r.json()).then(data=>data.length>=3)`));
  win.show();win.focus();await win.webContents.executeJavaScript(`document.querySelector('button[aria-label="Devices"]').click()`);
  await pause(1200);win.webContents.invalidate();await pause(500);writeFileSync(join(directory,'desktop-preview.png'),(await capture(win)).toPNG());
 }
 const unauthorized=await fetch(new URL('/api/devices',win.webContents.getURL()));if(unauthorized.status!==401)throw new Error('Guest data exposed without local capability.');
 const explanation=await win.webContents.executeJavaScript(`fetch('/api/changes/test/explanation').then(r=>r.status)`);
 if(explanation!==403)throw new Error('Guest explanations are not blocked by the API.');
 if((await win.webContents.executeJavaScript(`window.sentinelDesktop.serverStatus()`)).online)throw new Error('Unavailable server reported online.');
 const saved=await win.webContents.executeJavaScript(`(async()=>{const state=await(await fetch('/api/live/learning')).json();${process.env.SENTINEL_GUEST_RESTART?"return state.discoverySettings.passiveOnly===true;":"const response=await fetch('/api/live/learning/discovery-settings',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({discoverySettings:{...state.discoverySettings,passiveOnly:true}})});return response.ok;"}})()`);
 if(!saved)throw new Error('Local guest settings did not save or survive restart.');
 if(!process.env.SENTINEL_GUEST_RESTART){
  const ready=async()=>{win=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('http://127.0.0.1:')?w:undefined;});await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('[aria-label="Guest workspace"]')`));};
  Menu.getApplicationMenu().getMenuItemById('stop-collection').click();
  await until(()=>Menu.getApplicationMenu().getMenuItemById('start-collection').enabled);await ready();
  if((await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`)).running)throw new Error('Stop did not pause collection.');
  Menu.getApplicationMenu().getMenuItemById('start-collection').click();
  await until(()=>Menu.getApplicationMenu().getMenuItemById('stop-collection').enabled);await ready();
  if(!(await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`)).running)throw new Error('Start did not resume collection.');
  const backup=join(directory,'roundtrip.sentinelbackup');dialog.showSaveDialog=async()=>({canceled:false,filePath:backup});
  const dataMenu=()=>Menu.getApplicationMenu().items.find(item=>item.label==='Data').submenu;
  dataMenu().items.find(item=>item.label==='Export local backup…').click();
  await until(()=>existsSync(backup)&&dataMenu().items[0].enabled);await ready();
  dialog.showOpenDialog=async()=>({canceled:false,filePaths:[backup]});dialog.showMessageBox=async()=>({response:1});
  dataMenu().items.find(item=>item.label==='Import local backup…').click();
  await until(()=>Menu.getApplicationMenu().getMenuItemById('start-collection').enabled);await ready();
  if((await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`)).running)throw new Error('Imported backup should start paused.');
  Menu.getApplicationMenu().getMenuItemById('start-collection').click();await until(()=>Menu.getApplicationMenu().getMenuItemById('stop-collection').enabled);await ready();
 }
 await win.webContents.executeJavaScript(`document.querySelector('.guest-account-action button').click()`);
 await until(()=>win.webContents.executeJavaScript(`document.querySelector('dialog[open] #guest-signin-title')?.textContent==='Sign-in is currently unavailable'`));
 await pause(700);writeFileSync(join(directory,'sign-in-unavailable.png'),(await capture(win)).toPNG());
 await win.webContents.executeJavaScript(`document.querySelector('.guest-signin-dialog-actions button:last-child').click()`);
 await until(()=>win.webContents.executeJavaScript(`!document.querySelector('dialog[open]')`));
 if(!win.webContents.getURL().startsWith('http://127.0.0.1:'))throw new Error('Failed sign-in removed the guest workspace.');
 if(!process.env.SENTINEL_GUEST_RESTART){
  Menu.getApplicationMenu().getMenuItemById('stop-collection').click();
  await until(()=>Menu.getApplicationMenu().getMenuItemById('start-collection').enabled);
  win=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('http://127.0.0.1:')?w:undefined;});
  await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('[aria-label="Guest workspace"]')`));
 }
 if((await win.webContents.executeJavaScript(`window.sentinelDesktop.status()`)).running)throw new Error('Paused state was lost.');
 await win.webContents.executeJavaScript(`document.querySelector('button[aria-label="Devices"]').click()`);
 await pause(1200);writeFileSync(join(directory,process.env.SENTINEL_GUEST_RESTART?'guest-restarted.png':'guest.png'),(await capture(win)).toPNG());
 const state=JSON.parse(readFileSync(join(directory,'guest-state-demo.json'),'utf8'));if(!state.enabled)throw new Error('Guest mode not remembered.');
 console.log('PASS: account-free guest workspace, simulated local collection, protected loopback API, saved discovery settings, and sign-in failure without losing guest access.');app.quit();
}catch(error){console.error('FAIL:',error.message);app.quit();}});
