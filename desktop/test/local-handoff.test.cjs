const {test}=require('node:test');const assert=require('node:assert/strict');
const {isLocalServer}=require('../lib/local-handoff.cjs');
test('filesystem handoff is restricted to servers on this computer',async()=>{
 const interfaces={Ethernet:[{address:'192.168.4.35'}]};
 const resolve=async()=>[{address:'192.168.4.35'}];
 assert.equal(await isLocalServer('https://server.test',resolve,interfaces),true);
 assert.equal(await isLocalServer('http://127.0.0.1:8083',resolve,{}),true);
 assert.equal(await isLocalServer('https://192.168.4.99',resolve,interfaces),false);
 assert.equal(await isLocalServer('https://server.test',async()=>[{address:'192.168.4.35'},{address:'203.0.113.1'}],interfaces),false);
});
