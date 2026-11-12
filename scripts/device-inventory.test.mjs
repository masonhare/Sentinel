import assert from 'node:assert/strict';
import { test } from 'node:test';
import { inventoryRows, deviceGroup, presenceLabel } from '../frontend/src/deviceInventory.ts';

const device = (deviceId, extra = {}) => ({id:deviceId,deviceId,ipAddress:deviceId,name:'shared-name',type:'Unknown device',status:'online',lastSeen:'2026-10-19T09:00:00Z',totalBytes:10,totalConnections:1,openChangeCount:2,...extra});

test('group uses an observed IPv6 hostname when the IPv4 name is only an IP fallback',()=>{
 const rows=inventoryRows([device('10.47.2.1',{name:'10.47.2.1',identityGroup:'endpoint'}),device('fe80::1234',{name:'gateway-advertised.local',nameSource:'multicast-dns',identityGroup:'endpoint'})],true);
 assert.equal(rows.length,1);
 assert.equal(rows[0].deviceId,'10.47.2.1');
 assert.equal(rows[0].name,'gateway-advertised.local');
 assert.equal(rows[0].nameSource,'multicast-dns');
});
test('groups endpoint address pairs without losing address history or model',()=>{
 const devices=[device('192.168.4.20',{identityGroup:'laptop'}),device('fe80::20',{identityGroup:'laptop',identification:{category:'Laptop',confidence:'local system',model:'Reported model'}}),device('192.168.4.27'),device('0.0.0.0')];
 const rows=inventoryRows(devices,true);
 assert.equal(rows.length,2);
 assert.equal(rows[0].deviceId,'192.168.4.20');
 assert.equal(rows[0].identification.model,'Reported model');
 assert.deepEqual(rows[0].relatedAddresses,['fe80::20']);
 assert.equal(rows[0].openChangeCount,4);
 assert.equal(inventoryRows(devices,false).length,3);
 assert.equal(devices[0].openChangeCount,2);
});
test('same names never merge separate devices',()=>{
 assert.equal(inventoryRows([device('192.168.4.1'),device('192.168.4.2')],true).length,2);
});

test('OS-owned adapters share one row while retaining MACs and raw addresses',()=>{
 const input=[device('10.42.7.8',{identityGroup:'local:host',currentLocalHost:true,macAddresses:['aa:10:20:30:40:50']}),device('fe80::1234',{identityGroup:'local:host',currentLocalHost:true,macAddresses:['02:99:88:77:66:55']})];
 const rows=inventoryRows(input,true);
 assert.equal(rows.length,1);
 assert.deepEqual(rows[0].macAddresses,['aa:10:20:30:40:50','02:99:88:77:66:55']);
 assert.deepEqual(rows[0].relatedAddresses,['fe80::1234']);
 assert.equal(inventoryRows(input,false).length,2);
});

test('local DHCP group uses current IPv4 and retains historical warnings',()=>{
 const rows=inventoryRows([
  device('192.168.4.20',{identityGroup:'local:mac',nameSource:'historical-local-host',identification:{category:'Laptop',confidence:'historical local system'}}),
  device('fe80::20',{identityGroup:'local:mac',currentLocalHost:true,nameSource:'local-host'}),
  device('192.168.4.35',{identityGroup:'local:mac',currentLocalHost:true,nameSource:'local-host',historicalMacAddresses:['old-mac'],identityWarnings:['Address history may include another device.'],identification:{category:'Laptop',confidence:'local system'}})
 ],true);
 assert.equal(rows.length,1);
 assert.equal(rows[0].deviceId,'192.168.4.35');
 assert.equal(rows[0].identification.confidence,'local system');
 assert.equal(rows[0].historicalMacAddresses[0],'old-mac');
 assert.equal(rows[0].identityWarnings.length,1);
});

test('category separates mobile devices and findings; grouped presence uses recent member',()=>{
 const phone=device('192.168.1.55',{type:'Android device',identification:{category:'Android device',group:'Mobile devices'},openChangeCount:5});
 assert.equal(deviceGroup(phone),'Mobile devices');
 assert.equal(deviceGroup(device('192.168.1.20',{type:'Laptop'})),'Computers');
 assert.equal(deviceGroup(device('192.168.1.99')),'Unknown');
 const rows=inventoryRows([device('192.168.1.55',{identityGroup:'phone',status:'inactive'}),device('fe80::55',{identityGroup:'phone',status:'online',statusReason:'Recent reply'})],true);
 assert.equal(rows[0].status,'online');assert.equal(rows[0].statusReason,'Recent reply');
 assert.equal(presenceLabel('unreachable'),'Not responding');
});
