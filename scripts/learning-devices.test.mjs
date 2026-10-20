import assert from 'node:assert/strict';
import { test } from 'node:test';
import { learningDevices } from '../frontend/src/learningDevices.ts';

const device = (deviceId, extra = {}) => ({id:deviceId,deviceId,ipAddress:deviceId,name:deviceId,type:'Device',status:'online',lastSeen:'2026-10-19T09:00:00Z',totalBytes:10,totalConnections:1,openChangeCount:0,...extra});

test('baseline cards use inventory device grouping and keep address approvals separate', () => {
  const devices = [device('192.168.1.5',{identityGroup:'phone',name:'Phone'}),device('fe80::5',{identityGroup:'phone'}),device('192.168.1.6',{name:'Phone'})];
  const profiles = [{deviceId:'192.168.1.5',approved:true},{deviceId:'fe80::5',approved:false},{deviceId:'8.8.8.8',approved:false}];
  const groups = learningDevices(devices,profiles,['fe80::5','8.8.8.8']);
  assert.equal(groups.length,2);
  assert.equal(groups[0].device.name,'Phone');
  assert.deepEqual(groups[0].addresses,['192.168.1.5','fe80::5']);
  assert.equal(groups[0].profiles.length,2);
  assert.equal(groups[0].needsBaseline,true);
  assert.equal(groups[1].profiles.length,0);
  assert.equal(groups[1].needsBaseline,false);
  assert.equal(profiles[1].approved,false);
});

test('manual aliases resolve profile ownership; unspecified addresses never form cards', () => {
  const groups=learningDevices([device('192.168.1.5'),device('0.0.0.0'),device('::')],[{deviceId:'192.168.1.7',approved:false}],['192.168.1.7'],{'192.168.1.5':'192.168.1.6','192.168.1.6':'192.168.1.7'});
  assert.equal(groups.length,1);
  assert.equal(groups[0].profiles.length,1);
  assert.equal(groups[0].needsBaseline,true);
});
