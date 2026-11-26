const {app}=require('electron');const {join}=require('node:path');const {mkdirSync,writeFileSync,unlinkSync,readFileSync}=require('node:fs');const capture=require('./capture.cjs');
const directory=process.env.SENTINEL_TEST_DIR;if(!directory)throw new Error('Isolated profile required.');mkdirSync(directory,{recursive:true});app.setPath('userData',directory);const deployment=join(directory,'deployment.json');writeFileSync(deployment,JSON.stringify({server:'https://127.0.0.1:1',mode:'demo'}));process.env.SENTINEL_TEST_DEPLOYMENT=deployment;
const guestDirectory=join(directory,'guest','demo');mkdirSync(guestDirectory,{recursive:true});const marker=join(guestDirectory,'collector.db.collector.lock');writeFileSync(marker,'invalid marker');
process.argv.push('--demo');
const client=require('../main.cjs'),pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));async function until(fn){for(let i=0;i<240;i++){if(await fn())return;await pause(150);}throw new Error('Guest failure check timed out.');}
const watchdog=setTimeout(()=>app.exit(1),60000);app.on('before-quit',()=>clearTimeout(watchdog));
app.whenReady().then(async()=>{try{
 await until(()=>client.getWindow()?.webContents.executeJavaScript(`!!document.querySelector('#guest')&&!document.querySelector('#offline').hidden`));const win=client.getWindow();
 await win.webContents.executeJavaScript(`document.querySelector('#guest').click()`);
 await until(()=>win.webContents.executeJavaScript(`!document.querySelector('#guest').disabled&&!document.querySelector('#guest-error').hidden`));
 if(!await win.webContents.executeJavaScript(`document.querySelector('#guest').textContent==='Continue as guest'&&document.querySelector('#guest-error').textContent.includes('marker is invalid')`))throw new Error('Startup did not recover its action after failure.');
 if(readFileSync(marker,'utf8')!=='invalid marker')throw new Error('An unverifiable marker was modified.');
 writeFileSync(join(directory,'guest-error.png'),(await capture(win)).toPNG());
 unlinkSync(marker);writeFileSync(marker,String(process.pid)); // Our Electron test PID simulates Windows PID reuse.
 await win.webContents.executeJavaScript(`document.querySelector('#guest').click()`);
 await until(()=>win.webContents.getURL().startsWith('http://127.0.0.1:'));
 await until(()=>win.webContents.executeJavaScript(`!!document.querySelector('[aria-label="Guest workspace"]')`));
 if(client.getWindow()!==win)throw new Error('Guest retry replaced the app window.');
 console.log('PASS: guest startup failure restores its button, preserves unknown locks and recovers a PID reused by another process.');app.quit();
 }catch(error){console.error('FAIL:',error.message);app.quit();}});
