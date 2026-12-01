const {app,BrowserWindow,ipcMain,protocol,session,net,safeStorage,Menu,dialog,clipboard}=require('electron');
const {join}=require('node:path');
const {mkdirSync,readFileSync,writeFileSync,existsSync}=require('node:fs');
const {collectionKey,portalLink,launchMode,startupConfig,serverCollectionMode,connectedConfig,invitationClipboardText}=require('./lib/config.cjs');
const {Collector}=require('./lib/collector.cjs');
const {legacyCredential}=require('./lib/migrate.cjs');
const {isLocalServer}=require('./lib/local-handoff.cjs');
const {execFile}=require('node:child_process');
const {promisify}=require('node:util');
const execute=promisify(execFile);
app.setName('Sentinel');
const appMode=launchMode(process.argv);
protocol.registerSchemesAsPrivileged([{scheme:'sentinel-setup',privileges:{standard:true,secure:true,supportFetchAPI:true}}]);
let win,config,collector,connecting,quitting=false;
let connectionMessage='Connecting to Sentinel…',opening;
let guestURL='',guestStarting,serverProbe,guestFailure='';
async function serverStatus(){
 if(serverProbe)return serverProbe;
 serverProbe=(async()=>{
  if(!config)return {online:false};
  try{
   const response=await net.fetch(config.server+'/api/portal',{redirect:'error',cache:'no-store',signal:AbortSignal.timeout(5000)});
   const metadata=await response.json();
   if(!response.ok||metadata.enabled!==true)return {online:false};
   serverCollectionMode(metadata);return {online:true};
  }catch{return {online:false};}
 })();
 try{return await serverProbe;}finally{serverProbe=undefined;}
}
let connectionPhase='connecting',connectionTitle='Connecting to server',signedIn=false,collectionPaused=false,menuBusy=false;
async function localTransition(){connectionPhase='connecting';connectionTitle='Opening your network';connectionMessage='Preparing your local collection…';await open();}
function updateMenu(){
 if(!collector)return;
 const action=(fn,title)=>()=>{if(menuBusy)return;menuBusy=true;updateMenu();void Promise.resolve().then(fn).catch(error=>report(title,error.message)).finally(()=>{menuBusy=false;updateMenu();});};
 const template=[{label:'Sentinel',submenu:[
  {label:'Use guest mode',enabled:!collector.options?.guest||!collector.child,click:action(()=>startGuest(),'Guest workspace')},
  {type:'separator'},
  {id:'start-collection',label:'Start local collection',enabled:!collector.status().running,click:action(startCollection,'Start collection')},
  {id:'stop-collection',label:'Stop local collection',enabled:collector.status().running,click:action(stopCollection,'Stop collection')},
  {type:'separator'},{role:'quit'}]},
 {label:'Data',submenu:[{label:'Export local backup…',enabled:!!collector.options,click:action(exportBackup,'Export backup')},{label:'Import local backup…',click:action(importBackup,'Import backup')}]},
 {label:'View',submenu:[{role:'reload'},{role:'resetZoom'},{role:'zoomIn'},{role:'zoomOut'},{role:'togglefullscreen'}]}];
 if(menuBusy)for(const group of template)for(const item of group.submenu)if(item.click)item.enabled=false;
 Menu.setApplicationMenu(Menu.buildFromTemplate(template));
 if(win?.webContents.getURL().startsWith('sentinel-setup://app/')){win.setMenu(null);win.setMenuBarVisibility(false);}
 else if(win)win.setMenuBarVisibility(true);
}
async function refreshSession(){
 const current=win;if(!current||!config||new URL(current.webContents.getURL()).origin!==config.server){signedIn=false;updateMenu();return;}
 let authenticated=false;try{authenticated=!!(await request('/api/portal/me')).user;}catch{}
 if(win===current&&new URL(current.webContents.getURL()).origin===config.server){signedIn=authenticated;updateMenu();}
}
function rememberPaused(value){collectionPaused=value;if(config)saveConfig({...config,paused:value});updateMenu();}
function report(title,message){console.error(title+': '+message);if(!process.env.SENTINEL_TEST_DIR)dialog.showErrorBox(title,message);}
const configPath=()=>join(app.getPath('userData'),appMode==='demo'?'connection.demo.json':'connection.json');
const guestStatePath=()=>join(app.getPath('userData'),appMode==='demo'?'guest-state-demo.json':'guest-state.json');
function savedConfig(){try{return JSON.parse(readFileSync(configPath(),'utf8'));}catch{return undefined;}}
function saveConfig(value){mkdirSync(app.getPath('userData'),{recursive:true});writeFileSync(configPath(),JSON.stringify(value,null,2),{mode:0o600});config=value;}
function trusted(event,setup=false){
 if(!win||event.sender!==win.webContents||event.senderFrame!==win.webContents.mainFrame)throw new Error('Untrusted desktop request.');
 const origin=new URL(event.senderFrame.url).origin;
 if(setup&&event.senderFrame.url.startsWith('sentinel-setup://app/'))return;
 if(guestURL&&origin===guestURL)return;
 if(!config||origin!==config.server)throw new Error('Untrusted desktop origin.');
}
function credentials(){
 if(!safeStorage.isEncryptionAvailable())throw new Error('Windows credential encryption is unavailable.');
 const path=join(app.getPath('userData'),'collector-credentials.json');
 const records=existsSync(path)?JSON.parse(safeStorage.decryptString(readFileSync(path))):{};
 return {records,save:()=>writeFileSync(path,safeStorage.encryptString(JSON.stringify(records)),{mode:0o600})};
}
async function request(path,body,workspace,csrf){
 const response=await win.webContents.session.fetch(config.server+path,{method:body===undefined?'GET':'POST',credentials:'include',redirect:'error',headers:{Origin:config.server,...(body===undefined?{}:{'Content-Type':'application/json'}),...(workspace?{'X-Sentinel-Workspace':workspace}:{}),...(csrf?{'X-Sentinel-CSRF':csrf}:{})},...(body===undefined?{}:{body:JSON.stringify(body)}),signal:AbortSignal.timeout(30000)});
 const data=await response.json();if(!response.ok){const error=new Error(data.error||'Sentinel server request failed.');error.status=response.status;throw error;}return data;
}
async function connect(){
 if(connecting)return connecting;
 connecting=(async()=>{
  const next=connectedConfig(config,savedConfig(),await request('/api/portal'));
  if(next.mode!==config.mode){await collector.stop();collectionPaused=!!next.paused;}
  config=next;
  const account=await request('/api/portal/me');
  const list=await request('/api/portal/workspaces');const own=list.find(item=>item.role==='owner');
  if(!own)throw new Error('Your account has no owner workspace.');
  const mode=config.mode||'live';const identity=collectionKey(config.server,account.user.id,own.id,mode);
  const store=credentials();
  let directory=store.records[identity+':directory']||join(app.getPath('userData'),'collections',identity);
  let paired;
  try{paired=await request('/api/portal/client-collector',{credential:store.records[identity]||''},own.id,account.csrf);}
  catch(error){
   if(error.status!==409||store.records[identity]||existsSync(directory)||!await isLocalServer(config.server).catch(()=>false))throw error;
   const recovery=await request('/api/portal/client-collector',{recoverLocal:true},own.id,account.csrf);
   if(!recovery.localCollection)throw error;
   const credential=legacyCredential(recovery.localCollection);
   paired=await request('/api/portal/client-collector',{credential,existingOnly:true},own.id,account.csrf);
   // Continue using the same SQLite source and synchronization position.
   // Copying it would leave two independent collectors with one source identity.
   directory=recovery.localCollection;
   store.records[identity+':directory']=directory;
  }
  store.records[identity]=paired.credential;store.save();
  if(quitting)throw new Error('Sentinel is closing.');
  const options={identity,directory,server:config.server,credential:paired.credential,mode,interface:config.interface};
  if(collectionPaused){await collector.stop();collector.options=options;}
  const status=collectionPaused?{running:false,error:'Collection is paused. Start collection from the Sentinel menu.'}:await collector.start(options);
  saveConfig({...config,active:{user:account.user.id,workspace:own.id}});
  writeFileSync(guestStatePath(),JSON.stringify({enabled:false}));
  signedIn=true;updateMenu();return {workspace:own.id,...status};
 })();
 try{return await connecting;}finally{connecting=undefined;}
}
async function stopCollection(){
 if(connecting)await connecting.catch(()=>{});
 const options=collector.options;if(options?.guest)await localTransition();await collector.stop();rememberPaused(true);
 if(options?.guest)await startGuest({viewOnly:true,paused:true});
 updateMenu();
}
async function startCollection(){
 rememberPaused(false);
 try{if(collector.options?.guest)await startGuest();else if(signedIn)await connect();else if(config?.active)await resumeCollection();else await startGuest();}
 catch(error){rememberPaused(true);throw error;}finally{updateMenu();}
}
async function backupCommand(args){
 const binary=join(collector.resources,process.platform==='win32'?'sentinel-collector.exe':'sentinel-collector');
 return execute(binary,args,{windowsHide:true,timeout:120000,maxBuffer:65536});
}
async function exportBackup(){
 const options=collector.options;if(!options)throw new Error('Open your local collection first.');
 const selected=await dialog.showSaveDialog(win,{title:'Export local network backup',defaultPath:'Sentinel-'+new Date().toISOString().slice(0,10)+'.sentinelbackup',filters:[{name:'Sentinel backup',extensions:['sentinelbackup']}]});
 if(selected.canceled)return;
 const wasRunning=!!collector.child;if(options.guest)await localTransition();await collector.stop();
 try{await backupCommand(['--database',join(options.directory,'collector.db'),'--export-backup',selected.filePath,'--backup-mode',options.mode]);}
 finally{if(wasRunning){if(options.guest)await startGuest({viewOnly:options.viewOnly,paused:options.paused});else await collector.start(options);}updateMenu();}
}
async function importBackup(){
 const selected=await dialog.showOpenDialog(win,{title:'Import local network backup',properties:['openFile'],filters:[{name:'Sentinel backup',extensions:['sentinelbackup']}]});if(selected.canceled)return;
 const path=selected.filePaths[0];const manifest=JSON.parse((await backupCommand(['--inspect-backup',path])).stdout);
 const approval=await dialog.showMessageBox(win,{type:'question',title:'Restore local backup?',message:'Open this backup in guest mode?',detail:'This replaces the local guest network history. A recovery copy of the previous guest data is kept. Shared workspaces and accounts are unchanged. Collection starts paused.',buttons:['Cancel','Restore backup'],defaultId:0,cancelId:0});if(approval.response!==1)return;
 const previous=collector.options;const wasRunning=!!collector.child;if(previous?.guest)await localTransition();await collector.stop();
 try{await backupCommand(['--database',join(app.getPath('userData'),'guest',manifest.mode,'collector.db'),'--import-backup',path]);}
 catch(error){if(wasRunning&&previous){if(previous.guest)await startGuest({mode:previous.mode,viewOnly:previous.viewOnly,paused:previous.paused});else await collector.start(previous);}throw error;}
 await startGuest({mode:manifest.mode,viewOnly:true,paused:true});
}
function clientPartition(){return config?'persist:sentinel-'+collectionKey(config.server,'session','browser','live'):'sentinel-setup';}
function setupResponse(request){
 const url=new URL(request.url);const name={'/':'index.html','/setup.js':'setup.js','/setup.css':'setup.css','/sentinel.png':'sentinel.png'}[url.pathname];
 if(url.hostname!=='app'||!name)return new Response('',{status:404});
 return new Response(readFileSync(join(__dirname,name==='sentinel.png'?'assets':'setup',name)),{headers:{'Content-Type':name.endsWith('.png')?'image/png':name.endsWith('.js')?'text/javascript':name.endsWith('.css')?'text/css':'text/html','Cache-Control':'no-store'}});
}
async function open(server){
 signedIn=false;
 if(!win){
  // One persistent window and deployment session. Cookies and storage remain
  // isolated by web origin; the guest capability is attached only to its exact loopback origin.
  win=new BrowserWindow({width:1400,height:950,minWidth:800,minHeight:600,title:'Sentinel',frame:false,backgroundColor:'#0a1117',icon:join(__dirname,'assets','sentinel.png'),show:false,webPreferences:{preload:join(__dirname,'preload.cjs'),contextIsolation:true,nodeIntegration:false,sandbox:true,webSecurity:true,devTools:!app.isPackaged,partition:clientPartition()}});
  const current=win;
  current.webContents.session.webRequest.onBeforeSendHeaders({urls:['http://127.0.0.1/*']},(details,callback)=>{
   if(guestURL&&win&&details.webContentsId===win.webContents.id&&new URL(details.url).origin===guestURL)details.requestHeaders.Authorization='Bearer '+collector.guestToken;
   callback({requestHeaders:details.requestHeaders});
  });
  current.webContents.session.webRequest.onHeadersReceived({urls:['http://127.0.0.1/*']},(details,callback)=>{
   const headers={...details.responseHeaders};
   if(guestURL&&win&&details.webContentsId===win.webContents.id&&new URL(details.url).origin===guestURL)headers['Content-Security-Policy']=["default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"];
   callback({responseHeaders:headers});
  });
  current.webContents.session.setPermissionRequestHandler((_webContents,_permission,callback)=>callback(false));
  current.webContents.on('dom-ready',()=>{
   if(current.webContents.getURL().startsWith('sentinel-setup:'))return;
   void current.webContents.insertCSS(`html{--sentinel-window-inset:32px;padding-top:32px!important}#sentinel-window-chrome{position:fixed;top:0;left:0;right:0;height:32px;z-index:2147483647;display:flex;align-items:center;background:#0c151c;color:#a6bbc8;font:12px system-ui;-webkit-app-region:drag;user-select:none}#sentinel-window-chrome .window-title{padding-left:14px;flex:1}#sentinel-window-chrome button{display:grid;place-items:center;flex:0 0 40px;box-sizing:border-box;width:40px;height:32px;min-height:32px;line-height:1;margin:0;padding:0;border:0;border-radius:0;background:transparent;color:inherit;transform:none;transition:background-color 100ms;-webkit-app-region:no-drag}#sentinel-window-chrome button:hover{background:#263943;color:white;transform:none}#sentinel-window-chrome button:last-child:hover{background:#b43545}#sentinel-window-chrome svg{display:block;pointer-events:none}`).catch(()=>{});
  });
  if(process.env.SENTINEL_TEST_DIR){
   current.webContents.on('console-message',event=>console.log('Renderer:',event.message));
   current.webContents.on('did-fail-load',(_event,code,message)=>console.error('Load failed:',code,message));
   current.webContents.on('did-finish-load',()=>console.log('Loaded:',current.webContents.getURL()));
  }
  current.webContents.setWindowOpenHandler(({url})=>{try{if(config&&new URL(url).origin===config.server)void open(url);}catch{}return {action:'deny'};});
  current.webContents.on('will-navigate',(event,url)=>{try{const parsed=new URL(url);if((parsed.protocol==='sentinel-setup:'&&parsed.hostname==='app')||parsed.origin===config?.server||parsed.origin===guestURL)return;}catch{}event.preventDefault();});
  current.once('ready-to-show',()=>current.show());
  current.on('closed',()=>{if(win===current)win=undefined;});
 }
 if(!server){win.setMenu(null);win.setMenuBarVisibility(false);}
 await win.loadURL(server||'sentinel-setup://app/');
 updateMenu();if(server&&server!==guestURL)void refreshSession();
}
function link(raw){try{const deep=new URL(raw);if(deep.protocol!=='sentinel:'||deep.hostname!=='open'||!config)return;const target=portalLink(deep.searchParams.get('url'),config.server);if(win){void win.loadURL(target);win.show();win.focus();}}catch{}}
app.on('open-url',(event,url)=>{event.preventDefault();link(url);});
async function resumeCollection(){
 if(!config?.active||collector.child||collectionPaused)return;
 try{
  const mode=config.mode||'live';const identity=collectionKey(config.server,config.active.user,config.active.workspace,mode);const records=credentials().records;const key=records[identity];
  if(key)await collector.start({identity,directory:records[identity+':directory']||join(app.getPath('userData'),'collections',identity),server:config.server,credential:key,mode});
 }catch{console.error('Local collector will retry after sign-in.');}
}
async function openConnection(){
 if(opening)return opening;
 opening=(async()=>{
  const inGuest=guestURL&&win?.webContents.getURL().startsWith(guestURL+'/');
  if(!config){if(!inGuest)await open();return {online:false,message:'Sentinel servers are unavailable. You can continue using guest mode.'};}
  connectionMessage='Connecting to Sentinel…';
  connectionPhase='connecting';
  connectionTitle='Connecting to server';
  try{
   const response=await net.fetch(config.server+'/api/portal',{redirect:'error',signal:AbortSignal.timeout(10000)});
   const metadata=await response.json();if(!response.ok||metadata.enabled!==true)throw new Error('Server unavailable');
   const next=connectedConfig(config,savedConfig(),metadata);
   if(next.mode!==config.mode){if(!collector.options?.guest)await collector.stop();collectionPaused=!!next.paused;}
   config=next;
   saveConfig(config);
   await resumeCollection();
   if(!quitting)await open(config.server);
   return {online:true};
  }catch{
   await resumeCollection();
   connectionMessage='Sentinel servers are unavailable. You can use your own network in guest mode.';
   connectionPhase='offline';
   if(!quitting&&!inGuest)await open();
   return {online:false,message:connectionMessage};
  }
 })();
 try{return await opening;}finally{opening=undefined;}
}
async function startGuest(options={}){
 if(guestStarting)return guestStarting;
 guestFailure='';
 guestStarting=(async()=>{
  if(connecting)await connecting.catch(()=>{});
  if(guestURL&&win?.webContents.getURL().startsWith(guestURL+'/'))await localTransition();
  const mode=options.mode||appMode;
  if(!['live','demo'].includes(mode))throw new Error('Invalid local collection mode.');
  await collector.start({identity:'guest-'+mode,directory:join(app.getPath('userData'),'guest',mode),mode,guest:true,viewOnly:!!options.viewOnly,paused:!!options.paused});
  guestURL=collector.guestURL;
  writeFileSync(guestStatePath(),JSON.stringify({enabled:true,mode,paused:!!options.paused}));
  await open(guestURL);return {running:true};
 })();
 try{return await guestStarting;}catch(error){
  guestFailure=error.message;
  if(!quitting&&win?.webContents.getURL().startsWith('sentinel-setup:')&&connectionPhase==='connecting'){
   connectionPhase='offline';connectionTitle='Your network, on this computer';connectionMessage='Your local workspace could not open. You can try again below.';await open();
  }
  throw error;
 }finally{guestStarting=undefined;updateMenu();}
}
if(!app.requestSingleInstanceLock()){app.quit();}else{
 app.on('second-instance',(_event,args)=>{for(const value of args)if(value.startsWith('sentinel://'))link(value);win?.show();win?.focus();});
 app.whenReady().then(async()=>{
  const resources=app.isPackaged?join(process.resourcesPath,'collector'):join(__dirname,'resources');collector=new Collector(resources);
  try{
   const deployment=(!app.isPackaged&&process.env.SENTINEL_TEST_DEPLOYMENT)||join(resources,'deployment.json');
   const managed=JSON.parse(readFileSync(deployment,'utf8'));
   config=startupConfig(managed,savedConfig(),appMode);collectionPaused=!!config.paused;
  }catch{config=undefined;connectionPhase='offline';connectionMessage='This installation is missing its administrator configuration. Contact your administrator for the correct Sentinel installer.';}
  session.fromPartition(clientPartition()).protocol.handle('sentinel-setup',setupResponse);
  ipcMain.handle('sentinel:connection-state',event=>{trusted(event,true);return {message:connectionMessage,title:connectionTitle,phase:connectionPhase,canRetry:!!config,guestError:guestFailure};});
  ipcMain.handle('sentinel:session-changed',async event=>{trusted(event);await refreshSession();});
  ipcMain.handle('sentinel:retry',event=>{trusted(event,true);setTimeout(()=>void openConnection(),0);return {ok:true};});
  ipcMain.handle('sentinel:guest',async event=>{
   trusted(event,true);
   try{await startGuest();return {ok:true};}catch(error){return {ok:false,error:error.message};}
  });
  ipcMain.handle('sentinel:sign-in',async event=>{trusted(event);return openConnection();});
  ipcMain.handle('sentinel:server-status',async event=>{trusted(event,true);return serverStatus();});
  ipcMain.handle('sentinel:copy-invitation',(event,value)=>{trusted(event);if(!config)throw new Error('Server connection unavailable.');clipboard.writeText(invitationClipboardText(value,config.server));return {ok:true};});
  ipcMain.handle('sentinel:window', (event,action)=>{
   trusted(event,true);
   if(action==='minimize')win.minimize();else if(action==='maximize'){if(win.isMaximized())win.unmaximize();else win.maximize();}else if(action==='close')win.close();else throw new Error('Unknown window action.');
  });
  ipcMain.handle('sentinel:connect',async event=>{trusted(event);return connect();});
  ipcMain.handle('sentinel:status',event=>{trusted(event);return collector.status();});
  ipcMain.handle('sentinel:stop',async event=>{trusted(event);await stopCollection();return collector.status();});
  updateMenu();
  if(app.isPackaged)app.setAsDefaultProtocolClient('sentinel');
  let guestState;try{guestState=JSON.parse(readFileSync(guestStatePath(),'utf8'));}catch{}
  if(guestState?.enabled&&guestState.mode===appMode){try{await startGuest({mode:appMode,viewOnly:!!guestState.paused,paused:!!guestState.paused});}catch{connectionPhase='offline';connectionTitle='Your network, on this computer';connectionMessage='Your local workspace could not open. You can try again below.';await open();}}else{await open();await openConnection();}
  for(const value of process.argv)if(value.startsWith('sentinel://'))link(value);
 }).catch(error=>{report('Sentinel could not start',error.message);app.quit();});
 app.on('window-all-closed',()=>app.quit());
 app.on('before-quit',event=>{if(quitting)return;event.preventDefault();quitting=true;void Promise.resolve(collector?.stop()).finally(()=>app.quit());});
}
module.exports={getWindow:()=>win};
