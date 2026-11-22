const {existsSync,readFileSync,realpathSync,mkdirSync,mkdtempSync,copyFileSync,renameSync}=require('node:fs');
const {join,resolve,dirname}=require('node:path');
function legacyCredential(source){
 const folder=resolve(source);
 if(realpathSync(folder).toLowerCase()!==folder.toLowerCase())throw new Error('Import refuses linked collection folders.');
 const lock=join(folder,'collector.db.collector.lock');
 if(existsSync(lock)){
  const pid=Number(readFileSync(lock,'utf8').trim());
  if(!Number.isSafeInteger(pid)||pid<=0)throw new Error('Inspect the source collector lock before importing.');
  try{process.kill(pid,0);throw new Error('Stop the old combined Sentinel launcher before importing.');}catch(error){if(error.code!=='ESRCH')throw error;}
 }
 const credential=readFileSync(join(folder,'collector-key.txt'),'utf8').trim();
 if(!existsSync(join(folder,'collector.db'))||credential.length<20||credential.length>256)throw new Error('Choose the old .sentinel/live or .sentinel/demo folder containing collector.db and collector-key.txt.');
 return credential;
}
function importCollection(source,destination){
 legacyCredential(source);
 if(existsSync(destination))throw new Error('This desktop profile already has local data. Nothing was overwritten.');
 mkdirSync(dirname(destination),{recursive:true});
 const staging=mkdtempSync(join(dirname(destination),'.import-'));
 for(const suffix of ['','-wal','-shm','-journal']){
  const from=join(source,'collector.db'+suffix);
  if(existsSync(from))copyFileSync(from,join(staging,'collector.db'+suffix));
 }
 renameSync(staging,destination);
}
module.exports={legacyCredential,importCollection};
