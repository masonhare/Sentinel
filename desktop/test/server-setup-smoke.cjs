const {app,BrowserWindow}=require('electron');
const {join}=require('node:path');const {writeFileSync}=require('node:fs');
if(!process.env.SENTINEL_SETUP_TEST_URL||!process.env.SENTINEL_TEST_DIR)throw new Error('Isolated setup test required.');
app.setPath('userData',join(process.env.SENTINEL_TEST_DIR,'browser'));
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function until(fn){for(let i=0;i<160;i++){if(await fn())return;await pause(100);}throw new Error('Setup UI timed out.');}
const timer=setTimeout(()=>app.exit(1),50000);
app.whenReady().then(async()=>{try{
 const win=new BrowserWindow({width:1050,height:1000,webPreferences:{sandbox:true,contextIsolation:true,nodeIntegration:false}});
 win.webContents.setWindowOpenHandler(()=>({action:'deny'}));await win.loadURL(process.env.SENTINEL_SETUP_TEST_URL);
 await until(()=>win.webContents.executeJavaScript(`document.querySelector('#notice').textContent.includes('Email: needed')`));
 await pause(700);
 writeFileSync(join(process.env.SENTINEL_TEST_DIR,'email-setup.png'),(await win.webContents.capturePage()).toPNG());
 async function submit(id,values){await win.webContents.executeJavaScript(`(()=>{const form=document.querySelector('#${id}');for(const [key,value]of Object.entries(${JSON.stringify(values)})){const input=form.elements[key];if(input.type==='checkbox')input.checked=value;else input.value=value;}form.requestSubmit();})()`);}
 await submit('email',{address:'operator@gmail.com',password:'abcdefghijklmnop'});
 await until(()=>win.webContents.executeJavaScript(`!document.querySelector('[data-panel="1"]').hidden`));
 await win.webContents.executeJavaScript(`document.querySelector('[data-step="0"]').click()`);
 if(!await win.webContents.executeJavaScript(`!document.querySelector('#email-saved').hidden&&document.querySelector('#email').hidden&&document.querySelector('#email-saved-detail').textContent.includes('operator@gmail.com')&&document.querySelector('[data-next="1"]').textContent.includes('Keep saved sender')`))throw new Error('Saved sender UI did not explain the existing credentials.');
 await win.webContents.executeJavaScript(`document.querySelector('#edit-sender').click()`);
 if(!await win.webContents.executeJavaScript(`document.querySelector('#email').elements.address.value==='operator@gmail.com'&&document.querySelector('#email').elements.password.value===''`))throw new Error('Saved sender editing did not prefill only the public email address.');
 await win.webContents.executeJavaScript(`document.querySelector('[data-next="1"]').click()`);
 if(await win.webContents.executeJavaScript(`!!document.querySelector('#ai input[name=endpoint],#ai input[name=model]')`))throw new Error('AI setup still asks for technical provider fields.');
 await pause(400);writeFileSync(join(process.env.SENTINEL_TEST_DIR,'ai-setup.png'),(await win.webContents.capturePage()).toPNG());
 await submit('ai',{apiKey:'fake-provider-key'});
 await until(()=>win.webContents.executeJavaScript(`!document.querySelector('[data-panel="2"]').hidden`));
 await submit('https',{hostname:'test.duckdns.org',token:'a'.repeat(32),acceptTerms:true});
 await until(()=>win.webContents.executeJavaScript(`!document.querySelector('#finish').disabled`));
 if(await win.webContents.executeJavaScript(`!!location.hash||[...document.querySelectorAll('input[type=password]')].some(input=>input.value)`))throw new Error('Setup kept credentials in its visible fields.');
 await pause(400);
 writeFileSync(join(process.env.SENTINEL_TEST_DIR,'review-setup.png'),(await win.webContents.capturePage()).toPNG());
 await win.webContents.executeJavaScript(`document.querySelector('#finish').click()`);
 await until(()=>win.webContents.executeJavaScript(`document.querySelector('h1').textContent==='Starting your server'`));
 console.log('PASS: server-only setup UI completed email, AI, HTTPS and review using fake credentials; secrets cleared.');
 clearTimeout(timer);app.quit();
 }catch(error){console.error('FAIL:',error.message);clearTimeout(timer);app.exit(1);}});
