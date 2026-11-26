const {test}=require('node:test');const assert=require('node:assert/strict');
const {serverOrigin,collectionKey,portalLink}=require('../lib/config.cjs');
const {launchMode,startupConfig,requireServerMode}=require('../lib/config.cjs');

test('normal startup ignores demo deployment defaults and stale demo sessions',()=>{
 const server='https://server.example.test';
 const saved={server,mode:'demo',active:{user:'demo-user',workspace:'demo-workspace'},paused:true};
 assert.equal(launchMode(['Sentinel.exe']),'live');
 assert.equal(launchMode(['Sentinel.exe','--demo']),'demo');
 assert.deepEqual(startupConfig({server,mode:'demo'},saved,'live'),{server,mode:'live'});
 assert.equal(startupConfig({server},saved,'demo').active,saved.active);
 const live={...saved,mode:'live'};assert.equal(startupConfig({server},live,'live').active,live.active);
});

test('server metadata cannot silently switch the app into simulated capture',()=>{
 assert.throws(()=>requireServerMode({collectionMode:'demo'},'live'),/server is running a demo/);
 assert.throws(()=>requireServerMode({demoAccounts:true},'live'),/server is running a demo/);
 assert.throws(()=>requireServerMode({collectionMode:'live'},'demo'),/demo server is not running/);
 assert.doesNotThrow(()=>requireServerMode({collectionMode:'live'},'live'));
 assert.doesNotThrow(()=>requireServerMode({collectionMode:'demo'},'demo'));
});
test('accepts a configurable HTTPS API origin without binding to LAN or production hostname',()=>{
 assert.equal(serverOrigin('https://192.168.1.20:8443/'),'https://192.168.1.20:8443');
 assert.equal(serverOrigin('https://sentinel.example.com'),'https://sentinel.example.com');
 for(const value of ['http://192.168.1.20','https://user:secret@example.com','https://example.com/path','https://example.com/?token=x','file:///a','javascript:alert(1)'])assert.throws(()=>serverOrigin(value));
});
test('local histories are isolated by server, account, workspace and collection mode',()=>{
 const key=collectionKey('https://example.com','u','w','live');assert.match(key,/^[a-f0-9]{64}$/);
 for(const args of [['https://other.example.com','u','w','live'],['https://example.com','other','w','live'],['https://example.com','u','other','live'],['https://example.com','u','w','demo']])assert.notEqual(collectionKey(...args),key);
 assert.equal(collectionKey('https://example.com/','u','w','live'),key);
});
test('deep links stay on the configured server and are restricted to invitations and password reset',()=>{
 assert.equal(portalLink('https://server.test/?invite=secret','https://server.test'),'https://server.test/?invite=secret');
 assert.equal(portalLink('https://server.test/#reset=secret','https://server.test'),'https://server.test/#reset=secret');
 assert.equal(portalLink('https://server.test/?launch=desktop','https://server.test'),'https://server.test/?launch=desktop');
 for(const value of ['https://attacker.test/?invite=a','https://server.test/','https://server.test/other?invite=x','https://user:password@server.test/?invite=a'])assert.throws(()=>portalLink(value,'https://server.test'));
});
