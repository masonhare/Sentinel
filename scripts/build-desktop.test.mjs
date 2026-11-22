import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,writeFileSync,rmSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {dependenciesReady,recordDependencies,parseBuildOptions,validateRelease} from './build-desktop.mjs';
test('dependency reuse invalidates changed manifests, lockfiles, installs, runtime and missing tools',()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-build-'));
 try{
  mkdirSync(join(dir,'node_modules'));
  writeFileSync(join(dir,'package.json'),'{}');writeFileSync(join(dir,'package-lock.json'),'{}');writeFileSync(join(dir,'node_modules/.package-lock.json'),'{}');writeFileSync(join(dir,'node_modules/tool'),'ready');
  const probes=['node_modules/tool'];assert.equal(dependenciesReady(dir,probes,'runtime-a'),false);
  recordDependencies(dir,'runtime-a');assert.equal(dependenciesReady(dir,probes,'runtime-a'),true);
  assert.equal(dependenciesReady(dir,probes,'runtime-b'),false);
  writeFileSync(join(dir,'package-lock.json'),'{"lockfileVersion":3}');assert.equal(dependenciesReady(dir,probes,'runtime-a'),false);
  recordDependencies(dir,'runtime-a');writeFileSync(join(dir,'package.json'),'{"changed":true}');assert.equal(dependenciesReady(dir,probes,'runtime-a'),false);
  recordDependencies(dir,'runtime-a');writeFileSync(join(dir,'node_modules/.package-lock.json'),'{"partial":true}');assert.equal(dependenciesReady(dir,probes,'runtime-a'),false);
  recordDependencies(dir,'runtime-a');rmSync(join(dir,'node_modules/tool'));assert.equal(dependenciesReady(dir,probes,'runtime-a'),false);
 }finally{rmSync(dir,{recursive:true,force:true});}
});
test('build supports clean dependency setup and rejects removed shortcuts',()=>{
 assert.equal(parseBuildOptions([]).reinstall,false);assert.equal(parseBuildOptions(['--reinstall']).reinstall,true);
 assert.throws(()=>parseBuildOptions(['--installer-only']));
 assert.throws(()=>parseBuildOptions(['--fast']));assert.throws(()=>parseBuildOptions(['--skip-checks']));
});

test('release metadata matches the packaged version and rejects a mismatched tag',()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-release-'));
 try{
  mkdirSync(join(dir,'desktop'));mkdirSync(join(dir,'cmd/sentinel-portal'),{recursive:true});
  writeFileSync(join(dir,'desktop/package.json'),JSON.stringify({version:'0.1.0'}));
  const notes={version:'0.1.0',tag:'0.1.0',groups:[{title:'Features',items:['A release change.']}]};
  writeFileSync(join(dir,'cmd/sentinel-portal/release.json'),JSON.stringify(notes));validateRelease(dir);
  writeFileSync(join(dir,'cmd/sentinel-portal/release.json'),JSON.stringify({...notes,tag:'working-branch'}));assert.throws(()=>validateRelease(dir),/same release number/);
 }finally{rmSync(dir,{recursive:true,force:true});}
});
