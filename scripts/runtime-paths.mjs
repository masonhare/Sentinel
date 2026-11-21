import {mkdirSync,writeFileSync,readFileSync,readdirSync,lstatSync,realpathSync,rmSync} from 'node:fs';
import {resolve,join,sep} from 'node:path';

function generatedBase(root,category,prefix){
 const sentinel=resolve(root,'.sentinel');mkdirSync(sentinel,{recursive:true});
 if(realpathSync(sentinel).toLowerCase()!==sentinel.toLowerCase())throw new Error('Runtime directory must not be a link');
 const group=category==='logs'?(prefix.startsWith('desktop-live-')||prefix==='desktop-live'?'live':prefix.startsWith('desktop-demo')||prefix==='demo-launch'?'demo':'shared'):'shared';
 const base=join(sentinel,group,category);mkdirSync(base,{recursive:true});
 if(realpathSync(base).toLowerCase()!==base.toLowerCase())throw new Error('Generated-run directory must not be a link');
 return base;
}
function running(pid){try{process.kill(pid,0);return true;}catch(error){return error.code==='EPERM';}}

// Only marked generated runs are eligible. Account data and operator files never
// live in these two directories and are never considered for automatic pruning.
export function pruneRuns(root,category,prefix,keep=5,isRunning=running){
 if(!['logs','checks'].includes(category)||!/^[-a-z0-9]+$/.test(prefix)||!Number.isInteger(keep)||keep<1)throw new Error('Invalid generated-run category');
 const base=generatedBase(root,category,prefix);
 const runs=[];
 for(const name of readdirSync(base)){
  if(!name.startsWith(prefix+'-'))continue;
  const target=resolve(base,name);
  if(!target.startsWith(base+sep)||lstatSync(target).isSymbolicLink()||!lstatSync(target).isDirectory())continue;
  try{const data=JSON.parse(readFileSync(join(target,'generated-run.json'),'utf8'));if(data.kind==='sentinel-generated-run'&&data.category===category&&data.prefix===prefix&&Number.isInteger(data.pid)&&data.pid>0&&typeof data.created==='number')runs.push({...data,target});}catch{}
 }
 runs.sort((a,b)=>b.created-a.created);
 for(const run of runs.slice(keep))if(!isRunning(run.pid))rmSync(run.target,{recursive:true,force:true});
}

export function createRun(root,category,prefix){
 if(!['logs','checks'].includes(category)||!/^[-a-z0-9]+$/.test(prefix))throw new Error('Invalid generated-run category');
 const base=generatedBase(root,category,prefix);
 const created=Date.now(),dir=join(base,`${prefix}-${created}-${process.pid}`);
 mkdirSync(dir,{recursive:true});
 writeFileSync(join(dir,'generated-run.json'),JSON.stringify({kind:'sentinel-generated-run',category,prefix,pid:process.pid,created}));
 pruneRuns(root,category,prefix,category==='logs'?5:3);
 return dir;
}
