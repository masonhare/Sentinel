import {fileURLToPath} from 'node:url';
// One-time, stopped-service migration. Never imports, merges or replaces databases.
import {existsSync,readFileSync,writeFileSync,mkdirSync,renameSync,lstatSync,readdirSync,realpathSync,unlinkSync} from 'node:fs';
import {resolve,join,dirname,sep,relative,isAbsolute} from 'node:path';
export function migrateRuntime(root, probe=pid=>process.kill(pid,0)) {
 root=realpathSync(root);const base=join(root,'.sentinel');
 const safe=p=>{const target=resolve(root,p);if(!target.startsWith(root+sep))throw new Error('Migration path escapes project');let at=target;while(at!==root){if(existsSync(at)&&lstatSync(at).isSymbolicLink())throw new Error('Migration refuses linked paths');at=dirname(at);}return target;};
 const marker=safe('.sentinel/shared/config/layout-version.json');if(existsSync(marker))return [];
 const locks=['.sentinel-portal/portal.lock','.sentinel/collector.db.collector.lock','.sentinel/collector-live.db.collector.lock','.sentinel/collector-demo.db.collector.lock','.sentinel/demo/portal/portal.lock','.sentinel/demo/collector.db.collector.lock','.sentinel/live/portal/portal.lock','.sentinel/live/collector.db.collector.lock'];
 for(const name of locks){const path=safe(name);if(!existsSync(path))continue;const value=readFileSync(path,'utf8').trim();if(!/^[1-9]\d*$/.test(value))throw new Error('Stop Sentinel and inspect its invalid service lock before reorganizing files.');try{probe(Number(value));throw new Error('Stop Sentinel before reorganizing its runtime files.');}catch(e){if(e.code!=='ESRCH')throw e;}}
 const moves=[];const add=(a,b)=>{if(existsSync(safe(a)))moves.push([safe(a),safe(b)]);};
 const family=(a,b)=>{for(const suffix of ['','-wal','-shm','-journal','.collector.lock'])add(a+suffix,b+suffix);};
 add('.sentinel-portal','.sentinel/live/portal');
 const configOld=safe('.sentinel/desktop-launch.json');
 const config=existsSync(configOld)?JSON.parse(readFileSync(configOld,'utf8').replace(/^\uFEFF/,'')):{};
 const oldDatabases=['.sentinel/collector-live.db','.sentinel/collector.db'];
 const oldKeys=['.sentinel/desktop-live-key.txt','.sentinel/desktop-key.txt'];
 const selected=(key,choices)=>choices.find(x=>config[key]&&resolve(root,config[key])===safe(x))||choices.find(x=>existsSync(safe(x)));
 const database=selected('database',oldDatabases), credential=selected('credentialFile',oldKeys);
 if(database)family(database,'.sentinel/live/collector.db');if(credential)add(credential,'.sentinel/live/collector-key.txt');
 for(const item of oldDatabases)if(item!==database)family(item,'.sentinel/shared/archive/legacy/'+item.split('/').at(-1));
 for(const item of oldKeys)if(item!==credential)add(item,'.sentinel/shared/archive/legacy/'+item.split('/').at(-1));
 family('.sentinel/collector-demo.db','.sentinel/shared/archive/legacy/collector-demo.db');
 for(const name of ['clinic-collector-key.txt'])add('.sentinel/'+name,'.sentinel/shared/archive/legacy/'+name);
 for(const [a,b] of [['email','shared/email'],['public-tls','shared/https/certificates'],['lan-auto-tls','shared/https/local'],['tools','shared/tools'],['captures','live/captures'],['legacy-demo','demo/legacy'],['checks','shared/checks'],['archive','shared/archive'],['desktop-launch.json','shared/config/desktop-launch.json'],['public-https.json','shared/config/public-https.json'],['duckdns-token.txt','shared/https/duckdns-token.txt']])add('.sentinel/'+a,'.sentinel/'+b);
 for(const name of ['sentinel-portal','sentinel-collector','sentinel-domain-cert'])for(const ext of ['','.exe'])add('.sentinel/'+name+ext,'.sentinel/shared/bin/'+name+ext);
 if(existsSync(safe('.sentinel/logs')))for(const name of readdirSync(safe('.sentinel/logs'))){const mode=name.startsWith('desktop-live-')?'live':name.startsWith('desktop-demo-')||name.startsWith('demo-launch-')?'demo':'shared';add('.sentinel/logs/'+name,'.sentinel/'+mode+'/logs/'+name);}
 family('sentinel.db','.sentinel/shared/archive/legacy/sentinel.db');family('baseline-demo.db','.sentinel/shared/archive/legacy/baseline-demo.db');
 for(const name of ['sentinel-test.pcap','sentinel-test-2.pcap'])add(name,'.sentinel/demo/captures/'+name);
 const tree=path=>{if(lstatSync(path).isSymbolicLink())throw new Error('Migration refuses linked descendants');if(lstatSync(path).isDirectory())for(const name of readdirSync(path))tree(join(path,name));};
 for(const [a,b] of moves){tree(a);if(existsSync(b))throw new Error('Both old and new runtime paths exist; nothing was moved: '+relative(root,b));}
 moves.sort(([a],[b])=>a===safe('.sentinel/archive')||a===safe('.sentinel/checks')?-1:b===safe('.sentinel/archive')||b===safe('.sentinel/checks')?1:0);
 for(const [a,b] of moves){safe(a);safe(b);mkdirSync(dirname(b),{recursive:true});renameSync(a,b);}
 const configPath=safe('.sentinel/shared/config/desktop-launch.json');
 if(existsSync(configPath)){const value=JSON.parse(readFileSync(configPath,'utf8').replace(/^\uFEFF/,''));const aliases={dataDir:['.sentinel-portal','.sentinel/live/portal'],database:[...oldDatabases,'.sentinel/live/collector.db'],credentialFile:[...oldKeys,'.sentinel/live/collector-key.txt'],binDir:['.sentinel','.sentinel/shared/bin']};for(const [key,paths] of Object.entries(aliases))if(paths.slice(0,-1).some(p=>value[key]&&resolve(root,value[key])===safe(p)))value[key]=paths.at(-1);for(const field of ['tlsCert','tlsKey'])if(value[field])for(const [a,b]of [['.sentinel/public-tls','.sentinel/shared/https/certificates'],['.sentinel/lan-auto-tls','.sentinel/shared/https/local']]){const old=safe(a);const full=resolve(root,value[field]);if(full.startsWith(old+sep))value[field]=relative(root,join(safe(b),relative(old,full))).split(sep).join('/');}writeFileSync(configPath,JSON.stringify(value,null,2)+'\n');}
 const https=safe('.sentinel/shared/config/public-https.json');if(existsSync(https)){const value=JSON.parse(readFileSync(https,'utf8').replace(/^\uFEFF/,''));if(value.tokenFile && !isAbsolute(value.tokenFile)){const token=resolve(root,'.sentinel',value.tokenFile);const relocated=moves.find(([from])=>from===token);value.tokenFile=relative(dirname(https),relocated?relocated[1]:token).split(sep).join('/');}writeFileSync(https,JSON.stringify(value,null,2)+'\n');}
 const removed=[];for(const name of ['.sentinel/live/portal/registration-key.txt','.sentinel/demo/portal/registration-key.txt','.sentinel/network-settings.json']){const p=safe(name);if(existsSync(p)){unlinkSync(p);removed.push(name);}}
 // The previous logs container is now empty; remove only that exact empty directory.
 const oldLogs=safe('.sentinel/logs');if(existsSync(oldLogs)&&readdirSync(oldLogs).length===0){/* retained until explicit cleanup */}
 mkdirSync(dirname(marker),{recursive:true});writeFileSync(marker,JSON.stringify({version:2,migrated:new Date().toISOString(),moved:moves.map(([a,b])=>({from:relative(root,a),to:relative(root,b)})),removed},null,2)+'\n');
 writeRuntimeGuides(root);return moves.map(([a,b])=>[relative(root,a),relative(root,b)]);
}
export function writeRuntimeGuides(root){
 const put=(path,text)=>{const target=join(root,'.sentinel',path);mkdirSync(dirname(target),{recursive:true});writeFileSync(target,text);};
 put('README.md',`# Sentinel local files

- [**live/**](live/README.md): real network collection, accounts and workspace data.
- [**demo/**](demo/README.md): separate clinic demo, accounts and workspace data.
  [Demo account passwords](demo/portal/demo-accounts.json)
- [**shared/**](shared/README.md): launcher configuration, automated email sender, HTTPS certificates and tools used by both modes.
- **shared/checks/**: disposable verification results and previews.
- **shared/archive/**: retained captures and explicit demo-reset archives; not loaded by startup.

Open the README inside each folder for exact file locations. Keep this whole directory private. Never delete SQLite -wal or -shm files independently of their database.
`);
 for(const mode of ['live','demo'])put(mode+'/README.md',`# ${mode==='live'?'Real network':'Clinic demo'} files

- **collector.db**: collected observations, learned profiles, findings and discovery settings.
- **collector-key.txt**: private collector pairing credential.
- **portal/portal.db**: sign-in accounts, workspace access, invitations, shared comments and email preferences.
- **portal/<workspace-id>.db**: synchronized network data for each workspace; IDs are mapped to workspace names in portal.db.
- **portal/email-encryption.key**: private encryption key for saved workspace email state.
${mode==='demo'?'- **portal/demo-accounts.json**: generated John Manager and Bob IT sign-in passwords.\n':''}- **captures/**: mode-specific capture files, when used.
- **logs/**: recent launches; old marked runs are pruned automatically.

${mode==='live'?'Start with .\\start.cmd':'Start with .\\start.cmd --demo-seed'}. Accounts and collected data survive restarts. This mode never uses the other mode's databases.
`);
 put('shared/README.md',`# Shared service files

- **config/desktop-launch.json**: launcher options and optional path overrides.
- **config/public-https.json**: registered hostname and private token-file location.
- **https/duckdns-token.txt**: private DuckDNS token.
- **https/certificates/**: browser-trusted certificate, ACME account and private keys.
- **https/local/**: fallback local CA and server certificates.
- **email/sender.json**, **email/sender.key**: encrypted Sentinel automated sender and encryption key. Shared sender only; recipients stay separate per workspace.
- **checks/**: verification results and previews.
- **archive/**: retained captures and intentional reset backups, never loaded by startup.
- **bin/**: rebuilt portal and collector programs.
- **tools/**: cached development tools.

Keep keys, tokens and sender files private.
`);
 put('shared/archive/README.md',`# Archived local data

Files retained during migration may appear in **legacy/**. These are not used by start.cmd or --demo-seed. Confirmed obsolete databases can be removed after checking active configuration and workspace membership. Explicit whole-demo resets create separate dated backups here. Keep a database with its -wal/-shm sidecars. Inspect an archive before deleting it if you may need its history.
`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) console.log(JSON.stringify(migrateRuntime(process.cwd())));
