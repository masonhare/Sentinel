import {test} from 'node:test';
import assert from 'node:assert/strict';
import {resolveLAN} from './desktop-lan.mjs';
const nic=address=>[{address,family:'IPv4',internal:false}];
test('DHCP changes replace saved hosts while retaining the chosen port',()=>{
 const p=resolveLAN({lanAddress:'192.168.4.30:8443'}, {'vEthernet (WSL)':nic('172.25.240.1'),'Wi-Fi':nic('192.168.4.25')});
 assert.equal(p.lanAddress,'192.168.4.25:8443');
 const moved=resolveLAN(p,{'Wi-Fi':nic('10.1.2.3')});assert.equal(moved.lanAddress,'10.1.2.3:8443');
});
test('initial setup detects LAN and the default-route adapter wins among physical adapters',()=>{
 assert.equal(resolveLAN({}, {'Wi-Fi':nic('192.168.1.2')}).lanAddress,'192.168.1.2:8443');
 assert.equal(resolveLAN({lanPort:9443},{Ethernet:nic('10.0.0.2'),'Wi-Fi':nic('192.168.1.2')},['192.168.1.2']).lanAddress,'192.168.1.2:9443');
});
test('LAN opt-out and lack of a private physical adapter retain local operation',()=>{
 assert.equal(resolveLAN({lanSharing:false,lanAddress:'192.168.1.2:8443'},{'Wi-Fi':nic('192.168.1.2')}).lanAddress,undefined);
 assert.equal(resolveLAN({},{'vEthernet (WSL)':nic('172.25.240.1')}).lanAddress,undefined);
 assert.equal(resolveLAN({}, {Ethernet:nic('203.0.113.2')}).lanAddress,undefined);
 assert.throws(()=>resolveLAN({lanPort:99999},{}),/LAN port/);
});
