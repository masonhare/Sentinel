const {app}=require('electron');
const {mkdirSync,writeFileSync,readFileSync}=require('node:fs');const {join}=require('node:path');
const directory=process.env.SENTINEL_TEST_DIR,server=process.env.SENTINEL_TEST_SERVER;
if(!directory||!server)throw new Error('Isolated default-startup profile required.');
if(process.env.SENTINEL_TEST_LAN_ADDRESS)app.commandLine.appendSwitch('host-resolver-rules',`MAP ${new URL(server).hostname} ${process.env.SENTINEL_TEST_LAN_ADDRESS}`);
mkdirSync(directory,{recursive:true});app.setPath('userData',directory);
const deployment=join(directory,'deployment.json');writeFileSync(deployment,JSON.stringify({server,mode:'demo'}));process.env.SENTINEL_TEST_DEPLOYMENT=deployment;
writeFileSync(join(directory,'connection.json'),JSON.stringify({server,mode:'demo',active:{user:'old-demo-user',workspace:'old-demo-workspace'}}));
const stale=JSON.stringify({enabled:true,mode:'demo',paused:false});writeFileSync(join(directory,'guest-state.json'),stale);
const {Collector}=require('../lib/collector.cjs');let started=false;
Collector.prototype.start=async()=>{started=true;throw new Error('Unexpected automatic capture');};
const client=require('../main.cjs');
const timer=setTimeout(()=>{console.error('FAIL: Default startup timed out.');app.exit(1);},40000);app.on('before-quit',()=>clearTimeout(timer));
app.whenReady().then(async()=>{try{
 let matched=false;
 for(let i=0;i<150;i++){
  const w=client.getWindow();if(w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('sentinel-setup:')){
   matched=await w.webContents.executeJavaScript(`document.querySelector('#status')?.textContent.includes('server is running a demo')`);if(matched)break;
  }
  await new Promise(resolve=>setTimeout(resolve,200));
 }
 if(!matched||started)throw new Error('Normal launch entered a demo or restored its collector.');
 if(readFileSync(join(directory,'guest-state.json'),'utf8')!==stale)throw new Error('Old demo state was deleted or overwritten.');
 const status=await client.getWindow().webContents.executeJavaScript('window.sentinelDesktop.serverStatus()');if(status.online)throw new Error('Demo server advertised as available for regular sign-in.');
 console.log('PASS: regular launch ignores demo deployment and saved demo state, rejects demo server, and preserves history.');app.quit();
 }catch(error){console.error('FAIL:',error.message);app.exit(1);}});
