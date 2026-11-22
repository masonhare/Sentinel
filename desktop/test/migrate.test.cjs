const {test}=require('node:test');const assert=require('node:assert/strict');
const {mkdtempSync,writeFileSync,readFileSync,mkdirSync,rmSync}=require('node:fs');
const {tmpdir}=require('node:os');const {join,resolve}=require('node:path');
const {legacyCredential,importCollection}=require('../lib/migrate.cjs');
test('imports stopped source SQLite files without overwriting or deleting history',t=>{
 const root=mkdtempSync(join(tmpdir(),'sentinel-import-test-'));
 t.after(()=>{assert.ok(resolve(root).startsWith(resolve(tmpdir())+require('node:path').sep));rmSync(root,{recursive:true,force:true});});
 const source=join(root,'old');mkdirSync(source);const credential='test-collector-key-for-migration';writeFileSync(join(source,'collector-key.txt'),credential);
 for(const suffix of ['','-wal','-shm','-journal'])writeFileSync(join(source,'collector.db'+suffix),'test-data'+suffix);
 const destination=join(root,'collections','account');assert.equal(legacyCredential(source),credential);importCollection(source,destination);
 for(const suffix of ['','-wal','-shm','-journal'])assert.equal(readFileSync(join(destination,'collector.db'+suffix),'utf8'),'test-data'+suffix);
 assert.equal(readFileSync(join(source,'collector.db'),'utf8'),'test-data');
 assert.throws(()=>importCollection(source,destination),/already has local data/);
 writeFileSync(join(source,'collector.db.collector.lock'),String(process.pid));assert.throws(()=>legacyCredential(source),/Stop the old/);
});
