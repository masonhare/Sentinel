const {app}=require('electron');const {join}=require('node:path');const {mkdirSync,writeFileSync}=require('node:fs');
const directory=process.env.SENTINEL_TEST_DIR,server=process.env.SENTINEL_TEST_SERVER;if(!directory||!server)throw new Error('Isolated startup test required.');
mkdirSync(directory,{recursive:true});app.setPath('userData',directory);const deployment=join(directory,'deployment.json');writeFileSync(deployment,JSON.stringify({server,mode:'demo'}));process.env.SENTINEL_TEST_DEPLOYMENT=deployment;
process.argv.push('--demo');
const client=require('../main.cjs');const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn){for(let i=0;i<240;i++){const value=await fn();if(value)return value;await pause(200);}throw new Error('Startup recovery timed out.');}
const timer=setTimeout(()=>app.exit(1),65000);app.on('before-quit',()=>clearTimeout(timer));
app.whenReady().then(async()=>{try{
 let win=await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith('sentinel-setup:')?w:undefined;});
 await until(()=>client.getWindow()?.webContents.executeJavaScript(`document.querySelector('#status')?.textContent.includes('servers are unavailable')`));
 win=client.getWindow();if(win.isMenuBarVisible())throw new Error('Startup menu remains visible.');
 if(!await win.webContents.executeJavaScript(`!!document.querySelector('#window-close')&&getComputedStyle(document.querySelector('.window-drag')).webkitAppRegion==='drag'`))throw new Error('Startup window controls are missing.');
 await win.webContents.executeJavaScript(`document.querySelector('#window-maximize').click()`);await until(()=>win.isMaximized());
 await win.webContents.executeJavaScript(`document.querySelector('#window-maximize').click()`);await until(()=>!win.isMaximized());
 await pause(600);writeFileSync(join(directory,'startup-offline.png'),(await win.webContents.capturePage()).toPNG());
 writeFileSync(join(directory,'server-ready'),'ready');
 await until(()=>win.webContents.executeJavaScript(`document.querySelector('#status').textContent.includes('servers are now available')&&document.querySelector('#retry').textContent==='Sign in'`));
 if(!win.webContents.getURL().startsWith('sentinel-setup:'))throw new Error('Availability navigated without user action.');
 writeFileSync(join(directory,'startup-online.png'),(await win.webContents.capturePage()).toPNG());
 await win.webContents.executeJavaScript(`document.querySelector('#retry').click()`);
 await until(()=>{const w=client.getWindow();return w&&!w.webContents.isLoading()&&w.webContents.getURL().startsWith(server)?w:undefined;});
 if(client.getWindow()!==win||win.isDestroyed())throw new Error('Sign-in replaced the native window.');
 console.log('PASS: startup detects server recovery, offers Sign in, hides native bars, and retains functional window controls.');app.quit();
 }catch(error){console.error('FAIL:',error.message);app.quit();}});
