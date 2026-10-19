import assert from 'node:assert/strict';
import { test } from 'node:test';
import { inventoryRows } from '../frontend/src/deviceInventory.ts';

const device = (deviceId, extra = {}) => ({id:deviceId,deviceId,ipAddress:deviceId,name:'shared-name',type:'Unknown device',status:'online',lastSeen:'2026-10-19T09:00:00Z',totalBytes:10,totalConnections:1,openChangeCount:2,...extra});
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
